package nvt

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"runtime"
	"testing"
)

func TestUseLTS(t *testing.T) {
	dataDir := t.TempDir()
	t.Setenv("XDG_DATA_HOME", dataDir)
	t.Setenv("APPDATA", dataDir)

	versionsDir := filepath.Join(dataDir, "nvt", "node_versions")
	for _, v := range []string{"v24.23.0", "v26.14.0"} {
		if err := mkfile(NodeBinary(filepath.Join(versionsDir, v))); err != nil {
			t.Fatal(err)
		}
	}

	cfg := &Config{
		Default:   "v26.14.0",
		Installed: []string{"v24.23.0", "v26.14.0"},
		LTS:       []string{"v24.23.0"},
	}
	if err := cfg.Save(); err != nil {
		t.Fatal(err)
	}

	if err := Use("lts", io.Discard); err != nil {
		t.Fatalf("Use(lts): %v", err)
	}
	loaded, err := LoadConfig()
	if err != nil {
		t.Fatal(err)
	}
	if loaded.Default != "v24.23.0" {
		t.Errorf("default = %s, want v24.23.0", loaded.Default)
	}

	version, _, err := ResolveShimVersion(loaded, versionsDir, "lts")
	if err != nil {
		t.Fatal(err)
	}
	if version != "v24.23.0" {
		t.Errorf("ResolveShimVersion(lts) = %s, want v24.23.0", version)
	}
}

func TestInstallAndUninstall(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("test archive contains a Unix symlink")
	}

	oldTermuxMode := termuxMode
	termuxMode = func() bool { return false }
	defer func() { termuxMode = oldTermuxMode }()

	dataDir := t.TempDir()
	t.Setenv("XDG_DATA_HOME", dataDir)
	t.Setenv("APPDATA", dataDir)

	archivePath := filepath.Join(t.TempDir(), "node-v1.2.3-linux-x64.tar.gz")
	createTestTarGz(t, archivePath)
	archiveData, err := os.ReadFile(archivePath)
	if err != nil {
		t.Fatal(err)
	}
	sum := sha256.Sum256(archiveData)
	sumLine := fmt.Sprintf("%s  node-v1.2.3-linux-x64.tar.gz\n", hex.EncodeToString(sum[:]))

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/v1.2.3/node-v1.2.3-linux-x64.tar.gz":
			w.Write(archiveData)
		case "/v1.2.3/SHASUMS256.txt":
			fmt.Fprint(w, sumLine)
		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()
	t.Setenv("NVT_NODE_MIRROR", srv.URL)

	oldDistribution := distributionForCurrent
	distributionForCurrent = func(version string) (ArchiveInfo, error) {
		return ArchiveInfo{FileName: "node-v1.2.3-linux-x64.tar.gz", Ext: "tar.gz"}, nil
	}
	defer func() { distributionForCurrent = oldDistribution }()

	if err := Install(context.Background(), "v1.2.3", io.Discard); err != nil {
		t.Fatalf("Install: %v", err)
	}

	nodePath := filepath.Join(dataDir, "nvt", "node_versions", "v1.2.3", "bin", "node")
	if _, err := os.Stat(nodePath); err != nil {
		t.Fatalf("node not installed: %v", err)
	}

	cfg, err := LoadConfig()
	if err != nil {
		t.Fatal(err)
	}
	if cfg.Default != "v1.2.3" || !cfg.Has("v1.2.3") {
		t.Fatalf("unexpected config: %+v", cfg)
	}

	// Installing again is a no-op.
	if err := Install(context.Background(), "1.2.3", io.Discard); err != nil {
		t.Fatalf("second Install: %v", err)
	}

	if err := Uninstall("1.2", io.Discard); err != nil {
		t.Fatalf("Uninstall: %v", err)
	}
	if _, err := os.Stat(filepath.Join(dataDir, "nvt", "node_versions", "v1.2.3")); !os.IsNotExist(err) {
		t.Error("version directory was not removed")
	}
	cfg, err = LoadConfig()
	if err != nil {
		t.Fatal(err)
	}
	if cfg.Has("v1.2.3") || cfg.Default != "" {
		t.Errorf("unexpected config after uninstall: %+v", cfg)
	}
}
