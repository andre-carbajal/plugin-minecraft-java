package jvm

import (
	"fmt"
	"io"
	"os"
	"path/filepath"
	"runtime"
	"strings"
)

func safeArchiveTarget(dest, name string) (string, error) {
	if strings.ContainsRune(name, '\\') || filepath.IsAbs(name) {
		return "", fmt.Errorf("illegal archive entry: %s", name)
	}
	cleanDest := filepath.Clean(dest)
	target := filepath.Join(cleanDest, filepath.FromSlash(name))
	if !strings.HasPrefix(target, cleanDest+string(os.PathSeparator)) {
		return "", fmt.Errorf("illegal archive path: %s", target)
	}
	return target, nil
}

func archiveFileMode(raw os.FileMode) os.FileMode {
	if raw&0111 != 0 {
		return 0755
	}
	return 0644
}

func writeArchiveFile(target string, mode os.FileMode, r io.Reader) error {
	if err := os.MkdirAll(filepath.Dir(target), 0755); err != nil {
		return err
	}
	outFile, err := os.OpenFile(target, os.O_WRONLY|os.O_CREATE|os.O_TRUNC, mode)
	if err != nil {
		return err
	}
	if _, err := io.Copy(outFile, r); err != nil {
		_ = outFile.Close()
		return err
	}
	if runtime.GOOS != "windows" {
		if err := outFile.Chmod(mode); err != nil {
			_ = outFile.Close()
			return err
		}
	}
	return outFile.Close()
}
