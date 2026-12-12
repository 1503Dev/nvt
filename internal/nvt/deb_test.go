package nvt

import (
	"archive/tar"
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"

	"github.com/ulikunitz/xz"
)

type testDebFile struct {
	Name    string
	Content string
	Mode    int64
	Link    string
}

func buildTestDeb(t *testing.T, files []testDebFile) []byte {
	t.Helper()

	var tarBuf bytes.Buffer
	tw := tar.NewWriter(&tarBuf)
	for _, file := range files {
		hdr := &tar.Header{
			Name: file.Name,
			Mode: file.Mode,
		}
		if file.Link != "" {
			hdr.Typeflag = tar.TypeSymlink
			hdr.Linkname = file.Link
		} else {
			hdr.Typeflag = tar.TypeReg
			hdr.Size = int64(len(file.Content))
		}
		if err := tw.WriteHeader(hdr); err != nil {
			t.Fatal(err)
		}
		if file.Link == "" {
			if _, err := tw.Write([]byte(file.Content)); err != nil {
				t.Fatal(err)
			}
		}
	}
	if err := tw.Close(); err != nil {
		t.Fatal(err)
	}

	var xzBuf bytes.Buffer
	xw, err := xz.NewWriter(&xzBuf)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := xw.Write(tarBuf.Bytes()); err != nil {
		t.Fatal(err)
	}
	if err := xw.Close(); err != nil {
		t.Fatal(err)
	}

	var deb bytes.Buffer
	deb.WriteString("!<arch>\n")
	writeTestArMember(t, &deb, "debian-binary", []byte("2.0\n"))
	writeTestArMember(t, &deb, "data.tar.xz", xzBuf.Bytes())
	return deb.Bytes()
}

func writeTestArMember(t *testing.T, w *bytes.Buffer, name string, data []byte) {
	t.Helper()
	header := fmt.Sprintf("%-16s%-12d%-6d%-6d%-8s%-10d`\n", name, 0, 0, 0, "100644", len(data))
	if len(header) != 60 {
		t.Fatalf("ar header length = %d, want 60", len(header))
	}
	w.WriteString(header)
	w.Write(data)
	if len(data)%2 != 0 {
		w.WriteByte('\n')
	}
}

func newTestServer(t *testing.T, routes map[string][]byte) *httptest.Server {
	t.Helper()
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		data, ok := routes[r.URL.Path]
		if !ok {
			http.NotFound(w, r)
			return
		}
		_, _ = w.Write(data)
	}))
	t.Cleanup(server.Close)
	return server
}

func TestExtractDeb(t *testing.T) {
	deb := buildTestDeb(t, []testDebFile{
		{
			Name:    "./data/data/com.termux/files/usr/bin/node",
			Content: "#!/bin/sh\necho v1.2.3\n",
			Mode:    0o755,
		},
		{
			Name: "./data/data/com.termux/files/usr/bin/npm",
			Link: "../lib/node_modules/npm/bin/npm-cli.js",
			Mode: 0o777,
		},
		{
			Name:    "./data/data/com.termux/files/usr/lib/node_modules/npm/bin/npm-cli.js",
			Content: "console.log('npm')\n",
			Mode:    0o644,
		},
	})

	debPath := filepath.Join(t.TempDir(), "test.deb")
	if err := os.WriteFile(debPath, deb, 0o644); err != nil {
		t.Fatal(err)
	}

	dest := t.TempDir()
	if err := ExtractDeb(debPath, dest); err != nil {
		t.Fatalf("ExtractDeb: %v", err)
	}

	node := filepath.Join(dest, "bin", "node")
	data, err := os.ReadFile(node)
	if err != nil {
		t.Fatalf("read node: %v", err)
	}
	if string(data) != "#!/bin/sh\necho v1.2.3\n" {
		t.Errorf("unexpected node content: %q", data)
	}
	if _, err := os.Stat(filepath.Join(dest, "lib", "node_modules", "npm", "bin", "npm-cli.js")); err != nil {
		t.Errorf("npm-cli.js missing: %v", err)
	}
	link, err := os.Readlink(filepath.Join(dest, "bin", "npm"))
	if err != nil {
		t.Fatalf("readlink npm: %v", err)
	}
	if link != "../lib/node_modules/npm/bin/npm-cli.js" {
		t.Errorf("unexpected npm link: %s", link)
	}
}

func TestResolveTermuxNodePackage(t *testing.T) {
	packages := map[string]termuxPackage{
		"nodejs": {
			Package:  "nodejs",
			Version:  "26.14.0",
			Filename: "nodejs.deb",
		},
		"nodejs-lts": {
			Package:  "nodejs-lts",
			Version:  "24.23.0",
			Filename: "nodejs-lts.deb",
		},
	}

	choice, err := resolveTermuxNodePackage(packages, "lts")
	if err != nil {
		t.Fatal(err)
	}
	if choice.pkg.Version != "24.23.0" || !choice.lts {
		t.Errorf("lts choice = %+v", choice)
	}

	choice, err = resolveTermuxNodePackage(packages, "latest")
	if err != nil {
		t.Fatal(err)
	}
	if choice.pkg.Version != "26.14.0" || choice.lts {
		t.Errorf("latest choice = %+v", choice)
	}

	choice, err = resolveTermuxNodePackage(packages, "24")
	if err != nil {
		t.Fatal(err)
	}
	if choice.pkg.Version != "24.23.0" || !choice.lts {
		t.Errorf("24 choice = %+v", choice)
	}

	if _, err := resolveTermuxNodePackage(packages, "22"); err == nil {
		t.Error("expected error for unavailable version")
	}
}

func TestParseTermuxPackages(t *testing.T) {
	index := `Package: nodejs
Version: 26.14.0
Architecture: aarch64
Filename: pool/main/n/nodejs/nodejs_26.14.0_aarch64.deb
SHA256: abcdef
Depends: libc++, openssl

Package: npm
Version: 12.2.3
Architecture: all
Filename: pool/main/n/npm/npm_12.2.3_all.deb
SHA256: 123456
Depends: nodejs
`
	packages := parseTermuxPackages([]byte(index))
	if len(packages) != 2 {
		t.Fatalf("got %d packages, want 2", len(packages))
	}
	if p := packages["nodejs"]; p.Version != "26.14.0" || p.Filename == "" || p.Depends != "libc++, openssl" {
		t.Errorf("nodejs = %+v", p)
	}
	if p := packages["npm"]; p.Version != "12.2.3" || p.SHA256 != "123456" {
		t.Errorf("npm = %+v", p)
	}
}

func TestTermuxUsrPath(t *testing.T) {
	cases := map[string]string{
		"./data/data/com.termux/files/usr/bin/node":                "bin/node",
		"data/data/com.termux/files/usr/lib/node_modules/npm/x.js": "lib/node_modules/npm/x.js",
		"usr/bin/node":                     "bin/node",
		"./data/data/com.termux/files/usr": "",
		"./data/data/com.termux/files/usr/share/doc/nodejs/copyright": "share/doc/nodejs/copyright",
	}
	for in, want := range cases {
		if got := termuxUsrPath(in); got != want {
			t.Errorf("termuxUsrPath(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestInstallTermux(t *testing.T) {
	oldTermuxMode := termuxMode
	termuxMode = func() bool { return true }
	defer func() { termuxMode = oldTermuxMode }()

	arch, err := termuxArch()
	if err != nil {
		t.Fatal(err)
	}

	nodeDeb := buildTestDeb(t, []testDebFile{
		{
			Name:    "./data/data/com.termux/files/usr/bin/node",
			Content: "#!/bin/sh\necho v1.2.3\n",
			Mode:    0o755,
		},
	})
	npmDeb := buildTestDeb(t, []testDebFile{
		{
			Name:    "./data/data/com.termux/files/usr/lib/node_modules/npm/bin/npm-cli.js",
			Content: "console.log('npm')\n",
			Mode:    0o644,
		},
	})

	nodeSum := sha256.Sum256(nodeDeb)
	npmSum := sha256.Sum256(npmDeb)
	index := fmt.Sprintf(`Package: nodejs
Version: 1.2.3
Architecture: %s
Filename: pool/main/n/nodejs/nodejs_1.2.3_%s.deb
SHA256: %s
Depends: libc++

Package: npm
Version: 1.2.3
Architecture: all
Filename: pool/main/n/npm/npm_1.2.3_all.deb
SHA256: %s
Depends: nodejs

`, arch, arch, hex.EncodeToString(nodeSum[:]), hex.EncodeToString(npmSum[:]))

	server := newTestServer(t, map[string][]byte{
		"/dists/stable/main/binary-" + arch + "/Packages":   []byte(index),
		"/pool/main/n/nodejs/nodejs_1.2.3_" + arch + ".deb": nodeDeb,
		"/pool/main/n/npm/npm_1.2.3_all.deb":                npmDeb,
	})

	dataDir := t.TempDir()
	t.Setenv("XDG_DATA_HOME", dataDir)
	t.Setenv("APPDATA", dataDir)
	t.Setenv("NVT_TERMUX_MIRROR", server.URL)

	if err := Install(context.Background(), "latest", io.Discard); err != nil {
		t.Fatalf("Install: %v", err)
	}

	cfg, err := LoadConfig()
	if err != nil {
		t.Fatal(err)
	}
	if cfg.Default != "v1.2.3" || !cfg.Has("v1.2.3") {
		t.Fatalf("unexpected config: %+v", cfg)
	}

	versionDir := filepath.Join(dataDir, "nvt", "node_versions", "v1.2.3")
	if _, err := os.Stat(NodeBinary(versionDir)); err != nil {
		t.Errorf("node missing: %v", err)
	}
	if _, err := os.Stat(npmCLIPath(versionDir)); err != nil {
		t.Errorf("npm-cli.js missing: %v", err)
	}
}
