package nvt

import (
	"os"
	"path/filepath"
	"runtime"
)

const (
	// AppName is the directory name used below the platform data directory.
	AppName = "nvt"
	// VersionDirName is the subdirectory that holds installed Node.js versions.
	VersionDirName = "node_versions"
	// ConfigFileName is the name of the shared configuration file.
	ConfigFileName = "config.json"
)

// DataDir returns the platform data directory for nvt.
//
//	Windows: %LOCALAPPDATA%\nvt (falls back to %APPDATA%\nvt)
//	Linux:   $XDG_DATA_HOME/nvt or ~/.local/share/nvt
//	Others:  ~/.local/share/nvt
func DataDir() (string, error) {
	if runtime.GOOS == "windows" {
		return windowsDataDir(os.Getenv)
	}

	if xdg := os.Getenv("XDG_DATA_HOME"); xdg != "" {
		return filepath.Join(xdg, AppName), nil
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(home, ".local", "share", AppName), nil
}

// ConfigPath returns the full path of the shared configuration file.
func ConfigPath() (string, error) {
	dir, err := DataDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(dir, ConfigFileName), nil
}

// VersionsDir returns the directory that contains all installed versions.
func VersionsDir() (string, error) {
	dir, err := DataDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(dir, VersionDirName), nil
}

// VersionDir returns the installation directory of a single version.
func VersionDir(version string) (string, error) {
	dir, err := VersionsDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(dir, version), nil
}

// windowsDataDir prefers %LOCALAPPDATA% because Node.js installations are
// large, machine-specific binaries that should not roam with the user
// profile. %APPDATA% is kept as a fallback.
func windowsDataDir(getenv func(string) string) (string, error) {
	if local := getenv("LOCALAPPDATA"); local != "" {
		return filepath.Join(local, AppName), nil
	}
	if roaming := getenv("APPDATA"); roaming != "" {
		return filepath.Join(roaming, AppName), nil
	}
	dir, err := os.UserConfigDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(dir, AppName), nil
}
