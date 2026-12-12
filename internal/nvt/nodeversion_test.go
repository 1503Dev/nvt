package nvt

import (
	"os"
	"path/filepath"
	"testing"
)

func TestNodeVersionFile(t *testing.T) {
	dir := t.TempDir()

	if got := NodeVersionFile(dir); got != "" {
		t.Errorf("missing file = %q, want empty", got)
	}

	cases := map[string]string{
		"22.1.0\n":        "22.1.0",
		"v20.11.0\n":      "v20.11.0",
		"# comment\n\n22": "22",
		"lts/*\n":         "lts",
		"lts/iron\n":      "lts",
		"node\n":          "latest",
		"stable\n":        "latest",
	}
	for content, want := range cases {
		if err := os.WriteFile(filepath.Join(dir, NodeVersionFileName), []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
		if got := NodeVersionFile(dir); got != want {
			t.Errorf("NodeVersionFile(%q) = %q, want %q", content, got, want)
		}
	}

	if err := os.WriteFile(filepath.Join(dir, NodeVersionFileName), []byte("# only a comment\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if got := NodeVersionFile(dir); got != "" {
		t.Errorf("comment-only file = %q, want empty", got)
	}
}

func TestResolveShimVersionWithFile(t *testing.T) {
	versionsDir := t.TempDir()
	for _, v := range []string{"v18.19.1", "v20.11.0", "v22.1.0"} {
		if err := mkfile(NodeBinary(filepath.Join(versionsDir, v))); err != nil {
			t.Fatal(err)
		}
	}
	cfg := &Config{
		Default:   "v20.11.0",
		Installed: []string{"v18.19.1", "v20.11.0", "v22.1.0"},
	}

	// .node-version wins over the config default.
	version, _, err := ResolveShimVersionWithFile(cfg, versionsDir, "", "22")
	if err != nil {
		t.Fatal(err)
	}
	if version != "v22.1.0" {
		t.Errorf(".node-version selection = %s, want v22.1.0", version)
	}

	// --nvt-use wins over .node-version.
	version, _, err = ResolveShimVersionWithFile(cfg, versionsDir, "18", "22")
	if err != nil {
		t.Fatal(err)
	}
	if version != "v18.19.1" {
		t.Errorf("--nvt-use selection = %s, want v18.19.1", version)
	}

	// An unusable .node-version falls back to the config default.
	version, _, err = ResolveShimVersionWithFile(cfg, versionsDir, "", "v99.0.0")
	if err != nil {
		t.Fatalf("fallback failed: %v", err)
	}
	if version != "v20.11.0" {
		t.Errorf("fallback selection = %s, want v20.11.0", version)
	}

	// An explicit --nvt-use does not fall back.
	if _, _, err := ResolveShimVersionWithFile(cfg, versionsDir, "v99.0.0", "22"); err == nil {
		t.Error("expected error for unusable --nvt-use")
	}
}
