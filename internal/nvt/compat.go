package nvt

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

// nodeCompatible reports whether the installed node binary can run on the
// current system. For dynamically linked ELF binaries this means its program
// interpreter (for example /lib/ld-linux-aarch64.so.1 or /system/bin/linker64)
// exists. Non-ELF files are treated as compatible so tests and wrapper scripts
// are not rejected.
func nodeCompatible(versionDir string) bool {
	node := NodeBinary(versionDir)
	if !fileExists(node) {
		return false
	}
	interp, err := elfInterpreter(node)
	if err != nil || interp == "" {
		return true
	}
	_, statErr := os.Stat(interp)
	return statErr == nil
}

// classifyInstalled splits installed versions into ones that can run on this
// system and ones whose dynamic loader is missing (for example glibc Node
// installations inside Termux).
func classifyInstalled(versions []string, versionsDir string) (compatible, incompatible []string) {
	for _, v := range versions {
		dir := filepath.Join(versionsDir, v)
		if fileExists(NodeBinary(dir)) && nodeCompatible(dir) {
			compatible = append(compatible, v)
		} else {
			incompatible = append(incompatible, v)
		}
	}
	return compatible, incompatible
}

func incompatibleVersionError(version string) error {
	return fmt.Errorf("%s", T(
		"Node.js %s 与当前系统不兼容（缺少它需要的动态加载器）\n"+
			"Termux/Android 请运行: nvt install %s\n"+
			"该命令会从 Termux 软件源安装 bionic 版本",
		"Node.js %s is incompatible with this system (its dynamic loader is missing)\n"+
			"On Termux/Android run: nvt install %s\n"+
			"That installs the bionic build from the Termux repository",
		version, version,
	))
}

func isLTSRequest(requested string) bool {
	return strings.EqualFold(strings.TrimSpace(requested), "lts")
}

// ltsVersions filters versions down to those marked as LTS in config.
func ltsVersions(cfg *Config, versions []string) []string {
	var out []string
	for _, v := range versions {
		if cfg.IsLTS(v) {
			out = append(out, v)
		}
	}
	return out
}
