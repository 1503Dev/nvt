//go:build !shim

package nvt

import (
	"archive/tar"
	"archive/zip"
	"compress/gzip"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
)

// ExtractArchive extracts a Node.js .tar.gz or .zip archive into dest.
// The single top-level directory used by official Node.js archives (for
// example "node-v22.1.0-linux-x64") is stripped, so dest directly contains
// bin/, lib/, node.exe, and so on.
func ExtractArchive(archivePath, dest string) error {
	if strings.HasSuffix(strings.ToLower(archivePath), ".zip") {
		return extractZip(archivePath, dest)
	}
	return extractTarGz(archivePath, dest)
}

func extractTarGz(archivePath, dest string) error {
	f, err := os.Open(archivePath)
	if err != nil {
		return err
	}
	defer f.Close()

	gz, err := gzip.NewReader(f)
	if err != nil {
		return fmt.Errorf("%s: %w", T("archive.failed.to.extract", archivePath), err)
	}
	defer gz.Close()

	tr := tar.NewReader(gz)
	root := ""
	for {
		hdr, err := tr.Next()
		if err == io.EOF {
			break
		}
		if err != nil {
			return fmt.Errorf("%s: %w", T("archive.failed.to.extract", archivePath), err)
		}

		if root == "" {
			first := firstComponent(hdr.Name)
			if strings.HasPrefix(first, "node-") {
				root = first
			}
		}
		rel := stripArchiveRoot(hdr.Name, root)
		if rel == "" {
			continue
		}
		target, err := safeArchivePath(dest, rel)
		if err != nil {
			return err
		}
		if target == "" {
			continue
		}

		switch hdr.Typeflag {
		case tar.TypeDir:
			if err := os.MkdirAll(target, dirMode(hdr.FileInfo().Mode())); err != nil {
				return err
			}
		case tar.TypeReg, tar.TypeRegA:
			if err := writeArchiveFile(target, tr, hdr.FileInfo().Mode()); err != nil {
				return err
			}
		case tar.TypeSymlink:
			if err := writeArchiveSymlink(target, hdr.Linkname); err != nil {
				return err
			}
		case tar.TypeLink:
			linkRel := stripArchiveRoot(hdr.Linkname, root)
			linkTarget, err := safeArchivePath(dest, linkRel)
			if err != nil {
				return err
			}
			if err := os.MkdirAll(filepath.Dir(target), 0o755); err != nil {
				return err
			}
			_ = os.Remove(target)
			if err := os.Link(linkTarget, target); err != nil {
				// Fall back to copying when hard links are unsupported.
				if err := copyArchiveFile(linkTarget, target, hdr.FileInfo().Mode()); err != nil {
					return err
				}
			}
		default:
			// Ignore character devices, FIFOs, extended headers, etc.
		}
	}
	return nil
}

func extractZip(archivePath, dest string) error {
	zr, err := zip.OpenReader(archivePath)
	if err != nil {
		return fmt.Errorf("%s: %w", T("archive.failed.to.extract", archivePath), err)
	}
	defer zr.Close()

	root := ""
	if len(zr.File) > 0 {
		first := firstComponent(zr.File[0].Name)
		if strings.HasPrefix(first, "node-") {
			root = first
		}
	}

	for _, zf := range zr.File {
		rel := stripArchiveRoot(zf.Name, root)
		if rel == "" {
			continue
		}
		target, err := safeArchivePath(dest, rel)
		if err != nil {
			return err
		}
		if target == "" {
			continue
		}

		mode := zf.Mode()
		if mode.IsDir() || strings.HasSuffix(zf.Name, "/") {
			if err := os.MkdirAll(target, dirMode(mode)); err != nil {
				return err
			}
			continue
		}

		rc, err := zf.Open()
		if err != nil {
			return err
		}
		if mode&os.ModeSymlink != 0 {
			data, readErr := io.ReadAll(rc)
			rc.Close()
			if readErr != nil {
				return readErr
			}
			if err := writeArchiveSymlink(target, string(data)); err != nil {
				return err
			}
			continue
		}

		err = writeArchiveFile(target, rc, mode)
		rc.Close()
		if err != nil {
			return err
		}
	}
	return nil
}

func writeArchiveFile(target string, r io.Reader, mode os.FileMode) error {
	if err := os.MkdirAll(filepath.Dir(target), 0o755); err != nil {
		return err
	}
	_ = os.Remove(target)

	f, err := os.OpenFile(target, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, fileMode(mode))
	if err != nil {
		return err
	}
	if _, err := io.Copy(f, r); err != nil {
		f.Close()
		return err
	}
	return f.Close()
}

func copyArchiveFile(src, target string, mode os.FileMode) error {
	in, err := os.Open(src)
	if err != nil {
		return err
	}
	defer in.Close()
	return writeArchiveFile(target, in, mode)
}

func writeArchiveSymlink(target, linkName string) error {
	if err := os.MkdirAll(filepath.Dir(target), 0o755); err != nil {
		return err
	}
	_ = os.Remove(target)
	if err := os.Symlink(linkName, target); err != nil {
		return fmt.Errorf("%s: %w", T("archive.failed.to.create.symlink", target), err)
	}
	return nil
}

func firstComponent(name string) string {
	name = normalizeArchiveName(name)
	name = strings.TrimPrefix(name, "./")
	if i := strings.Index(name, "/"); i >= 0 {
		return name[:i]
	}
	return name
}

func stripArchiveRoot(name, root string) string {
	name = normalizeArchiveName(name)
	name = strings.TrimPrefix(name, "./")
	if root == "" {
		return name
	}
	if name == root {
		return ""
	}
	prefix := root + "/"
	if strings.HasPrefix(name, prefix) {
		return name[len(prefix):]
	}
	return name
}

func normalizeArchiveName(name string) string {
	return strings.ReplaceAll(name, `\`, "/")
}

func safeArchivePath(dest, rel string) (string, error) {
	rel = filepath.FromSlash(rel)
	clean := filepath.Clean(rel)
	if clean == "." || clean == "" {
		return "", nil
	}
	if filepath.IsAbs(clean) {
		return "", fmt.Errorf("%s", T("archive.archive.contains.an.absolute.path", rel))
	}
	target := filepath.Join(dest, clean)
	check, err := filepath.Rel(dest, target)
	if err != nil || check == ".." || strings.HasPrefix(check, ".."+string(os.PathSeparator)) {
		return "", fmt.Errorf("%s", T("archive.archive.contains.a.path.outside", rel))
	}
	return target, nil
}

func dirMode(mode os.FileMode) os.FileMode {
	perm := mode.Perm()
	if perm == 0 {
		return 0o755
	}
	return perm | 0o700
}

func fileMode(mode os.FileMode) os.FileMode {
	perm := mode.Perm()
	if perm == 0 {
		return 0o644
	}
	return perm
}
