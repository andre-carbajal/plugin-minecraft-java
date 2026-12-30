package loader

import "context"

type LoaderOptions struct {
	MCVersion        string `json:"mcVersion,omitempty"`
	IncludeSnapshots bool   `json:"includeSnapshots,omitempty"`
	IncludeUnstable  bool   `json:"includeUnstable,omitempty"`
	BuildVersion     string `json:"buildVersion,omitempty"`
	LoaderVersion    string `json:"loaderVersion,omitempty"`
	InstallerVersion string `json:"installerVersion,omitempty"`
	JavaPath         string `json:"-"`
}

type LoaderMetadata struct {
	LatestVersion     string   `json:"latestVersion,omitempty"`
	MinecraftVersions []string `json:"minecraftVersions,omitempty"`
	BuildVersions     []string `json:"buildVersions,omitempty"`
	LoaderVersions    []string `json:"loaderVersions,omitempty"`
}

type ServerLoader interface {
	Load(ctx context.Context, options LoaderOptions, destDir string) (string, error)
	GetSupportedVersions(ctx context.Context, options LoaderOptions) ([]string, error)
	GetMetadata(ctx context.Context, options LoaderOptions) (*LoaderMetadata, error)
}
