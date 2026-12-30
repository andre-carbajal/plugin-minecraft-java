package jvm

import (
	"archive/tar"
	"compress/gzip"
	"fmt"
	"io"
	"os"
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
	if header.Typeflag == tar.TypeSymlink || header.Typeflag == tar.TypeLink {
		return fmt.Errorf("symlink entries are not allowed in tar archive: %s", header.Name)
	}
	target, err := safeArchiveTarget(dest, header.Name)
	if err != nil {
		return err
	}

	switch header.Typeflag {
	case tar.TypeDir:
		return os.MkdirAll(target, 0755)
	case tar.TypeReg:
		return writeArchiveFile(target, archiveFileMode(os.FileMode(header.Mode)), tr)
	default:
		return nil
	}
}
