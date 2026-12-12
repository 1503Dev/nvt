package nvt

import (
	"os"
	"runtime"
)

// NodeBinary returns the path of the node executable inside a version dir.
func NodeBinary(versionDir string) string {
	if runtime.GOOS == "windows" {
		return versionDir + `\node.exe`
	}
	return versionDir + "/bin/node"
}

// npmCLIPath returns the path of npm's JavaScript entry point inside a version
// dir. npm is executed through the selected node binary so that it always uses
// the version chosen by the shim, even when --nvt-use was passed.
func npmCLIPath(versionDir string) string {
	if runtime.GOOS == "windows" {
		return versionDir + `\node_modules\npm\bin\npm-cli.js`
	}
	return versionDir + "/lib/node_modules/npm/bin/npm-cli.js"
}

// npxCLIPath returns the path of npx's JavaScript entry point.
func npxCLIPath(versionDir string) string {
	if runtime.GOOS == "windows" {
		return versionDir + `\node_modules\npm\bin\npx-cli.js`
	}
	return versionDir + "/lib/node_modules/npm/bin/npx-cli.js"
}

func fileExists(path string) bool {
	fi, err := os.Stat(path)
	return err == nil && !fi.IsDir()
}

func formatInstalled(versions []string) string {
	if len(versions) == 0 {
		return T("install.none")
	}
	s := ""
	for i, v := range versions {
		if i > 0 {
			s += ", "
		}
		s += v
	}
	return s
}
