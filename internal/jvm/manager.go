package jvm

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"strconv"
	"strings"
	"time"
)

const (
	defaultAdoptiumBaseURL  = "https://api.adoptium.net"
	defaultGitHubAPIBaseURL = "https://api.github.com"
	jvmUserAgent            = "NaviServer/3.0"
)

var (
	javaVersionLineRegex = regexp.MustCompile(`version\s+"([^"]+)"`)
	javaDigitsRegex      = regexp.MustCompile(`\d+`)
)

type Manager struct {
	RuntimesPath     string
	HTTPClient       *http.Client
	AdoptiumBaseURL  string
	GitHubAPIBaseURL string
}

func NewManager(runtimesPath string) *Manager {
	return &Manager{RuntimesPath: runtimesPath}
}

func (m *Manager) EnsureJava(ctx context.Context, version int) (string, error) {
	if ctx == nil {
		ctx = context.Background()
	}
	installDir := filepath.Join(m.RuntimesPath, fmt.Sprintf("java-%d", version))
	javaBinName := "java"
	if runtime.GOOS == "windows" {
		javaBinName = "java.exe"
	}

	if abs, ok := findValidExistingJava(ctx, installDir, javaBinName, version); ok {
		if err := restrictJavaBinary(abs); err != nil {
			return "", fmt.Errorf("could not restrict Java binary permissions: %w", err)
		}
		return abs, nil
	}

	slog.Default().With("component", "jvm").Info("Java runtime not found; starting automatic installation", "version", version, "os", runtime.GOOS, "arch", runtime.GOARCH)

	if err := m.downloadAndInstall(ctx, version, installDir); err != nil {
		_ = os.RemoveAll(installDir)
		return "", err
	}

	finalBin, err := findJavaBin(installDir, javaBinName)
	if err != nil {
		return "", err
	}

	absPath, err := filepath.Abs(finalBin)
	if err != nil {
		return "", fmt.Errorf("could not get absolute path: %w", err)
	}

	if err := restrictJavaBinary(absPath); err != nil {
		return "", fmt.Errorf("could not restrict Java binary permissions: %w", err)
	}
	return absPath, nil
}

func findValidExistingJava(ctx context.Context, installDir, javaBinName string, version int) (string, bool) {
	fi, err := os.Stat(installDir)
	if err != nil || !fi.IsDir() {
		return "", false
	}
	found, err := findJavaBin(installDir, javaBinName)
	if err != nil {
		return "", false
	}
	ok, _ := validateJavaVersion(ctx, found, version)
	if !ok {
		return "", false
	}
	abs, err := filepath.Abs(found)
	if err != nil {
		return "", false
	}
	return abs, true
}

func restrictJavaBinary(path string) error {
	if runtime.GOOS == "windows" {
		return nil
	}
	return os.Chmod(path, 0700)
}

func resolveJVMPlatform() (apiOS, arch, ext string, err error) {
	switch runtime.GOOS {
	case "windows":
		apiOS, ext = "windows", ".zip"
	case "darwin":
		apiOS, ext = "mac", ".tar.gz"
	case "linux":
		apiOS, ext = "linux", ".tar.gz"
	default:
		return "", "", "", fmt.Errorf("unsupported operating system: %s", runtime.GOOS)
	}

	switch runtime.GOARCH {
	case "amd64":
		arch = "x64"
	case "arm64":
		arch = "aarch64"
	default:
		return "", "", "", fmt.Errorf("unsupported architecture: %s", runtime.GOARCH)
	}
	return apiOS, arch, ext, nil
}

func (m *Manager) downloadAndInstall(ctx context.Context, version int, destDir string) error {
	apiOS, arch, ext, err := resolveJVMPlatform()
	if err != nil {
		return err
	}

	adoptiumBase := strings.TrimRight(strings.TrimSpace(m.AdoptiumBaseURL), "/")
	if adoptiumBase == "" {
		adoptiumBase = defaultAdoptiumBaseURL
	}
	url := fmt.Sprintf(
		"%s/v3/binary/latest/%d/ga/%s/%s/jre/hotspot/normal/eclipse",
		adoptiumBase, version, apiOS, arch,
	)

	slog.Default().With("component", "jvm").Info("downloading JRE", "version", version, "url", url)

	tmpFile, err := os.CreateTemp("", "jdk-*"+ext)
	if err != nil {
		return err
	}
	tmpPath := tmpFile.Name()
	defer func(p string) { _ = os.Remove(p) }(tmpPath)

	client := m.HTTPClient
	if client == nil {
		client = &http.Client{Timeout: 5 * time.Minute}
	}

	resp, err := m.fetchArchiveWithFallback(ctx, client, url, version, apiOS, arch, ext)
	if err != nil {
		_ = tmpFile.Close()
		return err
	}
	defer func() { _ = resp.Body.Close() }()

	if err := writeTempArchive(tmpFile, resp.Body); err != nil {
		return err
	}
	if err := os.MkdirAll(destDir, 0755); err != nil {
		return err
	}

	slog.Default().With("component", "jvm").Info("unpacking JRE archive", "version", version, "format", ext)
	return unpackArchive(tmpPath, destDir, ext)
}

func (m *Manager) fetchArchiveWithFallback(ctx context.Context, client *http.Client, url string, version int, apiOS, arch, ext string) (*http.Response, error) {
	resp, err := m.fetchArchive(ctx, client, url)
	if err == nil {
		return resp, nil
	}
	fallbackURL, fbErr := m.resolveTemurinGitHubAssetURL(ctx, client, version, apiOS, arch, ext)
	if fbErr != nil {
		return nil, fmt.Errorf("%w (GitHub fallback failed: %v)", err, fbErr)
	}
	slog.Default().With("component", "jvm").Warn("Adoptium API unavailable; falling back to GitHub Releases", "version", version, "url", fallbackURL, "error", err)
	resp, err = m.fetchArchive(ctx, client, fallbackURL)
	if err != nil {
		return nil, fmt.Errorf("Temurin GitHub download failed: %w", err)
	}
	return resp, nil
}

func writeTempArchive(tmpFile *os.File, body io.Reader) error {
	if _, err := io.Copy(tmpFile, body); err != nil {
		_ = tmpFile.Close()
		return err
	}
	if err := tmpFile.Close(); err != nil {
		return fmt.Errorf("error closing temp file: %w", err)
	}
	return nil
}

func unpackArchive(tmpPath, destDir, ext string) error {
	if ext == ".zip" {
		if err := Unzip(tmpPath, destDir); err != nil {
			return fmt.Errorf("unzip error: %w", err)
		}
		return nil
	}
	if err := Untar(tmpPath, destDir); err != nil {
		return fmt.Errorf("untar error: %w", err)
	}
	return nil
}

func findJavaBin(root, binName string) (string, error) {
	var foundPath string
	walkErr := filepath.Walk(root, func(path string, info os.FileInfo, err error) error {
		if err != nil {
			return err
		}
		if info.Name() == binName && (info.Mode()&0111 != 0 || runtime.GOOS == "windows") {
			foundPath = path
			return io.EOF
		}
		return nil
	})

	if walkErr != nil && walkErr != io.EOF {
		return "", fmt.Errorf("error walking %s: %w", root, walkErr)
	}
	if foundPath != "" {
		return foundPath, nil
	}
	return "", fmt.Errorf("binary %s not found after installation", binName)
}

func validateJavaVersion(ctx context.Context, javaPath string, required int) (bool, error) {
	if ctx == nil {
		ctx = context.Background()
	}
	cmd := exec.CommandContext(ctx, javaPath, "-version")
	out, err := cmd.CombinedOutput()
	if err != nil {
		return false, nil
	}
	major, ok := parseJavaMajorVersion(string(out))
	if !ok {
		return false, nil
	}
	return major >= required, nil
}

func parseJavaMajorVersion(output string) (int, bool) {
	m := javaVersionLineRegex.FindStringSubmatch(output)
	if len(m) < 2 {
		return 0, false
	}
	parts := strings.Split(m[1], ".")
	if len(parts) == 0 {
		return 0, false
	}
	segment := parts[0]
	if parts[0] == "1" && len(parts) > 1 {
		segment = parts[1]
	}
	num := javaDigitsRegex.FindString(segment)
	if num == "" {
		return 0, false
	}
	major, err := strconv.Atoi(num)
	if err != nil {
		return 0, false
	}
	return major, true
}

func (m *Manager) fetchArchive(ctx context.Context, client *http.Client, url string) (*http.Response, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("User-Agent", jvmUserAgent)
	resp, err := client.Do(req)
	if err != nil {
		return nil, fmt.Errorf("network error: %w", err)
	}
	if resp.StatusCode != http.StatusOK {
		_ = resp.Body.Close()
		return nil, fmt.Errorf("Adoptium API error: %d", resp.StatusCode)
	}
	return resp, nil
}

func (m *Manager) resolveTemurinGitHubAssetURL(ctx context.Context, client *http.Client, version int, apiOS, arch, ext string) (string, error) {
	ghBase := strings.TrimRight(strings.TrimSpace(m.GitHubAPIBaseURL), "/")
	if ghBase == "" {
		ghBase = defaultGitHubAPIBaseURL
	}
	releaseURL := fmt.Sprintf("%s/repos/adoptium/temurin%d-binaries/releases/latest", ghBase, version)
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, releaseURL, nil)
	if err != nil {
		return "", err
	}
	req.Header.Set("Accept", "application/vnd.github+json")
	req.Header.Set("User-Agent", jvmUserAgent)

	resp, err := client.Do(req)
	if err != nil {
		return "", err
	}
	defer func() { _ = resp.Body.Close() }()

	if resp.StatusCode != http.StatusOK {
		return "", fmt.Errorf("GitHub API error: %d", resp.StatusCode)
	}

	var release struct {
		Assets []struct {
			Name               string `json:"name"`
			BrowserDownloadURL string `json:"browser_download_url"`
		} `json:"assets"`
	}
	if err := json.NewDecoder(io.LimitReader(resp.Body, 4<<20)).Decode(&release); err != nil {
		return "", err
	}

	jreNeedle := fmt.Sprintf("jre_%s_%s_hotspot_", arch, apiOS)
	jdkNeedle := fmt.Sprintf("jdk_%s_%s_hotspot_", arch, apiOS)
	var jdkFallback string
	for _, asset := range release.Assets {
		if !strings.HasSuffix(asset.Name, ext) || strings.TrimSpace(asset.BrowserDownloadURL) == "" {
			continue
		}
		if strings.Contains(asset.Name, jreNeedle) {
			return asset.BrowserDownloadURL, nil
		}
		if jdkFallback == "" && strings.Contains(asset.Name, jdkNeedle) {
			jdkFallback = asset.BrowserDownloadURL
		}
	}
	if jdkFallback != "" {
		return jdkFallback, nil
	}
	return "", fmt.Errorf("no Temurin Java %d asset found for %s/%s (%s)", version, apiOS, arch, ext)
}
