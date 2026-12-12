package nvt

import (
	"os"
	"path/filepath"
	"runtime"
	"testing"
)

func TestRunShimExitCode(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("uses a shell script as the fake node binary")
	}

	dataDir := t.TempDir()
	t.Setenv("XDG_DATA_HOME", dataDir)
	t.Setenv("APPDATA", dataDir)

	versionDir := filepath.Join(dataDir, "nvt", "node_versions", "v1.0.0")
	node := NodeBinary(versionDir)
	if err := os.MkdirAll(filepath.Dir(node), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(node, []byte("#!/bin/sh\nexit 7\n"), 0o755); err != nil {
		t.Fatal(err)
	}

	cfg := &Config{Default: "v1.0.0", Installed: []string{"v1.0.0"}}
	if err := cfg.Save(); err != nil {
		t.Fatal(err)
	}

	if code := RunShim([]string{"node", "app.js"}); code != 7 {
		t.Errorf("RunShim exit code = %d, want 7", code)
	}
}

func TestShimMode(t *testing.T) {
	cases := map[string]string{
		"/usr/local/bin/node":     "node",
		"/usr/local/bin/node.exe": "node",
		"C:\\nvt\\NPM.EXE":        "npm",
		"npm":                     "npm",
		"/usr/local/bin/npx":      "npx",
	}
	for exe, want := range cases {
		got, err := ShimMode(exe)
		if err != nil {
			t.Fatalf("ShimMode(%q): %v", exe, err)
		}
		if got != want {
			t.Errorf("ShimMode(%q) = %q, want %q", exe, got, want)
		}
	}
	if _, err := ShimMode("nvti"); err == nil {
		t.Error("expected error for nvti name")
	}
}

func TestNewShimCommandNpx(t *testing.T) {
	dir := t.TempDir()
	if err := mkfile(NodeBinary(dir)); err != nil {
		t.Fatal(err)
	}
	if err := mkfile(npxCLIPath(dir)); err != nil {
		t.Fatal(err)
	}

	cmd, err := NewShimCommand("npx", dir, []string{"cowsay", "hi"})
	if err != nil {
		t.Fatal(err)
	}
	if len(cmd.Args) < 3 || cmd.Args[1] != npxCLIPath(dir) {
		t.Errorf("unexpected command args: %v", cmd.Args)
	}
	if cmd.Args[len(cmd.Args)-1] != "hi" {
		t.Errorf("unexpected command args: %v", cmd.Args)
	}
}

func TestParseShimArgs(t *testing.T) {
	cases := []struct {
		args    []string
		version string
		rest    []string
	}{
		{[]string{"app.js"}, "", []string{"app.js"}},
		{[]string{"--nvt-use", "v22.1.0", "app.js", "--flag"}, "v22.1.0", []string{"app.js", "--flag"}},
		{[]string{"--nvt-use=22", "-x", "app.js"}, "22", []string{"-x", "app.js"}},
		{[]string{"--inspect", "app.js"}, "", []string{"--inspect", "app.js"}},
		{[]string{"--", "--nvt-use", "22", "app.js"}, "", []string{"--", "--nvt-use", "22", "app.js"}},
		{[]string{"app.js", "--nvt-use", "22"}, "", []string{"app.js", "--nvt-use", "22"}},
	}
	for _, c := range cases {
		opts, err := ParseShimArgs(c.args)
		if err != nil {
			t.Fatalf("ParseShimArgs(%v): %v", c.args, err)
		}
		if opts.Use != c.version {
			t.Errorf("Use = %q, want %q", opts.Use, c.version)
		}
		if len(opts.Args) != len(c.rest) {
			t.Errorf("Args = %v, want %v", opts.Args, c.rest)
			continue
		}
		for i := range opts.Args {
			if opts.Args[i] != c.rest[i] {
				t.Errorf("Args = %v, want %v", opts.Args, c.rest)
				break
			}
		}
	}

	if _, err := ParseShimArgs([]string{"--nvt-use"}); err == nil {
		t.Error("expected error for missing value")
	}
}

func TestResolveShimVersion(t *testing.T) {
	versionsDir := t.TempDir()
	mkNode := func(version string) {
		dir := filepath.Join(versionsDir, version)
		if err := mkfile(NodeBinary(dir)); err != nil {
			t.Fatal(err)
		}
	}
	mkNode("v20.11.0")
	mkNode("v22.1.0")

	cfg := &Config{Default: "v20.11.0", Installed: []string{"v20.11.0", "v22.1.0"}}

	version, dir, err := ResolveShimVersion(cfg, versionsDir, "")
	if err != nil {
		t.Fatal(err)
	}
	if version != "v20.11.0" || dir != filepath.Join(versionsDir, "v20.11.0") {
		t.Errorf("unexpected default resolution: %s %s", version, dir)
	}

	version, _, err = ResolveShimVersion(cfg, versionsDir, "22")
	if err != nil {
		t.Fatal(err)
	}
	if version != "v22.1.0" {
		t.Errorf("version = %s, want v22.1.0", version)
	}

	// Full version present on disk but absent from config is accepted.
	version, _, err = ResolveShimVersion(cfg, versionsDir, "v22.1.0")
	if err != nil || version != "v22.1.0" {
		t.Errorf("unexpected result: %s %v", version, err)
	}

	if _, _, err := ResolveShimVersion(cfg, versionsDir, "v16.0.0"); err == nil {
		t.Error("expected error for uninstalled version")
	}
}

func mkfile(path string) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	f, err := os.Create(path)
	if err != nil {
		return err
	}
	return f.Close()
}
