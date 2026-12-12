package nvt

import (
	"path/filepath"
	"testing"
)

func TestWindowsDataDir(t *testing.T) {
	local := `C:\Users\me\AppData\Local`
	roaming := `C:\Users\me\AppData\Roaming`

	got, err := windowsDataDir(func(key string) string {
		switch key {
		case "LOCALAPPDATA":
			return local
		case "APPDATA":
			return roaming
		}
		return ""
	})
	if err != nil {
		t.Fatal(err)
	}
	if want := filepath.Join(local, AppName); got != want {
		t.Errorf("with LOCALAPPDATA: got %q, want %q", got, want)
	}

	got, err = windowsDataDir(func(key string) string {
		if key == "APPDATA" {
			return roaming
		}
		return ""
	})
	if err != nil {
		t.Fatal(err)
	}
	if want := filepath.Join(roaming, AppName); got != want {
		t.Errorf("with APPDATA only: got %q, want %q", got, want)
	}
}
