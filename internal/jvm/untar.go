package jvm

import (
	"archive/tar"
	"compress/gzip"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
)

func Untar(src, dest string) error {
	file, err := os.Open(src)
	if err != nil {
		return err
	}
	defer file.Close()

	gzr, err := gzip.NewReader(file)
	if err != nil {
		return err
	}
	defer gzr.Close()

	tr := tar.NewReader(gzr)
	for {
		header, err := tr.Next()
		if err == io.EOF {
			return nil
		}
		if err != nil {
			return err
		}
		if err := extractTarEntry(tr, header, dest); err != nil {
			return err
		}
	}
}

func extractTarEntry(tr *tar.Reader, header *tar.Header, dest string) error {
	target, err := safeArchiveTarget(dest, header.Name)
	if err != nil {
		return err
	}

	switch header.Typeflag {
	case tar.TypeSymlink:
		return validateTarSymlink(dest, target, header)
	case tar.TypeLink:
		if _, err := safeArchiveTarget(dest, header.Linkname); err != nil {
			return fmt.Errorf("hardlink escapes archive destination: %s -> %s", header.Name, header.Linkname)
		}
		return nil
	case tar.TypeDir:
		return os.MkdirAll(target, 0755)
	case tar.TypeReg:
		return writeArchiveFile(target, archiveFileMode(os.FileMode(header.Mode)), tr)
	default:
		return nil
	}
}

func validateTarSymlink(dest, target string, header *tar.Header) error {
	if strings.ContainsRune(header.Linkname, '\\') || filepath.IsAbs(header.Linkname) {
		return fmt.Errorf("unsafe symlink entry in tar archive: %s -> %s", header.Name, header.Linkname)
	}
	cleanDest := filepath.Clean(dest)
	resolved := filepath.Clean(filepath.Join(filepath.Dir(target), filepath.FromSlash(header.Linkname)))
	if resolved != cleanDest && !strings.HasPrefix(resolved, cleanDest+string(os.PathSeparator)) {
		return fmt.Errorf("symlink escapes archive destination: %s -> %s", header.Name, header.Linkname)
	}
	// Skip creating benign intra-archive symlinks (e.g., Adoptium legal/ notices)
	// so subsequent entries cannot follow symlinks on disk.
	return nil
}
