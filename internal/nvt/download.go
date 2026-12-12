//go:build !shim

package nvt

import (
	"bufio"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"strconv"
	"strings"
	"time"
)

const defaultMirror = "https://nodejs.org/dist"

// Mirror returns the Node.js distribution mirror. Set NVT_NODE_MIRROR to use
// a mirror such as https://npmmirror.com/mirrors/node.
func Mirror() string {
	m := strings.TrimSpace(os.Getenv("NVT_NODE_MIRROR"))
	if m == "" {
		m = defaultMirror
	}
	return strings.TrimRight(m, "/")
}

type distEntry struct {
	Version string          `json:"version"`
	LTS     json.RawMessage `json:"lts"`
}

func (e distEntry) isLTS() bool {
	raw := strings.TrimSpace(string(e.LTS))
	if raw == "" || raw == "false" || raw == "null" {
		return false
	}
	if raw == "true" {
		return true
	}
	// LTS is usually the code name, for example "Jod".
	return strings.HasPrefix(raw, "\"")
}

func fetchBytes(ctx context.Context, url string, limit int64) ([]byte, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("User-Agent", "nvt")

	client := newHTTPClient(60 * time.Second)
	resp, err := client.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("%s", T("download.request.to.failed.http", url, resp.Status))
	}

	body := io.Reader(resp.Body)
	if limit > 0 {
		body = io.LimitReader(resp.Body, limit)
	}
	data, err := io.ReadAll(body)
	if err != nil {
		return nil, err
	}
	return data, nil
}

func fetchIndex(ctx context.Context) ([]distEntry, error) {
	url := Mirror() + "/index.json"
	data, err := fetchBytes(ctx, url, 32<<20)
	if err != nil {
		return nil, fmt.Errorf("%s: %w", T("download.failed.to.fetch.the.node"), err)
	}
	var entries []distEntry
	if err := json.Unmarshal(data, &entries); err != nil {
		return nil, fmt.Errorf("%s: %w", T("download.failed.to.parse.the.node"), err)
	}
	return entries, nil
}

// ResolveInstallVersion turns user input into a full version such as
// "v22.1.0". "latest", "lts", "22" and "22.1" are resolved against the
// official index; a full version is returned unchanged.
func ResolveInstallVersion(ctx context.Context, requested string) (string, error) {
	requested = strings.TrimSpace(strings.TrimPrefix(strings.TrimPrefix(requested, "v"), "V"))
	if requested == "" {
		return "", fmt.Errorf("%s", T("download.version.must.not.be.empty"))
	}

	lower := strings.ToLower(requested)
	if lower == "latest" || lower == "lts" {
		entries, err := fetchIndex(ctx)
		if err != nil {
			return "", err
		}
		for _, e := range entries {
			v := NormalizeVersion(e.Version)
			if v == "" || isPrereleaseVersion(v) {
				continue
			}
			if lower == "latest" || e.isLTS() {
				return v, nil
			}
		}
		return "", fmt.Errorf("%s", T("download.no.stable.release.found.in", requested))
	}

	if IsFullVersion(requested) {
		return NormalizeVersion(requested), nil
	}

	entries, err := fetchIndex(ctx)
	if err != nil {
		return "", err
	}
	want := "v" + requested
	var best string
	for _, e := range entries {
		v := NormalizeVersion(e.Version)
		if v == "" || isPrereleaseVersion(v) {
			continue
		}
		got := StripV(v)
		if got == requested || strings.HasPrefix(got, requested+".") {
			if best == "" || CompareVersions(v, best) > 0 {
				best = v
			}
		}
	}
	if best == "" {
		return "", fmt.Errorf("%s", T("download.version.not.found.check.the", want))
	}
	return best, nil
}

func isPrereleaseVersion(version string) bool {
	return strings.Contains(StripV(version), "-")
}

// fetchVersionLTS looks up whether version is marked as LTS in the official
// Node.js index.
func fetchVersionLTS(ctx context.Context, version string) (bool, error) {
	entries, err := fetchIndex(ctx)
	if err != nil {
		return false, err
	}
	version = NormalizeVersion(version)
	for _, entry := range entries {
		if NormalizeVersion(entry.Version) == version {
			return entry.isLTS(), nil
		}
	}
	return false, fmt.Errorf("%s", T("download.is.not.in.the.version", version))
}

// downloadFile downloads url to dest, showing progress on a terminal.
func downloadFile(ctx context.Context, url, dest string) error {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return err
	}
	req.Header.Set("User-Agent", "nvt")

	client := newHTTPClient(0)
	resp, err := client.Do(req)
	if err != nil {
		return fmt.Errorf("%s: %w", T("download.failed.to.download", url), err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("%s", T("download.failed.to.download.http", url, resp.Status))
	}

	out, err := os.Create(dest)
	if err != nil {
		return err
	}
	defer out.Close()

	progress := newProgress(os.Stderr, resp.ContentLength)
	if _, err := io.Copy(out, io.TeeReader(resp.Body, progress)); err != nil {
		return fmt.Errorf("%s: %w", T("download.failed.to.download", url), err)
	}
	progress.finish()
	return out.Close()
}

// verifyChecksum checks the archive against SHASUMS256.txt. If the checksum
// file cannot be fetched (some mirrors omit it), a warning is printed instead
// of failing the installation. A mismatch is always fatal.
func verifyChecksum(archivePath, mirror, version, fileName string) error {
	url := mirror + "/" + version + "/SHASUMS256.txt"
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()

	data, err := fetchBytes(ctx, url, 4<<20)
	if err != nil {
		fmt.Fprintf(os.Stderr, T("download.warning.could.not.fetch.checksums"), err)
		return nil
	}

	var want string
	scanner := bufio.NewScanner(strings.NewReader(string(data)))
	for scanner.Scan() {
		fields := strings.Fields(scanner.Text())
		if len(fields) != 2 {
			continue
		}
		name := strings.TrimPrefix(fields[1], "*")
		if name == fileName {
			want = strings.ToLower(fields[0])
			break
		}
	}
	if want == "" {
		fmt.Fprintf(os.Stderr, T("download.warning.is.not.in.the"), fileName)
		return nil
	}

	f, err := os.Open(archivePath)
	if err != nil {
		return err
	}
	defer f.Close()

	h := sha256.New()
	if _, err := io.Copy(h, f); err != nil {
		return err
	}
	got := hex.EncodeToString(h.Sum(nil))
	if got != want {
		return fmt.Errorf("%s", T("download.verification.failed.sha256.mismatch.for", fileName, want, got))
	}
	return nil
}

type progressReporter struct {
	out       io.Writer
	total     int64
	done      int64
	start     time.Time
	lastPrint time.Time
	enabled   bool
	printed   bool
}

func newProgress(out *os.File, total int64) *progressReporter {
	fi, err := out.Stat()
	enabled := err == nil && fi.Mode()&os.ModeCharDevice != 0
	return &progressReporter{
		out:     out,
		total:   total,
		start:   time.Now(),
		enabled: enabled,
	}
}

func (p *progressReporter) Write(b []byte) (int, error) {
	n := len(b)
	p.done += int64(n)
	if p.enabled && time.Since(p.lastPrint) >= 150*time.Millisecond {
		p.lastPrint = time.Now()
		p.print(false)
	}
	return n, nil
}

func (p *progressReporter) print(final bool) {
	p.printed = true
	line := T("download.downloading", formatBytes(p.done))
	if p.total > 0 {
		pct := float64(p.done) / float64(p.total) * 100
		if pct > 100 {
			pct = 100
		}
		line = T("download.downloading.5.1f", pct, formatBytes(p.done), formatBytes(p.total))
	}
	elapsed := time.Since(p.start).Seconds()
	if elapsed > 0 {
		line += "  " + formatBytes(int64(float64(p.done)/elapsed)) + "/s"
	}
	if final {
		fmt.Fprintf(p.out, "\r%s\n", line)
	} else {
		fmt.Fprintf(p.out, "\r%s", line)
	}
}

func (p *progressReporter) finish() {
	if !p.enabled {
		return
	}
	p.print(true)
}

func formatBytes(n int64) string {
	const unit = 1024
	if n < unit {
		return strconv.FormatInt(n, 10) + " B"
	}
	div, exp := int64(unit), 0
	for m := n / unit; m >= unit; m /= unit {
		div *= unit
		exp++
	}
	return fmt.Sprintf("%.1f %ciB", float64(n)/float64(div), "KMGTPE"[exp])
}
