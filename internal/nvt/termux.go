//go:build !shim

package nvt

import (
	"bufio"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"time"
)

const (
	defaultTermuxMirror = "https://packages.termux.dev/apt/termux-main"
	termuxMirrorCF      = "https://packages-cf.termux.dev/apt/termux-main"
)

type termuxPackage struct {
	Package      string
	Version      string
	Architecture string
	Filename     string
	SHA256       string
	Depends      string
}

// termuxMode can be replaced in tests.
var termuxMode = isTermux

// isTermux reports whether nvt is running inside Termux/Android.
func isTermux() bool {
	if os.Getenv("TERMUX_VERSION") != "" {
		return true
	}
	prefix := os.Getenv("PREFIX")
	return prefix != "" && strings.Contains(prefix, "com.termux") && fileExists("/system/bin/linker64")
}

func termuxArch() (string, error) {
	switch runtime.GOARCH {
	case "arm64":
		return "aarch64", nil
	case "arm":
		return "arm", nil
	case "amd64":
		return "x86_64", nil
	case "386":
		return "i686", nil
	default:
		return "", fmt.Errorf("%s", T("termux.the.termux.repository.does.not", runtime.GOARCH))
	}
}

func termuxMirrors() []string {
	if custom := strings.TrimSpace(os.Getenv("NVT_TERMUX_MIRROR")); custom != "" {
		return []string{strings.TrimRight(custom, "/")}
	}
	return []string{defaultTermuxMirror, termuxMirrorCF}
}

func fetchTermuxPackages(ctx context.Context) (base string, packages map[string]termuxPackage, err error) {
	arch, err := termuxArch()
	if err != nil {
		return "", nil, err
	}

	var lastErr error
	for _, mirror := range termuxMirrors() {
		url := mirror + "/dists/stable/main/binary-" + arch + "/Packages"
		data, fetchErr := fetchBytes(ctx, url, 16<<20)
		if fetchErr != nil {
			lastErr = fetchErr
			continue
		}
		parsed := parseTermuxPackages(data)
		if _, ok := parsed["npm"]; !ok {
			lastErr = fmt.Errorf("%s", T("termux.no.npm.package.in", url))
			continue
		}
		return mirror, parsed, nil
	}
	if lastErr == nil {
		lastErr = fmt.Errorf("%s", T("termux.no.termux.repository.is.available"))
	}
	return "", nil, fmt.Errorf("%s: %w", T("termux.failed.to.fetch.the.termux"), lastErr)
}

func parseTermuxPackages(data []byte) map[string]termuxPackage {
	packages := map[string]termuxPackage{}
	var current termuxPackage

	flush := func() {
		if current.Package != "" {
			packages[current.Package] = current
		}
		current = termuxPackage{}
	}

	scanner := bufio.NewScanner(strings.NewReader(string(data)))
	for scanner.Scan() {
		line := strings.TrimRight(scanner.Text(), "\r")
		if strings.TrimSpace(line) == "" {
			flush()
			continue
		}
		key, value, ok := strings.Cut(line, ":")
		if !ok {
			continue
		}
		value = strings.TrimSpace(value)
		switch strings.TrimSpace(key) {
		case "Package":
			current.Package = value
		case "Version":
			current.Version = value
		case "Architecture":
			current.Architecture = value
		case "Filename":
			current.Filename = value
		case "SHA256":
			current.SHA256 = value
		case "Depends":
			current.Depends = value
		}
	}
	flush()
	return packages
}

type termuxNodeChoice struct {
	pkg termuxPackage
	lts bool
}

func resolveTermuxNodePackage(packages map[string]termuxPackage, requested string) (termuxNodeChoice, error) {
	var all []termuxNodeChoice
	if p, ok := packages["nodejs"]; ok {
		all = append(all, termuxNodeChoice{pkg: p})
	}
	if p, ok := packages["nodejs-lts"]; ok {
		all = append(all, termuxNodeChoice{pkg: p, lts: true})
	}
	if len(all) == 0 {
		return termuxNodeChoice{}, fmt.Errorf("%s", T("termux.the.termux.repository.has.no"))
	}

	originalRequested := requested
	choices := all
	if isLTSRequest(requested) {
		choices = nil
		for _, choice := range all {
			if choice.lts {
				choices = append(choices, choice)
			}
		}
		if len(choices) == 0 {
			return termuxNodeChoice{}, fmt.Errorf("%s", T("termux.the.termux.repository.has.no.2"))
		}
		requested = "latest"
	}

	versions := make([]string, len(choices))
	for i, choice := range choices {
		versions[i] = NormalizeVersion(choice.pkg.Version)
	}
	selected, err := MatchVersion(versions, requested)
	if err != nil {
		return termuxNodeChoice{}, fmt.Errorf("%s: %w", T("termux.the.termux.repository.cannot.satisfy", originalRequested, formatInstalled(versions)), err)
	}
	for _, choice := range choices {
		if NormalizeVersion(choice.pkg.Version) == selected {
			return choice, nil
		}
	}
	return termuxNodeChoice{}, fmt.Errorf("%s", T("termux.internal.error.cannot.match.termux", selected))
}

// installTermux downloads the bionic Node.js build from the Termux package
// repository instead of the official glibc build from nodejs.org.
func installTermux(ctx context.Context, requested string, out io.Writer) error {
	base, packages, err := fetchTermuxPackages(ctx)
	if err != nil {
		return err
	}
	choice, err := resolveTermuxNodePackage(packages, requested)
	if err != nil {
		return err
	}
	nodePkg := choice.pkg
	npmPkg := packages["npm"]

	version := NormalizeVersion(nodePkg.Version)

	versionsDir, err := VersionsDir()
	if err != nil {
		return err
	}
	if err := os.MkdirAll(versionsDir, 0o755); err != nil {
		return fmt.Errorf("%s: %w", T("install.failed.to.create.the.versions"), err)
	}

	cfg, err := LoadConfig()
	if err != nil {
		return err
	}

	finalDir := filepath.Join(versionsDir, version)
	if fileExists(NodeBinary(finalDir)) && nodeCompatible(finalDir) {
		cfg.Add(version)
		cfg.SetLTS(version, choice.lts)
		cfg.Default = version
		if err := cfg.Save(); err != nil {
			return err
		}
		fmt.Fprintf(out, T("termux.termux.bionic.node.js.is"), version)
		return nil
	}
	if _, err := os.Stat(finalDir); err == nil {
		if err := os.RemoveAll(finalDir); err != nil {
			return fmt.Errorf("%s: %w", T("install.failed.to.clean.up.the", finalDir), err)
		}
	}

	fmt.Fprintf(out, T("termux.installing.node.js.from.the"), version)
	if choice.lts {
		fmt.Fprintf(out, T("termux.release.type.lts.nodejs.lts"))
	}
	fmt.Fprintf(out, T("termux.repository"), base)

	tmpDir, err := os.MkdirTemp(versionsDir, ".nvt-termux-")
	if err != nil {
		return fmt.Errorf("%s: %w", T("install.failed.to.create.a.temporary"), err)
	}
	defer os.RemoveAll(tmpDir)

	nodeDeb, err := downloadTermuxPackage(ctx, base, nodePkg, tmpDir)
	if err != nil {
		return err
	}
	npmDeb, err := downloadTermuxPackage(ctx, base, npmPkg, tmpDir)
	if err != nil {
		return err
	}

	extractDir := filepath.Join(tmpDir, "extract")
	if err := ExtractDeb(nodeDeb, extractDir); err != nil {
		return err
	}
	if err := ExtractDeb(npmDeb, extractDir); err != nil {
		return err
	}

	if !fileExists(NodeBinary(extractDir)) {
		return fmt.Errorf("%s", T("termux.the.termux.nodejs.package.does"))
	}
	if !fileExists(npmCLIPath(extractDir)) {
		return fmt.Errorf("%s", T("termux.the.termux.npm.package.does"))
	}
	if err := verifyTermuxNode(extractDir); err != nil {
		return fmt.Errorf("%s", T(
			"Termux 版 Node.js 无法运行: %v\n"+
				"请先安装它依赖的系统库: pkg install -y %s",
			"the Termux Node.js build cannot run: %v\n"+
				"Install its system dependencies first: pkg install -y %s",
			err, nodePkg.Depends,
		))
	}

	if err := os.Rename(extractDir, finalDir); err != nil {
		return fmt.Errorf("%s: %w", T("install.failed.to.move.to", finalDir), err)
	}

	cfg.Add(version)
	cfg.SetLTS(version, choice.lts)
	cfg.Default = version
	if err := cfg.Save(); err != nil {
		return err
	}

	fmt.Fprintf(out, T("termux.node.js.termux.bionic.installed"), version, finalDir)
	fmt.Fprintf(out, T("termux.set.as.the.default.version"))
	return nil
}

func downloadTermuxPackage(ctx context.Context, base string, pkg termuxPackage, dir string) (string, error) {
	filename := filepath.Base(pkg.Filename)
	if filename == "" || filename == "." {
		return "", fmt.Errorf("%s", T("termux.invalid.termux.package.path", pkg.Filename))
	}
	path := filepath.Join(dir, filename)
	url := base + "/" + strings.TrimLeft(pkg.Filename, "/")
	if err := downloadFile(ctx, url, path); err != nil {
		return "", err
	}
	if pkg.SHA256 != "" {
		if err := verifySHA256File(path, pkg.SHA256); err != nil {
			return "", err
		}
	}
	return path, nil
}

func verifySHA256File(path, want string) error {
	f, err := os.Open(path)
	if err != nil {
		return err
	}
	defer f.Close()

	h := sha256.New()
	if _, err := io.Copy(h, f); err != nil {
		return err
	}
	got := hex.EncodeToString(h.Sum(nil))
	if !strings.EqualFold(got, strings.TrimSpace(want)) {
		return fmt.Errorf("%s", T("termux.verification.failed.sha256.mismatch.for", filepath.Base(path)))
	}
	return nil
}

func verifyTermuxNode(versionDir string) error {
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	cmd := exec.CommandContext(ctx, NodeBinary(versionDir), "--version")
	output, err := cmd.CombinedOutput()
	if err != nil {
		msg := strings.TrimSpace(string(output))
		if msg != "" {
			return fmt.Errorf("%v: %s", err, msg)
		}
		return err
	}
	return nil
}
