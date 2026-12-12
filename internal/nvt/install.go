//go:build !shim

package nvt

import (
	"context"
	"fmt"
	"io"
	"os"
	"path/filepath"
)

// distributionForCurrent can be replaced in tests.
var distributionForCurrent = DistributionFor

// Install downloads, verifies and installs a Node.js version.
func Install(ctx context.Context, requested string, out io.Writer) error {
	if termuxMode() {
		return installTermux(ctx, requested, out)
	}

	mirror := Mirror()
	version, err := ResolveInstallVersion(ctx, requested)
	if err != nil {
		return err
	}

	lts := isLTSRequest(requested)
	if status, ltsErr := fetchVersionLTS(ctx, version); ltsErr != nil {
		if !lts {
			fmt.Fprintf(os.Stderr, T("install.warning.could.not.determine.whether"), version, ltsErr)
		}
	} else {
		lts = status
	}

	versionsDir, err := VersionsDir()
	if err != nil {
		return err
	}
	if err := os.MkdirAll(versionsDir, 0o755); err != nil {
		return fmt.Errorf("%s: %w", T("install.failed.to.create.the.versions"), err)
	}

	cfg, err := LoadConfig()
	if err != nil {
		return err
	}

	finalDir := filepath.Join(versionsDir, version)
	if fileExists(NodeBinary(finalDir)) {
		cfg.Add(version)
		cfg.SetLTS(version, lts)
		if cfg.Default == "" {
			cfg.Default = version
		}
		if err := cfg.Save(); err != nil {
			return err
		}
		fmt.Fprintf(out, T("install.node.js.is.already.installed"), version)
		return nil
	}

	// Remove a leftover/corrupt directory before installing again.
	if _, err := os.Stat(finalDir); err == nil {
		if err := os.RemoveAll(finalDir); err != nil {
			return fmt.Errorf("%s: %w", T("install.failed.to.clean.up.the", finalDir), err)
		}
	}

	archive, err := distributionForCurrent(version)
	if err != nil {
		return err
	}
	url := mirror + "/" + version + "/" + archive.FileName
	fmt.Fprintf(out, T("install.installing.node.js"), version)
	fmt.Fprintf(out, T("install.download.url"), url)

	tmpDir, err := os.MkdirTemp(versionsDir, ".nvt-download-")
	if err != nil {
		return fmt.Errorf("%s: %w", T("install.failed.to.create.a.temporary"), err)
	}
	defer os.RemoveAll(tmpDir)

	archivePath := filepath.Join(tmpDir, archive.FileName)
	if err := downloadFile(ctx, url, archivePath); err != nil {
		return err
	}
	if err := verifyChecksum(archivePath, mirror, version, archive.FileName); err != nil {
		return err
	}

	extractDir := filepath.Join(tmpDir, "extract")
	if err := ExtractArchive(archivePath, extractDir); err != nil {
		return err
	}
	if !fileExists(NodeBinary(extractDir)) {
		return fmt.Errorf("%s", T("install.the.archive.does.not.contain"))
	}

	if err := os.Rename(extractDir, finalDir); err != nil {
		return fmt.Errorf("%s: %w", T("install.failed.to.move.to", finalDir), err)
	}

	cfg.Add(version)
	cfg.SetLTS(version, lts)
	wasDefault := cfg.Default == ""
	if wasDefault {
		cfg.Default = version
	}
	if err := cfg.Save(); err != nil {
		return err
	}

	fmt.Fprintf(out, T("install.node.js.installed"), version, finalDir)
	if wasDefault {
		fmt.Fprintf(out, T("install.set.as.the.default.version"))
	}
	return nil
}

// Uninstall removes an installed Node.js version.
func Uninstall(requested string, out io.Writer) error {
	cfg, err := LoadConfig()
	if err != nil {
		return err
	}

	var version string
	if isLTSRequest(requested) {
		lts := ltsVersions(cfg, cfg.Installed)
		if len(lts) == 0 {
			return fmt.Errorf("%s", T("install.no.lts.version.is.installed"))
		}
		version, err = MatchVersion(lts, "latest")
	} else {
		version, err = MatchVersion(cfg.Installed, requested)
	}
	if err != nil {
		return fmt.Errorf("%v\n%s", err, T("install.installed.versions", formatInstalled(cfg.Installed)))
	}

	dir, err := VersionDir(version)
	if err != nil {
		return err
	}
	if err := os.RemoveAll(dir); err != nil {
		return fmt.Errorf("%s: %w", T("install.failed.to.remove", dir), err)
	}

	cfg.Remove(version)
	if err := cfg.Save(); err != nil {
		return err
	}

	fmt.Fprintf(out, T("install.uninstalled.node.js"), version)
	if cfg.Default == "" {
		fmt.Fprintf(out, T("install.there.is.no.default.version"))
	}
	return nil
}

// Use sets the default Node.js version.
func Use(requested string, out io.Writer) error {
	cfg, err := LoadConfig()
	if err != nil {
		return err
	}

	versionsDir, err := VersionsDir()
	if err != nil {
		return err
	}
	compatible, incompatible := classifyInstalled(cfg.Installed, versionsDir)

	if len(cfg.Installed) == 0 {
		return fmt.Errorf("%s", T("install.no.node.js.version.is", requested))
	}

	var version string
	if isLTSRequest(requested) {
		ltsCompatible := ltsVersions(cfg, compatible)
		if len(ltsCompatible) == 0 {
			if ltsIncompatible := ltsVersions(cfg, incompatible); len(ltsIncompatible) > 0 {
				return incompatibleVersionError(ltsIncompatible[len(ltsIncompatible)-1])
			}
			return fmt.Errorf("%s", T("install.no.lts.version.is.installed.2"))
		}
		version, err = MatchVersion(ltsCompatible, "latest")
	} else {
		version, err = MatchVersion(compatible, requested)
	}
	if err != nil {
		if v, matchErr := MatchVersion(incompatible, requested); matchErr == nil {
			return incompatibleVersionError(v)
		}
		if len(compatible) == 0 {
			return fmt.Errorf("%s", T("install.no.installed.version.is.compatible", formatInstalled(incompatible), requested))
		}
		return fmt.Errorf("%v\n%s", err, T("install.available.versions", formatInstalled(compatible)))
	}

	dir, err := VersionDir(version)
	if err != nil {
		return err
	}
	if !fileExists(NodeBinary(dir)) {
		return fmt.Errorf("%s", T("install.the.node.js.installation.is", version, dir, version))
	}

	cfg.Default = version
	if err := cfg.Save(); err != nil {
		return err
	}
	fmt.Fprintf(out, T("install.default.node.js.version.set"), version)
	return nil
}

// List prints installed versions and marks the default one.
func List(out io.Writer) error {
	cfg, err := LoadConfig()
	if err != nil {
		return err
	}

	if len(cfg.Installed) == 0 {
		fmt.Fprintln(out, T("install.no.node.js.version.is.2"))
		fmt.Fprintln(out, T("install.try.nvt.install.latest"))
		return nil
	}

	fmt.Fprintln(out, T("install.installed.node.js.versions"))
	for _, v := range cfg.Installed {
		marker := "  "
		if v == cfg.Default {
			marker = "* "
		}
		dir, _ := VersionDir(v)
		note := ""
		if !fileExists(NodeBinary(dir)) {
			note = T("install.installation.directory.missing")
		} else if !nodeCompatible(dir) {
			note = T("install.incompatible.with.this.system")
		}
		if cfg.IsLTS(v) {
			note += "  (LTS)"
		}
		fmt.Fprintf(out, "%s%s%s\n", marker, v, note)
	}
	if cfg.Default != "" {
		fmt.Fprintf(out, T("install.message"), cfg.Default)
	} else {
		fmt.Fprintln(out, T("install.message.2"))
	}
	return nil
}
