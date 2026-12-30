package jvm

import (
	"archive/zip"
	"fmt"
	"os"
)

func Unzip(src, dest string) error {
	r, err := zip.OpenReader(src)
	if err != nil {
		return err
	}
	defer r.Close()

	for _, f := range r.File {
		if err := extractZipEntry(f, dest); err != nil {
			return err
		}
	}
	return nil
}

func extractZipEntry(f *zip.File, dest string) error {
	if f.Mode()&os.ModeSymlink != 0 {
		return fmt.Errorf("symlink entries are not allowed in zip archive: %s", f.Name)
	}
	fpath, err := safeArchiveTarget(dest, f.Name)
	if err != nil {
		return err
	}
	if f.FileInfo().IsDir() {
		return os.MkdirAll(fpath, 0755)
	}
	rc, err := f.Open()
	if err != nil {
		return err
	}
	err = writeArchiveFile(fpath, archiveFileMode(f.Mode()), rc)
	closeErr := rc.Close()
	if err != nil {
		return err
	}
	return closeErr
}
