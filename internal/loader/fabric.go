package loader

import (
	"context"
	"fmt"
	"path/filepath"
	"slices"
)

const FabricAPIURL = "https://meta.fabricmc.net/v2/versions/"

type FabricGameVersion struct {
	Version string `json:"version"`
	Stable  bool   `json:"stable"`
}

type FabricLoaderVersion struct {
	Version string `json:"version"`
}

type FabricInstallerVersion struct {
	Version string `json:"version"`
	Stable  bool   `json:"stable"`
}

type FabricLoader struct{}

func NewFabricLoader() *FabricLoader {
	return &FabricLoader{}
}

func (l *FabricLoader) GetSupportedVersions(ctx context.Context, options LoaderOptions) ([]string, error) {
	return l.getGameVersions(ctx, options.IncludeUnstable)
}

func (l *FabricLoader) GetMetadata(ctx context.Context, options LoaderOptions) (*LoaderMetadata, error) {
	gameVersions, err := l.getGameVersions(ctx, options.IncludeUnstable)
	if err != nil {
		return nil, err
	}
	loaderVersions, err := l.getLoaderVersions(ctx)
	if err != nil {
		return nil, err
	}
	metadata := &LoaderMetadata{
		MinecraftVersions: gameVersions,
		LoaderVersions:    loaderVersions,
	}
	if len(gameVersions) > 0 {
		metadata.LatestVersion = gameVersions[0]
	}
	return metadata, nil
}

func (l *FabricLoader) Load(ctx context.Context, options LoaderOptions, destDir string) (string, error) {
	gameVersions, err := l.getGameVersions(ctx, options.IncludeUnstable)
	if err != nil {
		return "", fmt.Errorf("error getting Fabric versions: %w", err)
	}

	versionID := options.MCVersion
	if versionID == "" {
		if len(gameVersions) == 0 {
			return "", fmt.Errorf("no versions found for Fabric")
		}
		versionID = gameVersions[0]
	}
	if !slices.Contains(gameVersions, versionID) {
		return "", fmt.Errorf("version %s not found in Fabric", versionID)
	}

	loaderVersions, err := l.getLoaderVersions(ctx)
	if err != nil {
		return "", fmt.Errorf("error getting Fabric loader versions: %w", err)
	}
	if len(loaderVersions) == 0 {
		return "", fmt.Errorf("no loader versions found for Fabric")
	}
	latestLoaderVersion := loaderVersions[0]
	if options.LoaderVersion != "" {
		latestLoaderVersion = options.LoaderVersion
	}

	installerVersion := options.InstallerVersion
	if installerVersion == "" {
		installerVersion, err = l.getLatestInstallerVersion(ctx)
		if err != nil {
			return "", fmt.Errorf("error getting latest installer version: %w", err)
		}
	}

	downloadURL := fmt.Sprintf("%sloader/%s/%s/%s/server/jar",
		FabricAPIURL, versionID, latestLoaderVersion, installerVersion)

	finalPath := filepath.Join(destDir, serverJarFilename)
	if err := downloadLoaderFile(ctx, downloadURL, finalPath); err != nil {
		return "", err
	}
	return versionID, nil
}

func (l *FabricLoader) getGameVersions(ctx context.Context, includeUnstable bool) ([]string, error) {
	var versions []FabricGameVersion
	if err := fetchJSON(ctx, FabricAPIURL+"game", &versions); err != nil {
		return nil, err
	}

	var stableVersions []string
	for _, v := range versions {
		if includeUnstable || v.Stable {
			stableVersions = append(stableVersions, v.Version)
		}
	}
	return stableVersions, nil
}

func (l *FabricLoader) getLoaderVersions(ctx context.Context) ([]string, error) {
	var versions []FabricLoaderVersion
	if err := fetchJSON(ctx, FabricAPIURL+"loader", &versions); err != nil {
		return nil, err
	}

	loaderVersions := make([]string, 0, len(versions))
	for _, v := range versions {
		loaderVersions = append(loaderVersions, v.Version)
	}
	return loaderVersions, nil
}

func (l *FabricLoader) getLatestInstallerVersion(ctx context.Context) (string, error) {
	var versions []FabricInstallerVersion
	if err := fetchJSON(ctx, FabricAPIURL+"installer", &versions); err != nil {
		return "", err
	}

	for _, v := range versions {
		if v.Stable {
			return v.Version, nil
		}
	}
	return "", fmt.Errorf("no stable installer version found")
}
