package jvm

import (
	"archive/tar"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"runtime"
	"testing"
)

func TestResolveTemurinGitHubAssetURL(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/repos/adoptium/temurin21-binaries/releases/latest" {
			http.NotFound(w, r)
			return
		}
		_ = json.NewEncoder(w).Encode(map[string]any{
			"assets": []map[string]string{
				{
					"name":                 "OpenJDK21U-jdk_aarch64_mac_hotspot_21.0.13_2.tar.gz",
					"browser_download_url": "https://example.test/jdk.tar.gz",
				},
				{
					"name":                 "OpenJDK21U-jre_aarch64_mac_hotspot_21.0.13_2.tar.gz",
					"browser_download_url": "https://example.test/jre.tar.gz",
				},
			},
		})
	}))
	defer srv.Close()

	mgr := NewManager(t.TempDir())
	mgr.GitHubAPIBaseURL = srv.URL
	mgr.HTTPClient = srv.Client()

	got, err := mgr.resolveTemurinGitHubAssetURL(context.Background(), srv.Client(), 21, "mac", "aarch64", ".tar.gz")
	if err != nil {
		t.Fatalf("resolveTemurinGitHubAssetURL failed: %v", err)
	}
	if got != "https://example.test/jre.tar.gz" {
		t.Fatalf("expected JRE download URL, got %q", got)
	}
}

func TestRestrictJavaBinaryUsesOwnerOnlyPermissions(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("Unix file modes are not available on Windows")
	}

	path := t.TempDir() + string(os.PathSeparator) + "java"
	if err := os.WriteFile(path, []byte("java"), 0755); err != nil {
		t.Fatalf("failed to create test binary: %v", err)
	}

	if err := restrictJavaBinary(path); err != nil {
		t.Fatalf("restrictJavaBinary failed: %v", err)
	}

	info, err := os.Stat(path)
	if err != nil {
		t.Fatalf("failed to stat test binary: %v", err)
	}
	if got := info.Mode().Perm(); got != 0700 {
		t.Fatalf("expected permissions 0700, got %04o", got)
	}
}

func TestParseJavaMajorVersionAndValidateJavaVersion(t *testing.T) {
	cases := []struct {
		output string
		major  int
		ok     bool
	}{
		{`openjdk version "1.8.0_412"`, 8, true},
		{`openjdk version "17.0.10"`, 17, true},
		{`openjdk version "21.0.3" 2024-04-16`, 21, true},
		{`java version "25"`, 25, true},
		{`no version here`, 0, false},
	}
	for _, tc := range cases {
		major, ok := parseJavaMajorVersion(tc.output)
		if ok != tc.ok || major != tc.major {
			t.Fatalf("parseJavaMajorVersion(%q) = (%d, %v), want (%d, %v)", tc.output, major, ok, tc.major, tc.ok)
		}
	}

	if runtime.GOOS == "windows" {
		return
	}
	dir := t.TempDir()
	javaBin := filepath.Join(dir, "java")
	if err := os.WriteFile(javaBin, []byte("#!/bin/sh\nprintf 'openjdk version \"21.0.3\"\\n' >&2\n"), 0700); err != nil {
		t.Fatal(err)
	}
	if ok, _ := validateJavaVersion(context.Background(), javaBin, 21); !ok {
		t.Fatal("expected java 21 to validate >= 21")
	}
	if ok, _ := validateJavaVersion(context.Background(), javaBin, 25); ok {
		t.Fatal("expected java 21 to fail requirement 25")
	}
	cancelled, cancel := context.WithCancel(context.Background())
	cancel()
	if ok, _ := validateJavaVersion(cancelled, javaBin, 21); ok {
		t.Fatal("expected cancelled context to fail validation")
	}
}

func TestEnsureJavaUsesExistingOrDownloadsFromAdoptium(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("uses shell script fake java binary")
	}
	runtimes := t.TempDir()
	tarPath := filepath.Join(t.TempDir(), "jre.tar.gz")
	buildTestTarGzFile(t, tarPath, []struct {
		hdr  tar.Header
		body string
	}{
		{hdr: tar.Header{Name: "jre/bin", Typeflag: tar.TypeDir, Mode: 0755}},
		{hdr: tar.Header{Name: "jre/bin/java", Typeflag: tar.TypeReg, Mode: 0755}, body: "#!/bin/sh\nprintf 'openjdk version \"21.0.5\"\\n' >&2\n"},
	})
	archiveBytes, err := os.ReadFile(tarPath)
	if err != nil {
		t.Fatal(err)
	}

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write(archiveBytes)
	}))
	defer srv.Close()

	mgr := NewManager(runtimes)
	mgr.AdoptiumBaseURL = srv.URL
	mgr.HTTPClient = srv.Client()

	got, err := mgr.EnsureJava(context.Background(), 21)
	if err != nil {
		t.Fatalf("EnsureJava failed: %v", err)
	}
	if _, err := os.Stat(got); err != nil {
		t.Fatalf("expected installed java binary at %q: %v", got, err)
	}
	// Second call reuses existing runtime without hitting Adoptium again.
	srv.Close()
	got2, err := mgr.EnsureJava(context.Background(), 21)
	if err != nil || got2 != got {
		t.Fatalf("expected cached java reuse %q, got %q err=%v", got, got2, err)
	}
}
