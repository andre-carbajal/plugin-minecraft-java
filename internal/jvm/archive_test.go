package jvm

import (
	"archive/tar"
	"archive/zip"
	"bytes"
	"compress/gzip"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

func buildTestTarGzFile(t *testing.T, path string, entries []struct {
	hdr  tar.Header
	body string
}) {
	t.Helper()
	var buf bytes.Buffer
	gzw := gzip.NewWriter(&buf)
	tw := tar.NewWriter(gzw)
	for _, entry := range entries {
		hdr := entry.hdr
		if hdr.Typeflag == tar.TypeReg {
			hdr.Size = int64(len(entry.body))
		}
		if err := tw.WriteHeader(&hdr); err != nil {
			t.Fatal(err)
		}
		if hdr.Typeflag == tar.TypeReg {
			if _, err := tw.Write([]byte(entry.body)); err != nil {
				t.Fatal(err)
			}
		}
	}
	if err := tw.Close(); err != nil {
		t.Fatal(err)
	}
	if err := gzw.Close(); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, buf.Bytes(), 0644); err != nil {
		t.Fatal(err)
	}
}

func buildTestZipFile(t *testing.T, path string, entries []struct {
	name string
	mode os.FileMode
	body string
}) {
	t.Helper()
	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)
	for _, entry := range entries {
		hdr := &zip.FileHeader{Name: entry.name, Method: zip.Deflate}
		hdr.SetMode(entry.mode)
		w, err := zw.CreateHeader(hdr)
		if err != nil {
			t.Fatal(err)
		}
		if entry.mode&os.ModeDir == 0 && entry.body != "" {
			if _, err := w.Write([]byte(entry.body)); err != nil {
				t.Fatal(err)
			}
		}
	}
	if err := zw.Close(); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, buf.Bytes(), 0644); err != nil {
		t.Fatal(err)
	}
}

func TestUntarExtractsAndTruncatesExistingFiles(t *testing.T) {
	dir := t.TempDir()
	tarPath := filepath.Join(dir, "jre.tar.gz")
	dest := filepath.Join(dir, "out")
	if err := os.MkdirAll(filepath.Join(dest, "bin"), 0755); err != nil {
		t.Fatal(err)
	}
	// Longer pre-existing file ensures O_TRUNC clears trailing bytes.
	if err := os.WriteFile(filepath.Join(dest, "bin", "java"), []byte("very-long-stale-content"), 0644); err != nil {
		t.Fatal(err)
	}

	buildTestTarGzFile(t, tarPath, []struct {
		hdr  tar.Header
		body string
	}{
		{hdr: tar.Header{Name: "bin", Typeflag: tar.TypeDir, Mode: 0755}},
		{hdr: tar.Header{Name: "bin/java", Typeflag: tar.TypeReg, Mode: 0755}, body: "short"},
		{hdr: tar.Header{Name: "lib/readme.txt", Typeflag: tar.TypeReg, Mode: 0644}, body: "hello"},
	})

	if err := Untar(tarPath, dest); err != nil {
		t.Fatalf("Untar failed: %v", err)
	}
	got, err := os.ReadFile(filepath.Join(dest, "bin", "java"))
	if err != nil || string(got) != "short" {
		t.Fatalf("expected truncated file 'short', got %q err=%v", got, err)
	}
	if runtime.GOOS != "windows" {
		info, _ := os.Stat(filepath.Join(dest, "bin", "java"))
		if info.Mode().Perm() != 0755 {
			t.Fatalf("expected 0755 mode for executable, got %04o", info.Mode().Perm())
		}
		libInfo, _ := os.Stat(filepath.Join(dest, "lib", "readme.txt"))
		if libInfo.Mode().Perm() != 0644 {
			t.Fatalf("expected 0644 mode for regular file, got %04o", libInfo.Mode().Perm())
		}
	}
}

func TestUntarRejectsSymlinksAndTraversal(t *testing.T) {
	dir := t.TempDir()
	symlinkTar := filepath.Join(dir, "symlink.tar.gz")
	buildTestTarGzFile(t, symlinkTar, []struct {
		hdr  tar.Header
		body string
	}{
		{hdr: tar.Header{Name: "evil", Typeflag: tar.TypeSymlink, Linkname: "/etc/passwd"}},
	})
	if err := Untar(symlinkTar, filepath.Join(dir, "out1")); err == nil || !strings.Contains(err.Error(), "symlink") {
		t.Fatalf("expected symlink error, got %v", err)
	}

	escapingSymlinkTar := filepath.Join(dir, "escaping-symlink.tar.gz")
	buildTestTarGzFile(t, escapingSymlinkTar, []struct {
		hdr  tar.Header
		body string
	}{
		{hdr: tar.Header{Name: "sub/evil", Typeflag: tar.TypeSymlink, Linkname: "../../outside"}},
	})
	if err := Untar(escapingSymlinkTar, filepath.Join(dir, "out-esc")); err == nil || !strings.Contains(err.Error(), "symlink") {
		t.Fatalf("expected escaping symlink error, got %v", err)
	}

	internalSymlinkTar := filepath.Join(dir, "internal-symlink.tar.gz")
	buildTestTarGzFile(t, internalSymlinkTar, []struct {
		hdr  tar.Header
		body string
	}{
		{hdr: tar.Header{Name: "jre/legal/java.base/LICENSE", Typeflag: tar.TypeReg, Mode: 0644}, body: "ok"},
		{hdr: tar.Header{Name: "jre/legal/jdk.compiler/LICENSE", Typeflag: tar.TypeSymlink, Linkname: "../java.base/LICENSE"}},
	})
	if err := Untar(internalSymlinkTar, filepath.Join(dir, "out-ok")); err != nil {
		t.Fatalf("expected benign internal symlink to be safely skipped, got %v", err)
	}

	traversalTar := filepath.Join(dir, "traversal.tar.gz")
	buildTestTarGzFile(t, traversalTar, []struct {
		hdr  tar.Header
		body string
	}{
		{hdr: tar.Header{Name: "../escape.txt", Typeflag: tar.TypeReg, Mode: 0644}, body: "x"},
	})
	if err := Untar(traversalTar, filepath.Join(dir, "out2")); err == nil || !strings.Contains(err.Error(), "illegal") {
		t.Fatalf("expected traversal error, got %v", err)
	}
}

func TestUnzipExtractsAndRejectsSymlinksAndTraversal(t *testing.T) {
	dir := t.TempDir()
	zipPath := filepath.Join(dir, "jre.zip")
	dest := filepath.Join(dir, "out")
	buildTestZipFile(t, zipPath, []struct {
		name string
		mode os.FileMode
		body string
	}{
		{name: "bin/", mode: os.ModeDir | 0755},
		{name: "bin/java", mode: 0755, body: "java-bin"},
		{name: "conf/app.cfg", mode: 0644, body: "cfg"},
	})
	if err := Unzip(zipPath, dest); err != nil {
		t.Fatalf("Unzip failed: %v", err)
	}
	if got, err := os.ReadFile(filepath.Join(dest, "bin", "java")); err != nil || string(got) != "java-bin" {
		t.Fatalf("unexpected unzipped file: %q err=%v", got, err)
	}

	symlinkZip := filepath.Join(dir, "symlink.zip")
	buildTestZipFile(t, symlinkZip, []struct {
		name string
		mode os.FileMode
		body string
	}{
		{name: "link", mode: os.ModeSymlink | 0777, body: "/etc/passwd"},
	})
	if err := Unzip(symlinkZip, filepath.Join(dir, "out-sym")); err == nil || !strings.Contains(err.Error(), "symlink") {
		t.Fatalf("expected symlink error, got %v", err)
	}

	traversalZip := filepath.Join(dir, "traversal.zip")
	buildTestZipFile(t, traversalZip, []struct {
		name string
		mode os.FileMode
		body string
	}{
		{name: "../../escape.txt", mode: 0644, body: "evil"},
	})
	if err := Unzip(traversalZip, filepath.Join(dir, "out-trav")); err == nil || !strings.Contains(err.Error(), "illegal") {
		t.Fatalf("expected traversal error, got %v", err)
	}
}
