package addons

import (
	"context"
	"fmt"
	"strconv"
	"strings"

	"github.com/andre-carbajal/plugin-minecraft-java/internal/domain"
)

type AddonUpdateFailure struct {
	ID     string `json:"id"`
	Name   string `json:"name,omitempty"`
	Reason string `json:"reason"`
}

type VersionAddonUpdateResult struct {
	Updated  []Addon              `json:"updated"`
	Disabled []Addon              `json:"disabled"`
	Failed   []AddonUpdateFailure `json:"failed"`
}

type versionUpdateContext struct {
	serverID            string
	srv                 *domain.Server
	loaders             []string
	includeDependencies bool
}

func (m *Manager) UpdateAddonsForServerVersion(ctx context.Context, serverID string, includeDependencies bool) (*VersionAddonUpdateResult, error) {
	srv, _, _, _, loaders, err := m.resolveServerAddonContext(serverID)
	if err != nil {
		if strings.Contains(strings.ToLower(err.Error()), "addon management is only supported") {
			return &VersionAddonUpdateResult{Updated: []Addon{}, Disabled: []Addon{}, Failed: []AddonUpdateFailure{}}, nil
		}
		return nil, err
	}
	if srv.Status != statusStopped {
		return nil, fmt.Errorf(errServerMustBeStopped)
	}

	list, err := m.ListAddons(ctx, serverID)
	if err != nil {
		return nil, err
	}

	result := &VersionAddonUpdateResult{
		Updated:  []Addon{},
		Disabled: []Addon{},
		Failed:   []AddonUpdateFailure{},
	}
	uCtx := versionUpdateContext{
		serverID:            serverID,
		srv:                 srv,
		loaders:             loaders,
		includeDependencies: includeDependencies,
	}

	for _, addon := range list.Items {
		if addon.Disabled {
			continue
		}

		switch addon.Source {
		case AddonSourceModrinth:
			m.updateModrinthAddonForServerVersion(ctx, uCtx, addon, result)
		case AddonSourceCurseForge:
			m.updateCurseForgeAddonForServerVersion(ctx, uCtx, addon, result)
		default:
			m.disableAddonForVersionUpdate(serverID, addon)
			result.Disabled = append(result.Disabled, addon)
		}
	}

	return result, nil
}

func (m *Manager) updateModrinthAddonForServerVersion(
	ctx context.Context,
	uCtx versionUpdateContext,
	addon Addon,
	result *VersionAddonUpdateResult,
) {
	versions, err := m.listModrinthVersions(ctx, addon.ProjectID, uCtx.loaders, uCtx.srv.Version)
	if err != nil {
		m.disableAddonAfterVersionUpdateFailure(uCtx.serverID, addon, fmt.Sprintf("failed checking compatible Modrinth versions: %v", err), result)
		return
	}
	if len(versions) == 0 {
		m.disableAddonForVersionUpdate(uCtx.serverID, addon)
		result.Disabled = append(result.Disabled, addon)
		return
	}

	latest := versions[0]
	if latest.VersionID == addon.VersionID {
		return
	}

	if err := m.InstallAddon(ctx, uCtx.serverID, InstallRequest{
		Source:              AddonSourceModrinth,
		ProjectID:           addon.ProjectID,
		VersionID:           latest.VersionID,
		IncludeDependencies: uCtx.includeDependencies,
	}); err != nil {
		m.disableAddonAfterVersionUpdateFailure(uCtx.serverID, addon, fmt.Sprintf("failed installing compatible Modrinth version: %v", err), result)
		return
	}

	m.removeReplacedAddonFile(uCtx.serverID, latest.PrimaryFilename(), addon.FileName)
	result.Updated = append(result.Updated, addon)
}

func (m *Manager) updateCurseForgeAddonForServerVersion(
	ctx context.Context,
	uCtx versionUpdateContext,
	addon Addon,
	result *VersionAddonUpdateResult,
) {
	modID, err := strconv.ParseInt(addon.ProjectID, 10, 64)
	if err != nil {
		m.disableAddonAfterVersionUpdateFailure(uCtx.serverID, addon, "invalid CurseForge project id", result)
		return
	}
	files, err := m.listCurseFiles(ctx, modID, uCtx.srv.Version, uCtx.srv.Loader)
	if err != nil {
		m.disableAddonAfterVersionUpdateFailure(uCtx.serverID, addon, fmt.Sprintf("failed checking compatible CurseForge files: %v", err), result)
		return
	}
	latest := chooseLatestCurseFile(files, uCtx.srv.Version, uCtx.srv.Loader)
	if latest == nil {
		m.disableAddonForVersionUpdate(uCtx.serverID, addon)
		result.Disabled = append(result.Disabled, addon)
		return
	}

	currentFileID, _ := strconv.ParseInt(addon.VersionID, 10, 64)
	if latest.ID == currentFileID {
		return
	}

	if err := m.InstallAddon(ctx, uCtx.serverID, InstallRequest{
		Source:              AddonSourceCurseForge,
		ProjectID:           addon.ProjectID,
		FileID:              latest.ID,
		IncludeDependencies: uCtx.includeDependencies,
	}); err != nil {
		m.disableAddonAfterVersionUpdateFailure(uCtx.serverID, addon, fmt.Sprintf("failed installing compatible CurseForge file: %v", err), result)
		return
	}

	m.removeReplacedAddonFile(uCtx.serverID, latest.FileName, addon.FileName)
	result.Updated = append(result.Updated, addon)
}

func (m *Manager) disableAddonAfterVersionUpdateFailure(serverID string, addon Addon, reason string, result *VersionAddonUpdateResult) {
	m.disableAddonForVersionUpdate(serverID, addon)
	result.Disabled = append(result.Disabled, addon)
	result.Failed = append(result.Failed, AddonUpdateFailure{
		ID:     addon.ID,
		Name:   addon.ProjectName,
		Reason: reason,
	})
}

func (m *Manager) disableAddonForVersionUpdate(serverID string, addon Addon) {
	_ = m.SetAddonDisabled(serverID, addon.ID, true)
}
