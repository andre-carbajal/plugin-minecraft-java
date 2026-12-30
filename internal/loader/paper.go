package loader

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"path/filepath"
	"slices"
	"strings"
)

const PaperAPIURL = "https://fill.papermc.io/v3/projects/paper"

var paperAPIURL = PaperAPIURL

type PaperVersionsResponse struct {
	Versions map[string][]string `json:"versions"`
}

type paperBuildDownload struct {
	Name      string `json:"name"`
	URL       string `json:"url"`
	Checksums struct {
		SHA256 string `json:"sha256"`
	} `json:"checksums"`
}

type paperBuild struct {
	ID        int                           `json:"id"`
	Channel   string                        `json:"channel"`
	Downloads map[string]paperBuildDownload `json:"downloads"`
}

type PaperLoader struct{}

func NewPaperLoader() *PaperLoader {
	return &PaperLoader{}
}

func (l *PaperLoader) GetSupportedVersions(ctx context.Context, _ LoaderOptions) ([]string, error) {
	return l.getVersions(ctx)
}

func (l *PaperLoader) GetMetadata(ctx context.Context, options LoaderOptions) (*LoaderMetadata, error) {
	versions, err := l.getVersions(ctx)
	if err != nil {
		return nil, err
	}
	latest := ""
	if len(versions) > 0 {
		latest = versions[0]
	}
	md := &LoaderMetadata{
		LatestVersion:     latest,
		MinecraftVersions: versions,
	}
	if options.MCVersion != "" {
		builds, err := l.getBuilds(ctx, options.MCVersion, options.IncludeUnstable)
		if err == nil {
			md.BuildVersions = builds
		}
		return md, nil
	}
	for i := range min(len(versions), 10) {
		builds, err := l.getBuilds(ctx, versions[i], options.IncludeUnstable)
		if err == nil && len(builds) > 0 {
			md.LatestVersion = versions[i]
			md.BuildVersions = builds
			if !options.IncludeUnstable {
				md.MinecraftVersions = versions[i:]
			}
			return md, nil
		}
	}
	return md, nil
}

func (l *PaperLoader) Load(ctx context.Context, options LoaderOptions, destDir string) (string, error) {
	versions, err := l.getVersions(ctx)
	if err != nil {
		return "", fmt.Errorf("error getting Paper versions: %w", err)
	}
	if len(versions) == 0 {
		return "", fmt.Errorf("no Paper versions found")
	}

	versionID := l.resolveVersionID(ctx, versions, options)
	if !slices.Contains(versions, versionID) {
		return "", fmt.Errorf("version %s not found in Paper", versionID)
	}

	builds, err := l.getBuildDetails(ctx, versionID)
	if err != nil {
		return "", fmt.Errorf("error getting Paper builds: %w", err)
	}
	builds = paperBuildsForOptions(builds, options.IncludeUnstable)
	if len(builds) == 0 {
		return "", fmt.Errorf("no compatible builds found for version %s", versionID)
	}

	build, selectedBuild, err := selectPaperBuild(builds, options.BuildVersion)
	if err != nil {
		return "", err
	}

	download, ok := build.Downloads["server:default"]
	if !ok || strings.TrimSpace(download.URL) == "" {
		return "", fmt.Errorf("paper build %s does not provide a server download", selectedBuild)
	}
	if !validSHA256(download.Checksums.SHA256) {
		return "", fmt.Errorf("paper build %s does not provide a valid SHA-256 checksum", selectedBuild)
	}

	finalPath := filepath.Join(destDir, serverJarFilename)
	if err := l.downloadFile(ctx, download.URL, finalPath, download.Checksums.SHA256); err != nil {
		return "", err
	}
	return versionID, nil
}

func (l *PaperLoader) resolveVersionID(ctx context.Context, versions []string, options LoaderOptions) string {
	if options.MCVersion != "" {
		return options.MCVersion
	}
	for i := range min(len(versions), 10) {
		builds, err := l.getBuildDetails(ctx, versions[i])
		if err == nil && len(paperBuildsForOptions(builds, options.IncludeUnstable)) > 0 {
			return versions[i]
		}
	}
	return versions[0]
}

func selectPaperBuild(builds []paperBuild, requested string) (*paperBuild, string, error) {
	selectedBuild := requested
	if selectedBuild == "" {
		selectedBuild = fmt.Sprintf("%d", builds[0].ID)
	}
	for i := range builds {
		if fmt.Sprintf("%d", builds[i].ID) == selectedBuild {
			return &builds[i], selectedBuild, nil
		}
	}
	return nil, "", fmt.Errorf("invalid Paper build version: %s", selectedBuild)
}

func (l *PaperLoader) getVersions(ctx context.Context) ([]string, error) {
	var response PaperVersionsResponse
	if err := fetchJSON(ctx, paperAPIURL, &response); err != nil {
		return nil, err
	}
	return stablePaperVersions(response.Versions), nil
}

func stablePaperVersions(groups map[string][]string) []string {
	seen := make(map[string]bool)
	versions := make([]string, 0)
	for _, groupedVersions := range groups {
		for _, version := range groupedVersions {
			if strings.Contains(version, "-") || seen[version] {
				continue
			}
			versions = append(versions, version)
			seen[version] = true
		}
	}
	SortVersions(versions)
	return versions
}

func (l *PaperLoader) getBuilds(ctx context.Context, version string, includeUnstable bool) ([]string, error) {
	builds, err := l.getBuildDetails(ctx, version)
	if err != nil {
		return nil, err
	}
	builds = paperBuildsForOptions(builds, includeUnstable)
	if len(builds) == 0 {
		return nil, fmt.Errorf("no compatible builds found for version %s", version)
	}
	buildVersions := make([]string, 0, len(builds))
	for _, build := range builds {
		buildVersions = append(buildVersions, fmt.Sprintf("%d", build.ID))
	}
	return buildVersions, nil
}

func paperBuildsForOptions(builds []paperBuild, includeUnstable bool) []paperBuild {
	if includeUnstable {
		return builds
	}
	return stablePaperBuilds(builds)
}

func stablePaperBuilds(builds []paperBuild) []paperBuild {
	stable := make([]paperBuild, 0, len(builds))
	for _, build := range builds {
		if build.Channel == "STABLE" {
			stable = append(stable, build)
		}
	}
	return stable
}

func validSHA256(value string) bool {
	if len(value) != sha256.Size*2 {
		return false
	}
	_, err := hex.DecodeString(value)
	return err == nil
}

func (l *PaperLoader) getBuildDetails(ctx context.Context, version string) ([]paperBuild, error) {
	url := fmt.Sprintf("%s/versions/%s/builds", paperAPIURL, version)
	builds := make([]paperBuild, 0)
	if err := fetchJSON(ctx, url, &builds); err != nil {
		return nil, err
	}
	return builds, nil
}

func (l *PaperLoader) downloadFile(ctx context.Context, url, dest, checksum string) error {
	return downloadVerifiedLoaderFile(ctx, url, dest, checksum)
}
