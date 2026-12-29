package loader

import (
	"archive/tar"
	"archive/zip"
	"bytes"
	"compress/gzip"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

const calciteReleasesFixture = `{
  "latest_version": "26.4.1",
  "lines": [
    {
      "version": "26.4.1",
      "kind": "nightly",
      "tag": "nightly-2026-12-29",
      "builds": [
        {"tag": "nightly-2026-12-29"},
        {"tag": "nightly-2026-12-28"}
      ]
    },
    {
      "version": "26.4",
      "kind": "nightly",
      "tag": "26.4-2026-12-17",
      "builds": [
        {"tag": "26.4-2026-12-17"}
      ]
    }
  ],
  "releases": [
    {"version": "1.0.2", "tag": "v1.0.2", "minecraft": "26.4.1"},
    {"version": "1.0.1", "tag": "v1.0.1", "minecraft": "26.4.1"}
  ]
}`

func buildTestTarGz(t *testing.T, entries map[string]struct {
	body string
	mode int64
}) []byte {
	t.Helper()
	var buf bytes.Buffer
	gzw := gzip.NewWriter(&buf)
	tw := tar.NewWriter(gzw)
	for name, entry := range entries {
		hdr := &tar.Header{
			Name:     name,
			Mode:     entry.mode,
			Size:     int64(len(entry.body)),
			Typeflag: tar.TypeReg,
		}
		if err := tw.WriteHeader(hdr); err != nil {
			t.Fatal(err)
		}
		if _, err := tw.Write([]byte(entry.body)); err != nil {
			t.Fatal(err)
		}
	}
	if err := tw.Close(); err != nil {
		t.Fatal(err)
	}
	if err := gzw.Close(); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

func buildTestZip(t *testing.T, entries map[string]string) []byte {
	t.Helper()
	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)
	for name, body := range entries {
		w, err := zw.Create(name)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := io.WriteString(w, body); err != nil {
			t.Fatal(err)
		}
	}
	if err := zw.Close(); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

func TestCalciteMetadataStableVsUnstable(t *testing.T) {
	useLoaderHTTPFixture(t, func(r *http.Request) (*http.Response, error) {
		if r.URL.String() != calciteReleasesAPIURL {
			return nil, fmt.Errorf("unexpected request: %s", r.URL)
		}
		return loaderJSONResponse(r, calciteReleasesFixture), nil
	})

	l := &CalciteLoader{Context: context.Background()}

	stable, err := l.GetMetadata(LoaderOptions{})
	if err != nil {
		t.Fatal(err)
	}
	if stable.LatestVersion != "26.4.1" || strings.Join(stable.MinecraftVersions, ",") != "26.4.1" {
		t.Fatalf("stable versions mismatch: %+v", stable)
	}
	if strings.Join(stable.BuildVersions, ",") != "v1.0.2,v1.0.1" {
		t.Fatalf("stable builds mismatch: %+v", stable.BuildVersions)
	}

	unstable, err := l.GetMetadata(LoaderOptions{IncludeUnstable: true, MCVersion: "26.4.1"})
	if err != nil {
		t.Fatal(err)
	}
	if strings.Join(unstable.MinecraftVersions, ",") != "26.4.1,26.4" {
		t.Fatalf("unstable versions mismatch: %+v", unstable.MinecraftVersions)
	}
	if strings.Join(unstable.BuildVersions, ",") != "nightly-2026-12-29,nightly-2026-12-28,v1.0.2,v1.0.1" {
		t.Fatalf("unstable builds mismatch: %+v", unstable.BuildVersions)
	}
}

func TestCalciteLoadVerifiesChecksumAndExtractsTarGzAndZip(t *testing.T) {
	tarBytes := buildTestTarGz(t, map[string]struct {
		body string
		mode int64
	}{
		"calcite/calcite":         {body: "elf-binary", mode: 0755},
		"calcite/libwasmtime.so":  {body: "wasmtime-so", mode: 0644},
		"calcite/LICENSE":         {body: "MIT", mode: 0644},
		"calcite/calcite.dSYM/x":  {body: "debug", mode: 0644},
	})
	tarSum := sha256.Sum256(tarBytes)

	zipBytes := buildTestZip(t, map[string]string{
		"calcite/calcite.exe": "pe-binary",
		"calcite/wasmtime.dll": "wasmtime-dll",
		"calcite/calcite.pdb":  "debug-pdb",
		"calcite/start.cmd":    "wrapper",
		"calcite/NOTICE":       "notice",
	})
	zipSum := sha256.Sum256(zipBytes)

	sumsBody := fmt.Sprintf("%s  calcite-linux-x64.tar.gz\n%s  calcite-windows-x64.zip\n",
		hex.EncodeToString(tarSum[:]),
		hex.EncodeToString(zipSum[:]),
	)

	useLoaderHTTPFixture(t, func(r *http.Request) (*http.Response, error) {
		switch r.URL.String() {
		case calciteReleasesAPIURL:
			return loaderJSONResponse(r, calciteReleasesFixture), nil
		case calciteDownloadBaseURL + "/v1.0.2/SHA256SUMS":
			return loaderJSONResponse(r, sumsBody), nil
		case calciteDownloadBaseURL + "/v1.0.2/calcite-linux-x64.tar.gz":
			return &http.Response{StatusCode: http.StatusOK, Header: make(http.Header), Body: io.NopCloser(bytes.NewReader(tarBytes)), ContentLength: int64(len(tarBytes)), Request: r}, nil
		case calciteDownloadBaseURL + "/v1.0.2/calcite-windows-x64.zip":
			return &http.Response{StatusCode: http.StatusOK, Header: make(http.Header), Body: io.NopCloser(bytes.NewReader(zipBytes)), ContentLength: int64(len(zipBytes)), Request: r}, nil
		default:
			return nil, fmt.Errorf("unexpected request: %s", r.URL)
		}
	})

	legacyFalse := false
	linuxDir := t.TempDir()
	linuxLoader := &CalciteLoader{Context: context.Background(), OS: "linux", Arch: "amd64", LegacyV2: &legacyFalse}
	if _, err := linuxLoader.Load(LoaderOptions{MCVersion: "26.4.1", BuildVersion: "1.0.2"}, linuxDir, nil); err != nil {
		t.Fatal(err)
	}
	if b, err := os.ReadFile(filepath.Join(linuxDir, "calcite")); err != nil || string(b) != "elf-binary" {
		t.Fatalf("missing extracted calcite binary: %q err=%v", b, err)
	}
	if _, err := os.Stat(filepath.Join(linuxDir, "libwasmtime.so")); err != nil {
		t.Fatalf("missing libwasmtime.so: %v", err)
	}
	if _, err := os.Stat(filepath.Join(linuxDir, "calcite.dSYM")); !os.IsNotExist(err) {
		t.Fatalf("debug symbols should be skipped, stat err=%v", err)
	}
	if tag, err := os.ReadFile(filepath.Join(linuxDir, ".calcite-build")); err != nil || strings.TrimSpace(string(tag)) != "v1.0.2" {
		t.Fatalf("unexpected .calcite-build: %q err=%v", tag, err)
	}

	winDir := t.TempDir()
	winLoader := &CalciteLoader{Context: context.Background(), OS: "windows", Arch: "amd64", LegacyV2: &legacyFalse}
	if _, err := winLoader.Load(LoaderOptions{MCVersion: "26.4.1"}, winDir, nil); err != nil {
		t.Fatal(err)
	}
	if b, err := os.ReadFile(filepath.Join(winDir, "calcite.exe")); err != nil || string(b) != "pe-binary" {
		t.Fatalf("missing extracted calcite.exe: %q err=%v", b, err)
	}
	if _, err := os.Stat(filepath.Join(winDir, "wasmtime.dll")); err != nil {
		t.Fatalf("missing wasmtime.dll: %v", err)
	}
	if _, err := os.Stat(filepath.Join(winDir, "calcite.pdb")); !os.IsNotExist(err) {
		t.Fatalf("calcite.pdb should be skipped, stat err=%v", err)
	}
	if _, err := os.Stat(filepath.Join(winDir, "start.cmd")); !os.IsNotExist(err) {
		t.Fatalf("start.cmd should be skipped, stat err=%v", err)
	}
}

func TestCalciteLoadRejectsChecksumMismatchAndUnsupportedPlatform(t *testing.T) {
	useLoaderHTTPFixture(t, func(r *http.Request) (*http.Response, error) {
		switch r.URL.String() {
		case calciteReleasesAPIURL:
			return loaderJSONResponse(r, calciteReleasesFixture), nil
		case calciteDownloadBaseURL + "/v1.0.2/SHA256SUMS":
			return loaderJSONResponse(r, strings.Repeat("a", 64)+"  calcite-linux-x64.tar.gz\n"), nil
		case calciteDownloadBaseURL + "/v1.0.2/calcite-linux-x64.tar.gz":
			return loaderJSONResponse(r, "corrupted"), nil
		default:
			return nil, fmt.Errorf("unexpected request: %s", r.URL)
		}
	})

	legacyFalse := false
	l := &CalciteLoader{Context: context.Background(), OS: "linux", Arch: "amd64", LegacyV2: &legacyFalse}
	if _, err := l.Load(LoaderOptions{MCVersion: "26.4.1"}, t.TempDir(), nil); err == nil || !strings.Contains(err.Error(), "SHA-256 mismatch") {
		t.Fatalf("expected SHA-256 mismatch error, got %v", err)
	}

	macX64 := &CalciteLoader{Context: context.Background(), OS: "darwin", Arch: "amd64"}
	if _, err := macX64.Load(LoaderOptions{MCVersion: "26.4.1"}, t.TempDir(), nil); err == nil || !strings.Contains(err.Error(), "darwin/amd64") {
		t.Fatalf("expected unsupported darwin/amd64 error, got %v", err)
	}
}

func TestParseProcCPUInfoSupportsV3(t *testing.T) {
	v3 := "processor\t: 0\nflags\t\t: fpu vme avx2 bmi1 bmi2 fma movbe lzcnt\n"
	if !parseProcCPUInfoSupportsV3(v3) {
		t.Fatal("expected v3 CPU to be detected")
	}
	v2 := "processor\t: 0\nflags\t\t: fpu vme sse4_2 popcnt\n"
	if parseProcCPUInfoSupportsV3(v2) {
		t.Fatal("expected v2 CPU not to report v3 support")
	}
}
