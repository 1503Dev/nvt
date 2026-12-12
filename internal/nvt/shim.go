package nvt

import (
	"fmt"
	"os"
	"os/exec"
	"path"
	"path/filepath"
	"strings"
)

// ShimMode determines whether the shim should act as node or npm based on the
// name it was invoked as.
func ShimMode(executable string) (string, error) {
	// Accept both slash styles so the logic is testable on every platform.
	name := path.Base(strings.ReplaceAll(executable, `\`, "/"))
	name = strings.TrimSuffix(strings.ToLower(name), ".exe")
	switch name {
	case "node", "nodejs":
		return "node", nil
	case "npm":
		return "npm", nil
	case "npx":
		return "npx", nil
	default:
		return "", fmt.Errorf("%s", T("shim.unrecognized.program.name.rename.nvti", executable))
	}
}

// ShimOptions is the result of parsing the shim's own command line.
type ShimOptions struct {
	// Use is the value of --nvt-use, or "" when it was not given.
	Use string
	// Args is everything that must be forwarded verbatim to Node.js/npm.
	Args []string
}

// ParseShimArgs extracts --nvt-use from args. Only flags before the first
// positional argument are inspected; everything else is forwarded verbatim,
// in order, to Node.js/npm/npx.
func ParseShimArgs(args []string) (ShimOptions, error) {
	var opts ShimOptions
	for i := 0; i < len(args); i++ {
		arg := args[i]
		switch {
		case arg == "--":
			opts.Args = append(opts.Args, args[i:]...)
			return opts, nil
		case arg == "--nvt-use":
			if i+1 >= len(args) {
				return ShimOptions{}, fmt.Errorf("%s", T("shim.nvt.use.requires.a.version"))
			}
			opts.Use = args[i+1]
			i++
		case strings.HasPrefix(arg, "--nvt-use="):
			opts.Use = strings.TrimPrefix(arg, "--nvt-use=")
		default:
			opts.Args = append(opts.Args, arg)
			if !strings.HasPrefix(arg, "-") {
				opts.Args = append(opts.Args, args[i+1:]...)
				return opts, nil
			}
		}
	}
	if opts.Use != "" && strings.TrimSpace(opts.Use) == "" {
		return ShimOptions{}, fmt.Errorf("%s", T("shim.nvt.use.requires.a.version"))
	}
	return opts, nil
}

// ResolveShimVersion selects the version directory used by the shim.
func ResolveShimVersion(cfg *Config, versionsDir, requested string) (version, dir string, err error) {
	if strings.TrimSpace(requested) == "" {
		if cfg.Default == "" {
			if len(cfg.Installed) == 0 {
				return "", "", fmt.Errorf("%s", T("shim.no.node.js.version.is"))
			}
			return "", "", fmt.Errorf("%s", T("shim.no.default.node.js.version"))
		}
		requested = cfg.Default
	}

	// A full version that exists on disk is accepted even if config.json is
	// stale or was edited by hand, as long as it can run on this system.
	normalized := NormalizeVersion(requested)
	if IsFullVersion(normalized) {
		candidateDir := filepath.Join(versionsDir, normalized)
		if fileExists(NodeBinary(candidateDir)) {
			if nodeCompatible(candidateDir) {
				return normalized, candidateDir, nil
			}
			return "", "", incompatibleVersionError(normalized)
		}
	}

	compatible, incompatible := classifyInstalled(cfg.Installed, versionsDir)
	if isLTSRequest(requested) {
		ltsCompatible := ltsVersions(cfg, compatible)
		if len(ltsCompatible) == 0 {
			if ltsIncompatible := ltsVersions(cfg, incompatible); len(ltsIncompatible) > 0 {
				return "", "", incompatibleVersionError(ltsIncompatible[len(ltsIncompatible)-1])
			}
			return "", "", fmt.Errorf("%s", T("install.no.lts.version.is.installed.2"))
		}
		version, err = MatchVersion(ltsCompatible, "latest")
	} else {
		version, err = MatchVersion(compatible, requested)
	}
	if err != nil {
		if v, matchErr := MatchVersion(incompatible, requested); matchErr == nil {
			return "", "", incompatibleVersionError(v)
		}
		if len(cfg.Installed) == 0 {
			return "", "", fmt.Errorf("%s", T("install.no.node.js.version.is", requested))
		}
		if len(compatible) == 0 {
			return "", "", fmt.Errorf("%s", T("install.no.installed.version.is.compatible", formatInstalled(incompatible), requested))
		}
		return "", "", fmt.Errorf("%v\n%s", err, T("install.available.versions", formatInstalled(compatible)))
	}

	dir = filepath.Join(versionsDir, version)
	if !fileExists(NodeBinary(dir)) {
		return "", "", fmt.Errorf("%s", T("install.the.node.js.installation.is", version, dir, version))
	}
	return version, dir, nil
}

// NewShimCommand builds the real Node.js or npm command for a version dir.
func NewShimCommand(mode, versionDir string, args []string) (*exec.Cmd, error) {
	node := NodeBinary(versionDir)
	if !fileExists(node) {
		return nil, fmt.Errorf("%s", T("shim.node.executable.not.found", node))
	}

	var cmd *exec.Cmd
	switch mode {
	case "node":
		cmd = exec.Command(node, args...)
	case "npm", "npx":
		var cliPath, label string
		if mode == "npm" {
			cliPath, label = npmCLIPath(versionDir), "npm"
		} else {
			cliPath, label = npxCLIPath(versionDir), "npx"
		}
		if !fileExists(cliPath) {
			return nil, fmt.Errorf("%s", T("shim.cli.not.found", label, cliPath))
		}
		cliArgs := make([]string, 0, len(args)+1)
		cliArgs = append(cliArgs, cliPath)
		cliArgs = append(cliArgs, args...)
		cmd = exec.Command(node, cliArgs...)
	default:
		return nil, fmt.Errorf("%s", T("shim.unknown.shim.mode", mode))
	}

	cmd.Stdin = os.Stdin
	cmd.Stdout = os.Stdout
	cmd.Stderr = os.Stderr
	cmd.Env = envWithVersionPath(versionDir)
	return cmd, nil
}

// RunShim executes the node/npm/npx shim. argv[0] is the name the shim was
// invoked as (node, npm or npx) and the remaining elements are forwarded to
// the real Node.js process. It returns the process exit code.
func RunShim(argv []string) int {
	mode, err := ShimMode(argv[0])
	if err != nil {
		fmt.Fprintln(os.Stderr, "nvt-shim:", err)
		return 1
	}
	return RunShimAs(mode, argv[1:])
}

// RunShimAs executes the shim with an explicit mode ("node", "npm" or "npx").
// It lets the nvt manager provide the same behaviour as the shim binaries.
func RunShimAs(mode string, args []string) int {
	cmd, err := shimCommand(mode, args)
	if err != nil {
		fmt.Fprintln(os.Stderr, "nvt-shim:", err)
		return 1
	}
	return RunShimCommand(cmd)
}

func shimCommand(mode string, args []string) (*exec.Cmd, error) {
	opts, err := ParseShimArgs(args)
	if err != nil {
		return nil, err
	}

	cfg, err := LoadConfig()
	if err != nil {
		return nil, err
	}

	versionsDir, err := VersionsDir()
	if err != nil {
		return nil, err
	}

	_, versionDir, err := ResolveShimVersionWithFile(cfg, versionsDir, opts.Use, NodeVersionFile("."))
	if err != nil {
		return nil, err
	}

	return NewShimCommand(mode, versionDir, opts.Args)
}

// RunShimCommand starts the command and waits for it, returning its exit code.
func RunShimCommand(cmd *exec.Cmd) int {
	if err := cmd.Start(); err != nil {
		fmt.Fprintf(os.Stderr, T("shim.nvt.failed.to.start"), cmd.Path, err)
		if hint := missingLoaderHint(cmd.Path); hint != "" {
			fmt.Fprintln(os.Stderr, hint)
		}
		return 127
	}
	forwardSignals(cmd)
	if err := cmd.Wait(); err != nil {
		code := ExitCode(err)
		if code == 0 {
			code = 1
		}
		return code
	}
	return 0
}

// envWithVersionPath prepends the selected version's binary directory to PATH
// so that child processes (npm lifecycle scripts, child_process.spawn("node"))
// use the same Node.js version.
func envWithVersionPath(versionDir string) []string {
	binDir := versionDir
	if !isWindows() {
		binDir = filepath.Join(versionDir, "bin")
	}
	prefix := binDir + string(os.PathListSeparator)

	env := os.Environ()
	for i, entry := range env {
		key, value, ok := strings.Cut(entry, "=")
		if ok && strings.EqualFold(key, "PATH") {
			env[i] = key + "=" + prefix + value
			return env
		}
	}
	return append(env, "PATH="+binDir)
}

func isWindows() bool {
	return os.PathSeparator == '\\'
}
