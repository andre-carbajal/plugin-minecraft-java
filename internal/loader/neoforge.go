package loader

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
)

const NeoForgeAPIURL = "https://maven.neoforged.net/api/maven/versions/releases/net%2Fneoforged%2Fneoforge"

type NeoForgeLoader struct {
	APIURL string
}

func (l *NeoForgeLoader) apiURL() string {
	if l.APIURL != "" {
		return l.APIURL
	}
	return NeoForgeAPIURL
}

func neoForgeUnstable(version string) bool {
	version = strings.ToLower(version)
	return strings.HasPrefix(version, "0.") ||
		strings.Contains(version, "snapshot") ||
		strings.Contains(version, "alpha") ||
		strings.Contains(version, "beta") ||
		strings.Contains(version, "-rc")
}

func NewNeoForgeLoader() *NeoForgeLoader {
	return &NeoForgeLoader{}
}

type NeoForgeVersionsResponse struct {
	Versions []string `json:"versions"`
}

func (l *NeoForgeLoader) fetchVersions(ctx context.Context) ([]string, error) {
	var response NeoForgeVersionsResponse
	if err := fetchJSON(ctx, l.apiURL(), &response); err != nil {
		return nil, err
	}
	return response.Versions, nil
}

func formatNeoForgeMCVersion(version string) (string, bool) {
	parts := strings.Split(version, ".")
	if len(parts) < 2 {
		return "", false
	}
	majorNum := parts[0]
	if majorNum == "20" || majorNum == "21" {
		return fmt.Sprintf("1.%s.%s", majorNum, parts[1]), true
	}
	if len(parts) >= 3 {
		return fmt.Sprintf("%s.%s.%s", majorNum, parts[1], parts[2]), true
	}
	return fmt.Sprintf("%s.%s", majorNum, parts[1]), true
}

func neoForgeVersionPrefix(mcVersion string) (string, bool) {
	parts := strings.Split(mcVersion, ".")
	switch {
	case len(parts) >= 3 && parts[0] == "1" && (parts[1] == "20" || parts[1] == "21"):
		return parts[1] + "." + parts[2] + ".", true
	case len(parts) >= 3:
		return parts[0] + "." + parts[1] + "." + parts[2] + ".", true
	case len(parts) == 2 && parts[0] == "1" && (parts[1] == "20" || parts[1] == "21"):
		return parts[1] + ".0.", true
	case len(parts) == 2:
		return parts[0] + "." + parts[1] + ".", true
	default:
		return "", false
	}
}

func (l *NeoForgeLoader) getSupportedVersions(ctx context.Context, includeUnstable bool) ([]string, error) {
	rawVersions, err := l.fetchVersions(ctx)
	if err != nil {
		return nil, err
	}

	var versionsList []string
	seen := make(map[string]bool)
	for _, version := range rawVersions {
		if !includeUnstable && neoForgeUnstable(version) {
			continue
		}
		formatted, ok := formatNeoForgeMCVersion(version)
		if ok && !seen[formatted] {
			versionsList = append(versionsList, formatted)
			seen[formatted] = true
		}
	}

	SortVersions(versionsList)
	return versionsList, nil
}

func (l *NeoForgeLoader) GetSupportedVersions(ctx context.Context, options LoaderOptions) ([]string, error) {
	return l.getSupportedVersions(ctx, options.IncludeUnstable)
}

func (l *NeoForgeLoader) GetMetadata(ctx context.Context, options LoaderOptions) (*LoaderMetadata, error) {
	versions, err := l.getSupportedVersions(ctx, options.IncludeUnstable)
	if err != nil {
		return nil, err
	}
	md := &LoaderMetadata{MinecraftVersions: versions}
	if len(versions) > 0 {
		md.LatestVersion = versions[0]
	}
	target := options.MCVersion
	if target == "" && len(versions) > 0 {
		target = versions[0]
	}
	if target != "" {
		loaderVersions, err := l.getLoaderVersions(ctx, target, options.IncludeUnstable)
		if err != nil {
			return nil, err
		}
		md.LoaderVersions = loaderVersions
	}
	return md, nil
}

func (l *NeoForgeLoader) getLoaderVersions(ctx context.Context, minecraftVersion string, includeUnstable bool) ([]string, error) {
	rawVersions, err := l.fetchVersions(ctx)
	if err != nil {
		return nil, err
	}

	prefix, ok := neoForgeVersionPrefix(minecraftVersion)
	if !ok {
		return nil, nil
	}

	var loaderVersionsList []string
	for _, version := range rawVersions {
		if strings.HasPrefix(version, prefix) && (includeUnstable || !neoForgeUnstable(version)) {
			loaderVersionsList = append(loaderVersionsList, version)
		}
	}

	SortVersions(loaderVersionsList)
	return loaderVersionsList, nil
}

func (l *NeoForgeLoader) Load(ctx context.Context, options LoaderOptions, destDir string) (string, error) {
	supportedVersions, err := l.getSupportedVersions(ctx, options.IncludeUnstable)
	if err != nil {
		return "", fmt.Errorf("error getting NeoForge versions: %w", err)
	}

	versionID := options.MCVersion
	if versionID == "" {
		if len(supportedVersions) == 0 {
			return "", fmt.Errorf("no NeoForge versions found")
		}
		versionID = supportedVersions[0]
	}
	if !slices.Contains(supportedVersions, versionID) {
		return "", fmt.Errorf("version %s not found in NeoForge", versionID)
	}

	loaderVersions, err := l.getLoaderVersions(ctx, versionID, options.IncludeUnstable)
	if err != nil {
		return "", fmt.Errorf("error getting NeoForge loader versions: %w", err)
	}
	if len(loaderVersions) == 0 {
		return "", fmt.Errorf("no loader versions found for NeoForge on minecraft version %s", versionID)
	}

	latestLoaderVersion := loaderVersions[0]
	if options.LoaderVersion != "" {
		latestLoaderVersion = options.LoaderVersion
	}

	downloadURL := fmt.Sprintf("https://maven.neoforged.net/releases/net/neoforged/neoforge/%s/neoforge-%s-installer.jar", latestLoaderVersion, latestLoaderVersion)
	installerPath := filepath.Join(destDir, installerJarFilename)
	if err := downloadLoaderFile(ctx, downloadURL, installerPath); err != nil {
		return "", err
	}

	cmd, err := installerCommand(ctx, options.JavaPath, destDir)
	if err != nil {
		return "", fmt.Errorf("cannot prepare NeoForge installer: %w", err)
	}
	if err := cmd.Run(); err != nil {
		return "", fmt.Errorf("error running NeoForge installer: %w", err)
	}
	if err := os.Remove(installerPath); err != nil {
		return "", fmt.Errorf("error removing installer: %w", err)
	}
	return versionID, nil
}
