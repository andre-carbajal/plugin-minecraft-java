package loader

import (
	"context"
	"fmt"
	"path/filepath"
)

const (
	ManifestURL       = "https://piston-meta.mojang.com/mc/game/version_manifest_v2.json"
	serverJarFilename = "server.jar"
)

type Manifest struct {
	Versions []Version `json:"versions"`
}

type Version struct {
	ID   string `json:"id"`
	URL  string `json:"url"`
	Type string `json:"type"`
}

type VersionDetails struct {
	Downloads Downloads `json:"downloads"`
}

type Downloads struct {
	Server DownloadInfo `json:"server"`
}

type DownloadInfo struct {
	URL string `json:"url"`
}

type VanillaLoader struct{}

func NewVanillaLoader() *VanillaLoader {
	return &VanillaLoader{}
}

func (l *VanillaLoader) GetSupportedVersions(ctx context.Context, options LoaderOptions) ([]string, error) {
	manifest, err := l.fetchManifest(ctx)
	if err != nil {
		return nil, fmt.Errorf("could not get version manifest: %w", err)
	}

	var versions []string
	for _, v := range manifest.Versions {
		if !options.IncludeSnapshots && v.Type == "snapshot" {
			continue
		}
		versions = append(versions, v.ID)
	}

	return versions, nil
}

func (l *VanillaLoader) GetMetadata(ctx context.Context, options LoaderOptions) (*LoaderMetadata, error) {
	versions, err := l.GetSupportedVersions(ctx, options)
	if err != nil {
		return nil, err
	}
	latest := ""
	if len(versions) > 0 {
		latest = versions[0]
	}
	return &LoaderMetadata{
		LatestVersion:     latest,
		MinecraftVersions: versions,
	}, nil
}

func (l *VanillaLoader) Load(ctx context.Context, options LoaderOptions, destDir string) (string, error) {
	manifest, err := l.fetchManifest(ctx)
	if err != nil {
		return "", err
	}

	versionID := options.MCVersion
	if versionID == "" {
		for _, v := range manifest.Versions {
			if options.IncludeSnapshots || v.Type != "snapshot" {
				versionID = v.ID
				break
			}
		}
		if versionID == "" {
			return "", fmt.Errorf("no versions available")
		}
	}

	var versionURL string
	for _, v := range manifest.Versions {
		if v.ID == versionID {
			versionURL = v.URL
			break
		}
	}
	if versionURL == "" {
		return "", fmt.Errorf("version %s not found in Mojang", versionID)
	}

	details, err := l.fetchVersionDetails(ctx, versionURL)
	if err != nil {
		return "", err
	}

	finalPath := filepath.Join(destDir, serverJarFilename)
	if err := downloadLoaderFile(ctx, details.Downloads.Server.URL, finalPath); err != nil {
		return "", err
	}
	return versionID, nil
}

func (l *VanillaLoader) fetchManifest(ctx context.Context) (*Manifest, error) {
	var m Manifest
	if err := fetchJSON(ctx, ManifestURL, &m); err != nil {
		return nil, err
	}
	return &m, nil
}

func (l *VanillaLoader) fetchVersionDetails(ctx context.Context, url string) (*VersionDetails, error) {
	var d VersionDetails
	if err := fetchJSON(ctx, url, &d); err != nil {
		return nil, err
	}
	return &d, nil
}
