package nvt

import (
	"os"
	"path/filepath"
	"testing"
)

func TestConfigSaveAndLoad(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("XDG_DATA_HOME", dir)
	t.Setenv("APPDATA", dir)

	cfg := &Config{}
	cfg.Add("22.1.0")
	cfg.Add("v20.11.0")
	cfg.Add("v22.1.0") // duplicate is ignored
	cfg.Default = "v22.1.0"
	cfg.SetLTS("v20.11.0", true)
	if err := cfg.Save(); err != nil {
		t.Fatal(err)
	}

	path := filepath.Join(dir, "nvt", "config.json")
	if _, err := os.Stat(path); err != nil {
		t.Fatalf("config not written: %v", err)
	}

	loaded, err := LoadConfig()
	if err != nil {
		t.Fatal(err)
	}
	if loaded.Default != "v22.1.0" {
		t.Errorf("default = %q", loaded.Default)
	}
	if len(loaded.Installed) != 2 || loaded.Installed[0] != "v20.11.0" || loaded.Installed[1] != "v22.1.0" {
		t.Errorf("installed = %v", loaded.Installed)
	}
	if !loaded.IsLTS("v20.11.0") {
		t.Error("v20.11.0 should be marked as LTS")
	}

	loaded.Remove("v22.1.0")
	if loaded.Default != "" {
		t.Errorf("default should be cleared, got %q", loaded.Default)
	}
	if loaded.Has("v22.1.0") {
		t.Error("v22.1.0 should be removed")
	}

	loaded.Remove("v20.11.0")
	if loaded.IsLTS("v20.11.0") {
		t.Error("LTS mark should be removed with the version")
	}
}

func TestLoadMissingConfig(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("XDG_DATA_HOME", dir)
	t.Setenv("APPDATA", dir)

	cfg, err := LoadConfig()
	if err != nil {
		t.Fatal(err)
	}
	if cfg.Default != "" || len(cfg.Installed) != 0 {
		t.Errorf("expected empty config, got %+v", cfg)
	}
}
