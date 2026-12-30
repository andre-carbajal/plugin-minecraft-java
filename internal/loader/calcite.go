package loader

import (
	"archive/tar"
	"archive/zip"
	"bufio"
	"compress/gzip"
	"context"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"path"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
)

const (
	CalciteReleasesAPIURL  = "https://calcitemc.com/api/releases.json"
	CalciteDownloadBaseURL = "https://github.com/ellipog/calcite/releases/download"
)

var (
	calciteReleasesAPIURL  = CalciteReleasesAPIURL
	calciteDownloadBaseURL = CalciteDownloadBaseURL
)

type calciteReleasesResponse struct {
	Lines    []calciteVersionLine `json:"lines"`
	Releases []calciteReleaseInfo `json:"releases"`
}

type calciteVersionLine struct {
	Version string             `json:"version"`
	Tag     string             `json:"tag"`
	Builds  []calciteBuildInfo `json:"builds"`
}

type calciteBuildInfo struct {
	Tag string `json:"tag"`
}

type calciteReleaseInfo struct {
	Tag       string `json:"tag"`
	Minecraft string `json:"minecraft"`
}

type CalciteLoader struct {
	OS       string
	Arch     string
	LegacyV2 *bool
}

func NewCalciteLoader() *CalciteLoader {
	return &CalciteLoader{}
}

func (l *CalciteLoader) targetPlatform() (string, string) {
	goos := l.OS
	if goos == "" {
		goos = runtime.GOOS
	}
	goarch := l.Arch
	if goarch == "" {
		goarch = runtime.GOARCH
	}
	return goos, goarch
}

func (l *CalciteLoader) useLegacyV2(goos, goarch string) bool {
	if l.LegacyV2 != nil {
		return *l.LegacyV2
	}
	if goos == "linux" && goarch == "amd64" {
		return !cpuSupportsX8664V3()
	}
	return false
}

func cpuSupportsX8664V3() bool {
	data, err := os.ReadFile("/proc/cpuinfo")
	if err != nil {
		return true
	}
	return parseProcCPUInfoSupportsV3(string(data))
}

func parseProcCPUInfoSupportsV3(cpuinfo string) bool {
	seenFlags := false
	for line := range strings.SplitSeq(cpuinfo, "\n") {
		key, val, ok := strings.Cut(line, ":")
		if !ok || strings.TrimSpace(key) != "flags" {
			continue
		}
		seenFlags = true
		if !cpuFlagsSupportV3(val) {
			return false
		}
	}
	return seenFlags
}

func cpuFlagsSupportV3(val string) bool {
	flags := make(map[string]struct{})
	for f := range strings.FieldsSeq(val) {
		flags[f] = struct{}{}
	}
	for _, req := range []string{"avx2", "bmi1", "bmi2", "fma", "movbe"} {
		if _, ok := flags[req]; !ok {
			return false
		}
	}
	_, lzcnt := flags["lzcnt"]
	_, abm := flags["abm"]
	return lzcnt || abm
}

func (l *CalciteLoader) GetSupportedVersions(ctx context.Context, options LoaderOptions) ([]string, error) {
	resp, err := l.fetchReleases(ctx)
	if err != nil {
		return nil, err
	}
	return calciteVersionsFromResponse(resp, options.IncludeUnstable), nil
}

func (l *CalciteLoader) GetMetadata(ctx context.Context, options LoaderOptions) (*LoaderMetadata, error) {
	resp, err := l.fetchReleases(ctx)
	if err != nil {
		return nil, err
	}
	versions := calciteVersionsFromResponse(resp, options.IncludeUnstable)
	md := &LoaderMetadata{
		MinecraftVersions: versions,
	}
	if len(versions) > 0 {
		md.LatestVersion = versions[0]
	}

	targetMC := options.MCVersion
	if targetMC == "" && len(versions) > 0 {
		targetMC = versions[0]
	}
	if targetMC != "" {
		md.BuildVersions = calciteBuildsForVersion(resp, targetMC, options.IncludeUnstable)
	}
	return md, nil
}

func (l *CalciteLoader) Load(ctx context.Context, options LoaderOptions, destDir string) (string, error) {
	goos, goarch := l.targetPlatform()
	candidates, err := calciteAssetCandidates(goos, goarch, l.useLegacyV2(goos, goarch))
	if err != nil {
		return "", err
	}

	resp, err := l.fetchReleases(ctx)
	if err != nil {
		return "", fmt.Errorf("error getting Calcite releases: %w", err)
	}

	versionID, selectedTag, err := selectCalciteRelease(resp, options)
	if err != nil {
		return "", err
	}

	checksums, err := l.fetchChecksums(ctx, selectedTag)
	if err != nil {
		return "", fmt.Errorf("error fetching Calcite SHA256SUMS for %s: %w", selectedTag, err)
	}

	assetName, expectedSHA, err := selectCalciteAsset(candidates, checksums)
	if err != nil {
		return "", fmt.Errorf("build %s: %w", selectedTag, err)
	}

	archiveURL := fmt.Sprintf("%s/%s/%s", strings.TrimRight(calciteDownloadBaseURL, "/"), url.PathEscape(selectedTag), url.PathEscape(assetName))
	tmpArchive, err := os.CreateTemp(destDir, ".calcite-archive-*")
	if err != nil {
		return "", err
	}
	tmpPath := tmpArchive.Name()
	_ = tmpArchive.Close()
	defer os.Remove(tmpPath)

	if err := downloadVerifiedLoaderFile(ctx, archiveURL, tmpPath, expectedSHA); err != nil {
		return "", err
	}
	if err := extractCalciteArchive(assetName, tmpPath, destDir); err != nil {
		return "", err
	}
	if err := os.WriteFile(filepath.Join(destDir, ".calcite-build"), []byte(selectedTag+"\n"), 0644); err != nil {
		return "", fmt.Errorf("error recording Calcite build tag: %w", err)
	}
	return versionID, nil
}

func selectCalciteRelease(resp *calciteReleasesResponse, options LoaderOptions) (string, string, error) {
	versions := calciteVersionsFromResponse(resp, options.IncludeUnstable)
	if len(versions) == 0 {
		return "", "", fmt.Errorf("no Calcite versions found")
	}

	versionID := options.MCVersion
	if versionID == "" {
		versionID = versions[0]
	}
	if !slices.Contains(versions, versionID) {
		return "", "", fmt.Errorf("version %s not found in Calcite", versionID)
	}

	builds := calciteBuildsForVersion(resp, versionID, options.IncludeUnstable)
	if len(builds) == 0 {
		return "", "", fmt.Errorf("no compatible Calcite builds found for version %s", versionID)
	}

	selectedTag, ok := resolveCalciteBuildTag(builds, options.BuildVersion)
	if !ok {
		return "", "", fmt.Errorf("invalid Calcite build version: %s", options.BuildVersion)
	}
	return versionID, selectedTag, nil
}

func extractCalciteArchive(assetName, tmpPath, destDir string) error {
	switch {
	case strings.HasSuffix(assetName, ".tar.gz"):
		if err := extractCalciteTarGz(tmpPath, destDir); err != nil {
			return fmt.Errorf("error extracting Calcite archive: %w", err)
		}
		return nil
	case strings.HasSuffix(assetName, ".zip"):
		if err := extractCalciteZip(tmpPath, destDir); err != nil {
			return fmt.Errorf("error extracting Calcite archive: %w", err)
		}
		return nil
	default:
		return fmt.Errorf("unsupported Calcite archive format: %s", assetName)
	}
}

func (l *CalciteLoader) fetchReleases(ctx context.Context) (*calciteReleasesResponse, error) {
	var parsed calciteReleasesResponse
	if err := fetchJSON(ctx, calciteReleasesAPIURL, &parsed); err != nil {
		return nil, err
	}
	return &parsed, nil
}

func (l *CalciteLoader) fetchChecksums(ctx context.Context, tag string) (map[string]string, error) {
	sumsURL := fmt.Sprintf("%s/%s/SHA256SUMS", strings.TrimRight(calciteDownloadBaseURL, "/"), url.PathEscape(tag))
	resp, err := requestGet(ctx, sumsURL)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf(apiStatusErrorFmt, resp.StatusCode)
	}
	body, err := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	if err != nil {
		return nil, err
	}
	return parseSHA256Sums(string(body))
}

func parseSHA256Sums(content string) (map[string]string, error) {
	sums := make(map[string]string)
	scanner := bufio.NewScanner(strings.NewReader(content))
	for scanner.Scan() {
		line := strings.TrimSpace(scanner.Text())
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		fields := strings.Fields(line)
		if len(fields) < 2 {
			continue
		}
		hash := strings.ToLower(strings.TrimSpace(fields[0]))
		name := strings.TrimPrefix(strings.TrimSpace(fields[1]), "*")
		if validSHA256(hash) && name != "" {
			sums[name] = hash
		}
	}
	if err := scanner.Err(); err != nil {
		return nil, err
	}
	if len(sums) == 0 {
		return nil, fmt.Errorf("empty SHA256SUMS response")
	}
	return sums, nil
}

func calciteVersionsFromResponse(resp *calciteReleasesResponse, includeUnstable bool) []string {
	if resp == nil {
		return nil
	}
	seen := make(map[string]bool)
	versions := make([]string, 0)
	addVersion := func(raw string) {
		v := strings.TrimSpace(raw)
		if v == "" || seen[v] {
			return
		}
		seen[v] = true
		versions = append(versions, v)
	}
	for _, rel := range resp.Releases {
		addVersion(rel.Minecraft)
	}
	if includeUnstable {
		for _, line := range resp.Lines {
			if len(line.Builds) == 0 && strings.TrimSpace(line.Tag) == "" {
				continue
			}
			addVersion(line.Version)
		}
	}
	SortVersions(versions)
	return versions
}

func calciteBuildsForVersion(resp *calciteReleasesResponse, mcVersion string, includeUnstable bool) []string {
	if resp == nil || mcVersion == "" {
		return nil
	}
	seen := make(map[string]bool)
	builds := make([]string, 0)
	add := func(tag string) {
		tag = strings.TrimSpace(tag)
		if tag == "" || seen[tag] {
			return
		}
		seen[tag] = true
		builds = append(builds, tag)
	}

	if includeUnstable {
		addUnstableLineBuilds(resp.Lines, mcVersion, add)
	}
	for _, rel := range resp.Releases {
		if strings.TrimSpace(rel.Minecraft) == mcVersion {
			add(rel.Tag)
		}
	}
	return builds
}

func addUnstableLineBuilds(lines []calciteVersionLine, mcVersion string, add func(string)) {
	for _, line := range lines {
		if strings.TrimSpace(line.Version) != mcVersion {
			continue
		}
		for _, b := range line.Builds {
			add(b.Tag)
		}
		if len(line.Builds) == 0 {
			add(line.Tag)
		}
	}
}

func resolveCalciteBuildTag(builds []string, requested string) (string, bool) {
	if len(builds) == 0 {
		return "", false
	}
	requested = strings.TrimSpace(requested)
	if requested == "" {
		return builds[0], true
	}
	for _, b := range builds {
		if b == requested || b == "v"+requested {
			return b, true
		}
	}
	return "", false
}

func calciteAssetCandidates(goos, goarch string, legacyV2 bool) ([]string, error) {
	switch goos + "/" + goarch {
	case "linux/amd64":
		if legacyV2 {
			return []string{"calcite-linux-x64-v2.tar.gz", "calcite-linux-x64.tar.gz"}, nil
		}
		return []string{"calcite-linux-x64.tar.gz", "calcite-linux-x64-v2.tar.gz"}, nil
	case "linux/arm64":
		return []string{"calcite-linux-arm64.tar.gz"}, nil
	case "windows/amd64":
		if legacyV2 {
			return []string{"calcite-windows-x64-v2.zip", "calcite-windows-x64.zip"}, nil
		}
		return []string{"calcite-windows-x64.zip", "calcite-windows-x64-v2.zip"}, nil
	case "windows/arm64":
		return []string{"calcite-windows-arm64.zip"}, nil
	case "darwin/arm64":
		return []string{"calcite-macos-arm64.tar.gz"}, nil
	default:
		return nil, fmt.Errorf("calcite does not provide builds for %s/%s", goos, goarch)
	}
}

func selectCalciteAsset(candidates []string, checksums map[string]string) (string, string, error) {
	for _, candidate := range candidates {
		if sum, ok := checksums[candidate]; ok {
			return candidate, sum, nil
		}
	}
	return "", "", fmt.Errorf("no matching Calcite binary asset found in SHA256SUMS (tried %s)", strings.Join(candidates, ", "))
}

func cleanCalciteArchiveMember(name string, isDir bool) (string, bool) {
	if strings.ContainsRune(name, '\\') {
		return "", false
	}
	trimmed := strings.TrimPrefix(name, "./")
	trimmed = strings.Trim(trimmed, "/")
	if trimmed == "" || trimmed == "." || (isDir && trimmed == "calcite") {
		return "", false
	}
	trimmed = strings.Trim(strings.TrimPrefix(trimmed, "calcite/"), "/")
	if trimmed == "" || trimmed == "." {
		return "", false
	}
	cleaned := path.Clean(trimmed)
	if cleaned == "." || cleaned == ".." || strings.HasPrefix(cleaned, "../") || strings.HasPrefix(cleaned, "/") {
		return "", false
	}
	switch cleaned {
	case "calcite.pdb", "setup.ps1", "start.cmd", "uninstall.cmd":
		return "", false
	}
	if cleaned == "calcite.dSYM" || strings.HasPrefix(cleaned, "calcite.dSYM/") {
		return "", false
	}
	return cleaned, true
}

func safeDestPath(destDir, relPath string) (string, error) {
	cleanDest := filepath.Clean(destDir)
	target := filepath.Join(cleanDest, filepath.FromSlash(relPath))
	if !strings.HasPrefix(target, cleanDest+string(os.PathSeparator)) {
		return "", fmt.Errorf("illegal archive path: %s", relPath)
	}
	return target, nil
}

func writeCalciteMemberFile(target, rel string, mode os.FileMode, r io.Reader) error {
	if err := os.MkdirAll(filepath.Dir(target), 0755); err != nil {
		return err
	}
	mode &= 0777
	if mode == 0 {
		mode = 0644
	}
	if rel == "calcite" {
		mode |= 0111
	}
	out, err := os.OpenFile(target, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, mode)
	if err != nil {
		return err
	}
	if _, err := io.Copy(out, r); err != nil {
		_ = out.Close()
		return err
	}
	return out.Close()
}

func extractCalciteTarGz(src, destDir string) error {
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
		if err := extractCalciteTarEntry(tr, header, destDir); err != nil {
			return err
		}
	}
}

func extractCalciteTarEntry(tr *tar.Reader, header *tar.Header, destDir string) error {
	if header.Typeflag == tar.TypeSymlink || header.Typeflag == tar.TypeLink {
		return fmt.Errorf("symlink entries are not allowed in Calcite archive: %s", header.Name)
	}
	rel, ok := cleanCalciteArchiveMember(header.Name, header.Typeflag == tar.TypeDir)
	if !ok {
		if strings.Contains(header.Name, "..") {
			return fmt.Errorf("illegal archive entry: %s", header.Name)
		}
		return nil
	}
	target, err := safeDestPath(destDir, rel)
	if err != nil {
		return err
	}
	switch header.Typeflag {
	case tar.TypeDir:
		return os.MkdirAll(target, 0755)
	case tar.TypeReg:
		return writeCalciteMemberFile(target, rel, os.FileMode(header.Mode), tr)
	default:
		return nil
	}
}

func extractCalciteZip(src, destDir string) error {
	r, err := zip.OpenReader(src)
	if err != nil {
		return err
	}
	defer r.Close()

	for _, f := range r.File {
		if err := extractCalciteZipEntry(f, destDir); err != nil {
			return err
		}
	}
	return nil
}

func extractCalciteZipEntry(f *zip.File, destDir string) error {
	if f.Mode()&os.ModeSymlink != 0 {
		return fmt.Errorf("symlink entries are not allowed in Calcite archive: %s", f.Name)
	}
	rel, ok := cleanCalciteArchiveMember(f.Name, f.FileInfo().IsDir())
	if !ok {
		if strings.Contains(f.Name, "..") {
			return fmt.Errorf("illegal archive entry: %s", f.Name)
		}
		return nil
	}
	target, err := safeDestPath(destDir, rel)
	if err != nil {
		return err
	}
	if f.FileInfo().IsDir() {
		return os.MkdirAll(target, 0755)
	}
	rc, err := f.Open()
	if err != nil {
		return err
	}
	err = writeCalciteMemberFile(target, rel, f.Mode(), rc)
	closeErr := rc.Close()
	if err != nil {
		return err
	}
	return closeErr
}
