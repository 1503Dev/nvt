package nvt

import (
	"archive/tar"
	"archive/zip"
	"compress/gzip"
	"os"
	"path/filepath"
	"testing"
)

func TestExtractTarGz(t *testing.T) {
	archive := filepath.Join(t.TempDir(), "node-v1.2.3-linux-x64.tar.gz")
	createTestTarGz(t, archive)

	dest := filepath.Join(t.TempDir(), "out")
	if err := ExtractArchive(archive, dest); err != nil {
		t.Fatalf("ExtractArchive: %v", err)
	}

	node := filepath.Join(dest, "bin", "node")
	data, err := os.ReadFile(node)
	if err != nil {
		t.Fatalf("read node: %v", err)
	}
	if string(data) != "#!/bin/sh\necho node\n" {
		t.Errorf("unexpected node content: %q", data)
	}
	fi, err := os.Stat(node)
	if err != nil {
		t.Fatal(err)
	}
	if fi.Mode().Perm()&0o111 == 0 {
		t.Errorf("node is not executable: %v", fi.Mode())
	}

	link, err := os.Readlink(filepath.Join(dest, "bin", "npm"))
	if err != nil {
		t.Fatalf("readlink npm: %v", err)
	}
	if link != "../lib/node_modules/npm/bin/npm-cli.js" {
		t.Errorf("unexpected npm link: %s", link)
	}

	if _, err := os.Stat(filepath.Join(dest, "lib", "node_modules", "npm", "bin", "npm-cli.js")); err != nil {
		t.Errorf("npm-cli.js missing: %v", err)
	}
	if _, err := os.Stat(filepath.Join(dest, "node-v1.2.3-linux-x64")); !os.IsNotExist(err) {
		t.Errorf("root directory should have been stripped")
	}
}

func TestExtractZip(t *testing.T) {
	archive := filepath.Join(t.TempDir(), "node-v1.2.3-win-x64.zip")
	createTestZip(t, archive)

	dest := filepath.Join(t.TempDir(), "out")
	if err := ExtractArchive(archive, dest); err != nil {
		t.Fatalf("ExtractArchive: %v", err)
	}

	data, err := os.ReadFile(filepath.Join(dest, "node.exe"))
	if err != nil {
		t.Fatalf("read node.exe: %v", err)
	}
	if string(data) != "fake node" {
		t.Errorf("unexpected node.exe content: %q", data)
	}
	if _, err := os.Stat(filepath.Join(dest, "node_modules", "npm", "bin", "npm-cli.js")); err != nil {
		t.Errorf("npm-cli.js missing: %v", err)
	}
}

func TestExtractRejectsTraversal(t *testing.T) {
	archive := filepath.Join(t.TempDir(), "evil.tar.gz")
	f, err := os.Create(archive)
	if err != nil {
		t.Fatal(err)
	}
	gz := gzip.NewWriter(f)
	tw := tar.NewWriter(gz)
	content := []byte("evil")
	if err := tw.WriteHeader(&tar.Header{Name: "../evil.txt", Mode: 0o644, Size: int64(len(content)), Typeflag: tar.TypeReg}); err != nil {
		t.Fatal(err)
	}
	if _, err := tw.Write(content); err != nil {
		t.Fatal(err)
	}
	tw.Close()
	gz.Close()
	f.Close()

	if err := ExtractArchive(archive, t.TempDir()); err == nil {
		t.Fatal("expected traversal error")
	}
}

func createTestTarGz(t *testing.T, path string) {
	t.Helper()
	f, err := os.Create(path)
	if err != nil {
		t.Fatal(err)
	}
	gz := gzip.NewWriter(f)
	tw := tar.NewWriter(gz)

	root := "node-v1.2.3-linux-x64/"
	for _, dir := range []string{root, root + "bin/", root + "lib/", root + "lib/node_modules/", root + "lib/node_modules/npm/", root + "lib/node_modules/npm/bin/"} {
		if err := tw.WriteHeader(&tar.Header{Name: dir, Mode: 0o755, Typeflag: tar.TypeDir}); err != nil {
			t.Fatal(err)
		}
	}

	node := "#!/bin/sh\necho node\n"
	if err := tw.WriteHeader(&tar.Header{Name: root + "bin/node", Mode: 0o755, Size: int64(len(node)), Typeflag: tar.TypeReg}); err != nil {
		t.Fatal(err)
	}
	if _, err := tw.Write([]byte(node)); err != nil {
		t.Fatal(err)
	}

	cli := "console.log('npm')\n"
	if err := tw.WriteHeader(&tar.Header{Name: root + "lib/node_modules/npm/bin/npm-cli.js", Mode: 0o644, Size: int64(len(cli)), Typeflag: tar.TypeReg}); err != nil {
		t.Fatal(err)
	}
	if _, err := tw.Write([]byte(cli)); err != nil {
		t.Fatal(err)
	}

	if err := tw.WriteHeader(&tar.Header{Name: root + "bin/npm", Linkname: "../lib/node_modules/npm/bin/npm-cli.js", Mode: 0o777, Typeflag: tar.TypeSymlink}); err != nil {
		t.Fatal(err)
	}

	tw.Close()
	gz.Close()
	f.Close()
}

func createTestZip(t *testing.T, path string) {
	t.Helper()
	f, err := os.Create(path)
	if err != nil {
		t.Fatal(err)
	}
	zw := zip.NewWriter(f)
	root := "node-v1.2.3-win-x64/"

	if _, err := zw.Create(root); err != nil {
		t.Fatal(err)
	}
	w, err := zw.Create(root + "node.exe")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := w.Write([]byte("fake node")); err != nil {
		t.Fatal(err)
	}
	if _, err := zw.Create(root + "node_modules/"); err != nil {
		t.Fatal(err)
	}
	if _, err := zw.Create(root + "node_modules/npm/"); err != nil {
		t.Fatal(err)
	}
	if _, err := zw.Create(root + "node_modules/npm/bin/"); err != nil {
		t.Fatal(err)
	}
	if _, err := zw.Create(root + "node_modules/npm/bin/npm-cli.js"); err != nil {
		t.Fatal(err)
	}

	if err := zw.Close(); err != nil {
		t.Fatal(err)
	}
	f.Close()
}
