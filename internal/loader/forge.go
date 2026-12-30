package loader

import (
	"context"
	"encoding/xml"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"strings"
)

const (
	ForgePromotionsURL    = "https://files.minecraftforge.net/net/minecraftforge/forge/promotions_slim.json"
	ForgeMavenMetadataURL = "https://maven.minecraftforge.net/net/minecraftforge/forge/maven-metadata.xml"
	ForgeMavenURL         = "https://maven.minecraftforge.net/net/minecraftforge/forge/"
	installerJarFilename  = "installer.jar"
)

type ForgeLoader struct{}

type forgePromotions struct {
	Promos map[string]string `json:"promos"`
}

type forgeMavenMetadata struct {
	Versioning struct {
		Versions struct {
			Version []string `xml:"version"`
		} `xml:"versions"`
	} `xml:"versioning"`
}

func NewForgeLoader() *ForgeLoader {
	return &ForgeLoader{}
}

func (l *ForgeLoader) GetSupportedVersions(ctx context.Context, _ LoaderOptions) ([]string, error) {
	var response forgePromotions
	if err := fetchJSON(ctx, ForgePromotionsURL, &response); err != nil {
		return nil, err
	}

	versionsByMC := make(map[string]struct{})
	for promotion := range response.Promos {
		for _, suffix := range []string{"-latest", "-recommended"} {
			if version, ok := strings.CutSuffix(promotion, suffix); ok {
				versionsByMC[version] = struct{}{}
			}
		}
	}
	versions := make([]string, 0, len(versionsByMC))
	for version := range versionsByMC {
		versions = append(versions, version)
	}
	SortVersions(versions)
	return versions, nil
}

func (l *ForgeLoader) GetMetadata(ctx context.Context, options LoaderOptions) (*LoaderMetadata, error) {
	versions, err := l.GetSupportedVersions(ctx, options)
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
		loaderVersions, err := l.getLoaderVersions(ctx, target)
		if err != nil {
			return nil, err
		}
		md.LoaderVersions = loaderVersions
	}
	return md, nil
}

func (l *ForgeLoader) getLoaderVersions(ctx context.Context, minecraftVersion string) ([]string, error) {
	resp, err := requestGet(ctx, ForgeMavenMetadataURL)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf(apiStatusErrorFmt, resp.StatusCode)
	}

	var metadata forgeMavenMetadata
	if err := xml.NewDecoder(io.LimitReader(resp.Body, maxLoaderBodyBytes)).Decode(&metadata); err != nil {
		return nil, err
	}

	prefix := minecraftVersion + "-"
	versions := make([]string, 0)
	for _, version := range metadata.Versioning.Versions.Version {
		if strings.HasPrefix(version, prefix) {
			versions = append(versions, version)
		}
	}

	SortVersions(versions)
	return versions, nil
}

func (l *ForgeLoader) Load(ctx context.Context, options LoaderOptions, destDir string) (string, error) {
	supportedVersions, err := l.GetSupportedVersions(ctx, options)
	if err != nil {
		return "", fmt.Errorf("error getting Forge versions: %w", err)
	}

	versionID := options.MCVersion
	if versionID == "" {
		if len(supportedVersions) == 0 {
			return "", fmt.Errorf("no versions found for Forge")
		}
		versionID = supportedVersions[0]
	}
	if !slices.Contains(supportedVersions, versionID) {
		return "", fmt.Errorf("version %s not found in Forge", versionID)
	}

	loaderVersions, err := l.getLoaderVersions(ctx, versionID)
	if err != nil {
		return "", fmt.Errorf("error getting Forge loader versions: %w", err)
	}
	if len(loaderVersions) == 0 {
		return "", fmt.Errorf("no loader versions found for Forge on minecraft version %s", versionID)
	}

	forgeVersion, err := resolveForgeVersion(loaderVersions, versionID, options.LoaderVersion)
	if err != nil {
		return "", err
	}

	downloadURL := fmt.Sprintf("%s%s/forge-%s-installer.jar", ForgeMavenURL, forgeVersion, forgeVersion)
	installerPath := filepath.Join(destDir, installerJarFilename)
	if err := downloadLoaderFile(ctx, downloadURL, installerPath); err != nil {
		return "", err
	}

	cmd, err := installerCommand(ctx, options.JavaPath, destDir)
	if err != nil {
		return "", fmt.Errorf("cannot prepare Forge installer: %w", err)
	}
	if err := cmd.Run(); err != nil {
		return "", fmt.Errorf("error running Forge installer: %w", err)
	}
	if err := os.Remove(installerPath); err != nil {
		return "", fmt.Errorf("error removing installer: %w", err)
	}
	return versionID, nil
}

func resolveForgeVersion(loaderVersions []string, mcVersion, requested string) (string, error) {
	if requested == "" {
		return loaderVersions[0], nil
	}
	selected := requested
	if !strings.HasPrefix(selected, mcVersion+"-") {
		selected = mcVersion + "-" + selected
	}
	if slices.Contains(loaderVersions, selected) {
		return selected, nil
	}
	return "", fmt.Errorf("invalid Forge loader version: %s", requested)
}
