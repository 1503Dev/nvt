//go:build !shim

package nvt

import (
	"archive/tar"
	"compress/gzip"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/ulikunitz/xz"
)

// ExtractDeb extracts a Debian package into dest. Only files below the
// Termux prefix (".../files/usr/") are extracted, so the result has the same
// layout as a normal Node.js installation (bin/, lib/, ...).
func ExtractDeb(debPath, dest string) error {
	f, err := os.Open(debPath)
	if err != nil {
		return err
	}
	defer f.Close()

	magic := make([]byte, 8)
	if _, err := io.ReadFull(f, magic); err != nil {
		return fmt.Errorf("%s: %w", T("deb.failed.to.read.deb.file"), err)
	}
	if string(magic) != "!<arch>\n" {
		return fmt.Errorf("%s", T("deb.is.not.a.valid.deb", debPath))
	}

	for {
		header := make([]byte, 60)
		_, err := io.ReadFull(f, header)
		if err == io.EOF {
			break
		}
		if err != nil {
			return fmt.Errorf("%s: %w", T("deb.failed.to.read.deb.file"), err)
		}

		name := strings.TrimSuffix(strings.TrimSpace(string(header[0:16])), "/")
		sizeField := strings.TrimSpace(string(header[48:58]))
		size, err := strconv.ParseInt(sizeField, 10, 64)
		if err != nil || size < 0 {
			return fmt.Errorf("%s", T("deb.invalid.deb.file.bad.member", sizeField))
		}

		dataOffset, err := f.Seek(0, io.SeekCurrent)
		if err != nil {
			return err
		}

		if strings.HasPrefix(name, "data.tar") {
			reader := io.NewSectionReader(f, dataOffset, size)
			switch {
			case strings.HasSuffix(name, ".xz"):
				xzReader, err := xz.NewReader(reader)
				if err != nil {
					return fmt.Errorf("%s: %w", T("archive.failed.to.extract", name), err)
				}
				return extractTermuxTar(xzReader, dest)
			case strings.HasSuffix(name, ".gz"):
				gzReader, err := gzip.NewReader(reader)
				if err != nil {
					return fmt.Errorf("%s: %w", T("archive.failed.to.extract", name), err)
				}
				defer gzReader.Close()
				return extractTermuxTar(gzReader, dest)
			default:
				return fmt.Errorf("%s", T("deb.unsupported.deb.data.compression", name))
			}
		}

		// ar members are 2-byte aligned.
		next := dataOffset + size + size%2
		if _, err := f.Seek(next, io.SeekStart); err != nil {
			return err
		}
	}
	return fmt.Errorf("%s", T("deb.deb.file.contains.no.data"))
}

func extractTermuxTar(r io.Reader, dest string) error {
	tr := tar.NewReader(r)
	for {
		hdr, err := tr.Next()
		if err == io.EOF {
			return nil
		}
		if err != nil {
			return fmt.Errorf("%s: %w", T("deb.failed.to.extract.deb.data"), err)
		}

		rel := termuxUsrPath(hdr.Name)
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
			linkRel := termuxUsrPath(hdr.Linkname)
			linkTarget, err := safeArchivePath(dest, linkRel)
			if err != nil {
				return err
			}
			if err := os.MkdirAll(filepath.Dir(target), 0o755); err != nil {
				return err
			}
			_ = os.Remove(target)
			if err := os.Link(linkTarget, target); err != nil {
				if err := copyArchiveFile(linkTarget, target, hdr.FileInfo().Mode()); err != nil {
					return err
				}
			}
		}
	}
}

// termuxUsrPath maps an absolute deb member such as
// "./data/data/com.termux/files/usr/bin/node" to "bin/node".
func termuxUsrPath(name string) string {
	name = strings.TrimPrefix(normalizeArchiveName(name), "./")
	const marker = "/usr/"
	if i := strings.Index(name, marker); i >= 0 {
		return name[i+len(marker):]
	}
	if strings.HasPrefix(name, "usr/") {
		return name[len("usr/"):]
	}
	return ""
}
