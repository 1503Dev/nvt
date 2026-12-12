package nvt

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
)

const testIndex = `[
  {"version":"v27.0.0-alpha.0.3.0","lts":false},
  {"version":"v24.0.0","lts":false},
  {"version":"v22.2.0","lts":"Jod"},
  {"version":"v22.1.0","lts":"Jod"},
  {"version":"v20.11.1","lts":"Iron"}
]`

func TestResolveInstallVersion(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/index.json" {
			fmt.Fprint(w, testIndex)
			return
		}
		http.NotFound(w, r)
	}))
	defer srv.Close()
	t.Setenv("NVT_NODE_MIRROR", srv.URL)

	cases := map[string]string{
		"latest":   "v24.0.0",
		"lts":      "v22.2.0",
		"22":       "v22.2.0",
		"22.1":     "v22.1.0",
		"v20.11.1": "v20.11.1",
	}
	for req, want := range cases {
		got, err := ResolveInstallVersion(context.Background(), req)
		if err != nil {
			t.Fatalf("ResolveInstallVersion(%q): %v", req, err)
		}
		if got != want {
			t.Errorf("ResolveInstallVersion(%q) = %s, want %s", req, got, want)
		}
	}

	if _, err := ResolveInstallVersion(context.Background(), "99"); err == nil {
		t.Error("expected error for unknown version")
	}
	if _, err := ResolveInstallVersion(context.Background(), "27"); err == nil {
		t.Error("expected error when only prerelease versions match")
	}

	got, err := ResolveInstallVersion(context.Background(), "v27.0.0-alpha.0.3.0")
	if err != nil {
		t.Fatal(err)
	}
	if got != "v27.0.0-alpha.0.3.0" {
		t.Errorf("explicit prerelease = %s", got)
	}
}

func TestVerifyChecksum(t *testing.T) {
	dir := t.TempDir()
	archive := filepath.Join(dir, "node-v1.0.0-linux-x64.tar.gz")
	content := []byte("hello nvt")
	if err := os.WriteFile(archive, content, 0o644); err != nil {
		t.Fatal(err)
	}
	sum := sha256.Sum256(content)
	good := hex.EncodeToString(sum[:])

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		fmt.Fprintf(w, "%s  node-v1.0.0-linux-x64.tar.gz\n", good)
	}))
	defer srv.Close()

	if err := verifyChecksum(archive, srv.URL, "v1.0.0", "node-v1.0.0-linux-x64.tar.gz"); err != nil {
		t.Fatalf("verifyChecksum: %v", err)
	}

	badSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		fmt.Fprint(w, "0000000000000000000000000000000000000000000000000000000000000000  node-v1.0.0-linux-x64.tar.gz\n")
	}))
	defer badSrv.Close()

	if err := verifyChecksum(archive, badSrv.URL, "v1.0.0", "node-v1.0.0-linux-x64.tar.gz"); err == nil {
		t.Fatal("expected checksum mismatch")
	}
}
