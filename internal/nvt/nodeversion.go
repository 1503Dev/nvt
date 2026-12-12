package nvt

import (
	"os"
	"path/filepath"
	"strings"
)

// NodeVersionFileName is the per-project version file read by the shim.
const NodeVersionFileName = ".node-version"

// NodeVersionFile returns the version spec from dir/.node-version, or "" when
// the file is missing or empty. Blank lines and comments are ignored.
func NodeVersionFile(dir string) string {
	data, err := os.ReadFile(filepath.Join(dir, NodeVersionFileName))
	if err != nil {
		return ""
	}
	for _, line := range strings.Split(string(data), "\n") {
		line = strings.TrimSpace(line)
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		return normalizeNodeVersionSpec(line)
	}
	return ""
}

// normalizeNodeVersionSpec maps common .node-version / .nvmrc spellings onto
// the version syntax understood by MatchVersion.
func normalizeNodeVersionSpec(spec string) string {
	lower := strings.ToLower(strings.TrimSpace(spec))
	switch {
	case strings.HasPrefix(lower, "lts/"):
		return "lts"
	case lower == "node" || lower == "stable":
		return "latest"
	default:
		return spec
	}
}

// ResolveShimVersionWithFile selects a version using the priority:
//
//	--nvt-use > .node-version > config default
//
// An explicit --nvt-use is strict: if it cannot be satisfied, an error is
// returned. An unusable .node-version is ignored silently so the shim never
// writes extra output when it is just forwarding to Node.js.
func ResolveShimVersionWithFile(cfg *Config, versionsDir, requested, nodeVersionFile string) (version, dir string, err error) {
	if strings.TrimSpace(requested) != "" {
		return ResolveShimVersion(cfg, versionsDir, requested)
	}

	if strings.TrimSpace(nodeVersionFile) != "" {
		version, dir, err = ResolveShimVersion(cfg, versionsDir, nodeVersionFile)
		if err == nil {
			return version, dir, nil
		}
	}

	return ResolveShimVersion(cfg, versionsDir, "")
}
