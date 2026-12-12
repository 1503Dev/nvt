//go:build !shim

package nvt

import (
	"runtime"
	"strings"
)

// ArchiveInfo describes the Node.js distribution archive for this platform.
type ArchiveInfo struct {
	FileName string
	Ext      string // "tar.gz" or "zip"
}

// DistributionFor maps the current OS/arch to the naming used by nodejs.org.
func DistributionFor(version string) (ArchiveInfo, error) {
	return distributionFor(version, runtime.GOOS, runtime.GOARCH)
}

func distributionFor(version, goos, goarch string) (ArchiveInfo, error) {
	osName, err := distOS(goos)
	if err != nil {
		return ArchiveInfo{}, err
	}
	archName, err := distArch(goarch)
	if err != nil {
		return ArchiveInfo{}, err
	}

	ext := "tar.gz"
	if goos == "windows" {
		ext = "zip"
	}
	return ArchiveInfo{
		FileName: "node-" + version + "-" + osName + "-" + archName + "." + ext,
		Ext:      ext,
	}, nil
}

func distOS(goos string) (string, error) {
	switch goos {
	case "linux":
		return "linux", nil
	case "windows":
		return "win", nil
	case "darwin":
		return "darwin", nil
	case "freebsd":
		return "freebsd", nil
	case "aix":
		return "aix", nil
	default:
		return "", &UnsupportedPlatformError{OS: goos}
	}
}

func distArch(goarch string) (string, error) {
	switch goarch {
	case "amd64":
		return "x64", nil
	case "386":
		return "x86", nil
	case "arm64":
		return "arm64", nil
	case "arm":
		return "armv7l", nil
	case "ppc64le":
		return "ppc64le", nil
	case "s390x":
		return "s390x", nil
	default:
		return "", &UnsupportedPlatformError{Arch: goarch}
	}
}

// UnsupportedPlatformError is returned when nodejs.org has no build for the
// current OS/arch pair.
type UnsupportedPlatformError struct {
	OS   string
	Arch string
}

func (e *UnsupportedPlatformError) Error() string {
	parts := make([]string, 0, 2)
	if e.OS != "" {
		parts = append(parts, T("platform.os")+e.OS)
	}
	if e.Arch != "" {
		parts = append(parts, T("platform.arch")+e.Arch)
	}
	return T("platform.node.js.has.no.official") + strings.Join(parts, ", ")
}
