package addons

import (
	"context"
	"crypto/sha1"
	"crypto/sha512"
	"encoding/hex"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/andre-carbajal/plugin-minecraft-java/internal/domain"
)

const (
	statusStopped           = "STOPPED"
	errServerMustBeStopped  = "server must be stopped to modify addons"
	errProjectIDRequired    = "projectId is required"
	errAddonIDRequired      = "addon id is required"
	errUnsupportedSourceFmt = "unsupported source: %s"
)

type Manager struct {
	adapterMu            sync.RWMutex
	adapterServer        *domain.Server
	adapterRoot          string
	adapterCurseForgeKey string
	httpClient           *http.Client
	userAgent            string
	addonCacheMu         sync.Mutex
	addonCache           map[string]addonCacheEntry
	categoryCacheMu      sync.Mutex
	categoryCache        map[string]categoryCacheEntry
	provenanceMu         sync.Mutex
}

func NewManager() *Manager {
	return &Manager{
		httpClient: &http.Client{
			Timeout: 30 * time.Second,
		},
		userAgent:     "andre-carbajal/naviserver",
		addonCache:    make(map[string]addonCacheEntry),
		categoryCache: make(map[string]categoryCacheEntry),
	}
}

func (m *Manager) resolveCurseForgeAPIKey() string {
	m.adapterMu.RLock()
	key := m.adapterCurseForgeKey
	m.adapterMu.RUnlock()
	return strings.TrimSpace(key)
}

func (m *Manager) preloadModrinthIcons(ctx context.Context, versions map[string]modrinthVersion) map[string]string {
	projectIDs := make(map[string]struct{})
	for _, version := range versions {
		if projectID := strings.TrimSpace(version.ProjectID); projectID != "" {
			projectIDs[projectID] = struct{}{}
		}
	}
	if len(projectIDs) == 0 {
		return map[string]string{}
	}

	icons := make(map[string]string, len(projectIDs))
	var mu sync.Mutex
	var wg sync.WaitGroup
	sem := make(chan struct{}, 8)

	for projectID := range projectIDs {
		wg.Go(func() {
			select {
			case sem <- struct{}{}:
				defer func() { <-sem }()
			case <-ctx.Done():
				return
			}

			iconURL, err := m.getModrinthProjectIcon(ctx, projectID)
			if err != nil || strings.TrimSpace(iconURL) == "" {
				return
			}

			mu.Lock()
			icons[projectID] = iconURL
			mu.Unlock()
		})
	}

	wg.Wait()
	return icons
}

func (m *Manager) ListAddons(ctx context.Context, serverID string) (*ListResponse, error) {
	return m.listAddons(ctx, serverID, false)
}

func (m *Manager) SyncAddons(ctx context.Context, serverID string) (*ListResponse, error) {
	return m.listAddons(ctx, serverID, true)
}

func (m *Manager) listAddons(ctx context.Context, serverID string, forceRefresh bool) (*ListResponse, error) {
	return m.listAddonsWithOptions(ctx, serverID, forceRefresh, true, true)
}

func (m *Manager) listAddonsReadOnly(ctx context.Context, serverID string) (*ListResponse, error) {
	return m.listAddonsWithOptions(ctx, serverID, false, false, false)
}

type addonCatalogSnapshot struct {
	modrinthCurrent   map[string]modrinthVersion
	modrinthLatest    map[string]modrinthVersion
	curseMatches      map[uint32]curseMatch
	modrinthIconCache map[string]string
	degraded          bool
}

func (m *Manager) listAddonsWithOptions(
	ctx context.Context,
	serverID string,
	forceRefresh,
	createAddonDir,
	persist bool,
) (*ListResponse, error) {
	srv, root, addonType, addonDir, loaders, err := m.resolveServerAddonContextWithOptions(serverID, createAddonDir)
	if err != nil {
		return nil, err
	}

	scannedItems, dirMissing, err := scanAddonFiles(root, addonDir)
	if err != nil {
		return nil, err
	}
	if dirMissing {
		return &ListResponse{AddonType: addonType, Items: []Addon{}}, nil
	}

	provenance := readProvenanceBestEffort(addonDir)
	cacheKey := addonListCacheKey(serverID, srv, scannedItems, provenance)
	if !forceRefresh {
		if cached, ok := m.getCachedAddonList(serverID, cacheKey); ok {
			return cached, nil
		}
	}

	if len(scannedItems) == 0 {
		response := &ListResponse{AddonType: addonType, Items: []Addon{}}
		m.persistAddonList(persist, serverID, cacheKey, addonDir, srv, addonType, response)
		return response, nil
	}

	persistentCache, err := readPersistentAddonCache(addonDir, srv, addonType)
	if err != nil {
		persistentCache = nil
	}

	cachedAddons, itemsToRefresh := partitionAddonItems(scannedItems, persistentCache, provenance, addonType, forceRefresh)
	if len(itemsToRefresh) == 0 {
		response := &ListResponse{AddonType: addonType, Items: cachedAddons}
		sortAddons(response.Items)
		m.persistAddonList(persist, serverID, cacheKey, addonDir, srv, addonType, response)
		return response, nil
	}

	snapshot, err := m.fetchAddonCatalogSnapshot(ctx, itemsToRefresh, loaders, srv.Version)
	if err != nil {
		return nil, err
	}

	addons := make([]Addon, 0, len(cachedAddons)+len(itemsToRefresh))
	addons = append(addons, cachedAddons...)
	for _, item := range itemsToRefresh {
		addons = append(addons, m.buildAddonEntry(ctx, item, srv, addonType, provenance, snapshot))
	}
	sortAddons(addons)

	response := &ListResponse{AddonType: addonType, Items: addons}
	m.persistAddonList(persist && !snapshot.degraded, serverID, cacheKey, addonDir, srv, addonType, response)
	return response, nil
}

func scanAddonFiles(root, addonDir string) ([]scannedAddonFile, bool, error) {
	entries, err := os.ReadDir(addonDir)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return nil, true, nil
		}
		return nil, false, fmt.Errorf("failed to read addons directory: %w", err)
	}

	scannedItems := make([]scannedAddonFile, 0, len(entries))
	for _, entry := range entries {
		if entry.IsDir() || !isAddonJarFile(entry.Name()) {
			continue
		}
		entryName := entry.Name()
		fullPath := filepath.Join(addonDir, entryName)
		info, err := entry.Info()
		if err != nil {
			continue
		}
		relPath := strings.ReplaceAll(strings.TrimPrefix(fullPath, root), "\\", "/")
		if !strings.HasPrefix(relPath, "/") {
			relPath = "/" + relPath
		}
		scannedItems = append(scannedItems, scannedAddonFile{
			fileName:   entryName,
			fullPath:   fullPath,
			relPath:    relPath,
			size:       info.Size(),
			modifiedAt: info.ModTime(),
			disabled:   isAddonDisabledFile(entryName),
		})
	}
	return scannedItems, false, nil
}

func readProvenanceBestEffort(addonDir string) *addonProvenanceStore {
	provenance, err := readAddonProvenance(addonDir)
	if err != nil {
		if !errors.Is(err, os.ErrNotExist) {
			// A damaged or unknown provenance file must not hide installed addons.
			// Fall back to the catalog matchers, which preserve legacy behavior.
			slog.Default().With("component", "addons").Warn("failed to read addon provenance", "err", err)
		}
		return nil
	}
	return provenance
}

func partitionAddonItems(
	scannedItems []scannedAddonFile,
	persistentCache *persistentAddonCache,
	provenance *addonProvenanceStore,
	addonType AddonType,
	forceRefresh bool,
) ([]Addon, []scannedAddonFile) {
	cachedAddons := make([]Addon, 0, len(scannedItems))
	itemsToRefresh := make([]scannedAddonFile, 0, len(scannedItems))
	for _, item := range scannedItems {
		if !forceRefresh {
			if addon, ok := cachedAddonForItemWithProvenance(persistentCache, provenance, item, addonType); ok {
				cachedAddons = append(cachedAddons, addon)
				continue
			}
		}
		sha1Hash, sha512Hash, fp, err := computeJarMetadata(item.fullPath)
		if err != nil {
			continue
		}
		item.sha1 = sha1Hash
		item.sha512 = sha512Hash
		item.fingerprint = fp
		itemsToRefresh = append(itemsToRefresh, item)
	}
	return cachedAddons, itemsToRefresh
}

func (m *Manager) persistAddonList(
	persist bool,
	serverID,
	cacheKey,
	addonDir string,
	srv *domain.Server,
	addonType AddonType,
	response *ListResponse,
) {
	if !persist {
		return
	}
	m.storeCachedAddonList(serverID, cacheKey, response)
	_ = writePersistentAddonCache(addonDir, srv, addonType, response)
}

func (m *Manager) fetchAddonCatalogSnapshot(
	ctx context.Context,
	itemsToRefresh []scannedAddonFile,
	loaders []string,
	mcVersion string,
) (addonCatalogSnapshot, error) {
	snapshot := addonCatalogSnapshot{
		modrinthCurrent: map[string]modrinthVersion{},
		modrinthLatest:  map[string]modrinthVersion{},
		curseMatches:    map[uint32]curseMatch{},
	}

	var modrinthCurrentErr, modrinthLatestErr, curseErr error
	var metadataWG sync.WaitGroup
	metadataWG.Add(3)
	go func() {
		defer metadataWG.Done()
		res, err := m.modrinthVersionsFromHashes(ctx, itemsToRefresh)
		if err != nil {
			modrinthCurrentErr = err
			return
		}
		snapshot.modrinthCurrent = res
	}()
	go func() {
		defer metadataWG.Done()
		res, err := m.modrinthLatestFromHashes(ctx, itemsToRefresh, loaders, []string{mcVersion})
		if err != nil {
			modrinthLatestErr = err
			return
		}
		snapshot.modrinthLatest = res
	}()
	go func() {
		defer metadataWG.Done()
		res, err := m.curseForgeByFingerprints(ctx, itemsToRefresh)
		if err != nil {
			curseErr = err
			return
		}
		snapshot.curseMatches = res
	}()
	metadataWG.Wait()

	if err := ctx.Err(); err != nil {
		return addonCatalogSnapshot{}, err
	}

	logCatalogLookupWarning("Modrinth current versions lookup failed", modrinthCurrentErr)
	logCatalogLookupWarning("Modrinth latest versions lookup failed", modrinthLatestErr)
	logCatalogLookupWarning("CurseForge fingerprint lookup failed", curseErr)
	if modrinthCurrentErr != nil || modrinthLatestErr != nil || curseErr != nil {
		snapshot.degraded = true
	}

	if len(snapshot.curseMatches) > 0 {
		if err := m.enrichCurseForgeMatches(ctx, snapshot.curseMatches); err != nil {
			snapshot.degraded = true
			// Metadata enrichment must not hide an otherwise valid installed mod.
			slog.Default().With("component", "addons").Warn("failed to load CurseForge mod metadata", "err", err)
		}
	}

	snapshot.modrinthIconCache = m.preloadModrinthIcons(ctx, snapshot.modrinthCurrent)
	return snapshot, nil
}

func logCatalogLookupWarning(msg string, err error) {
	if err != nil {
		slog.Default().With("component", "addons").Warn(msg, "err", err)
	}
}

func (m *Manager) buildAddonEntry(
	ctx context.Context,
	item scannedAddonFile,
	srv *domain.Server,
	addonType AddonType,
	provenance *addonProvenanceStore,
	snapshot addonCatalogSnapshot,
) Addon {
	addon := Addon{
		ID:               item.fileName,
		Name:             trimJarSuffix(item.fileName),
		FileName:         item.fileName,
		Path:             item.relPath,
		Source:           AddonSourceManual,
		Type:             addonType,
		Status:           AddonStatusUnknownSource,
		HashSHA1:         item.sha1,
		HashSHA512:       item.sha512,
		CurseFingerprint: item.fingerprint,
		Size:             item.size,
		ModifiedAt:       item.modifiedAt.UTC().Format(time.RFC3339Nano),
		Disabled:         item.disabled,
	}

	provenanceEntry, hasProvenance := provenance.entryForItem(item)
	_, hasModrinthMatch := snapshot.modrinthCurrent[item.sha1]
	_, hasCurseForgeMatch := snapshot.curseMatches[item.fingerprint]
	useModrinth := hasModrinthMatch
	useCurseForge := !useModrinth && hasCurseForgeMatch
	if hasProvenance {
		useModrinth = provenanceEntry.Source == AddonSourceModrinth
		useCurseForge = provenanceEntry.Source == AddonSourceCurseForge
	}

	switch {
	case useModrinth && hasModrinthMatch:
		applyModrinthAddonMetadata(&addon, item, snapshot)
	case useCurseForge && hasCurseForgeMatch:
		m.applyCurseForgeAddonMetadata(ctx, &addon, item, srv, snapshot.curseMatches[item.fingerprint])
	case hasProvenance:
		// Keep the recorded source even when the corresponding catalog is
		// temporarily unavailable. Never silently switch to the other
		// catalog for an explicitly installed artifact.
		applyAddonProvenanceFallback(&addon, provenanceEntry)
	}
	return addon
}

func applyModrinthAddonMetadata(addon *Addon, item scannedAddonFile, snapshot addonCatalogSnapshot) {
	current := snapshot.modrinthCurrent[item.sha1]
	addon.Source = AddonSourceModrinth
	addon.Status = AddonStatusInstalled
	addon.ProjectID = current.ProjectID
	addon.ProjectName = current.ProjectTitle
	addon.ProjectSlug = current.ProjectSlug
	addon.ProjectURL = modrinthProjectBaseURL + current.ProjectID
	if current.ProjectID != "" {
		addon.IconURL = snapshot.modrinthIconCache[current.ProjectID]
	}
	addon.VersionID = current.VersionID
	addon.VersionName = current.VersionName
	addon.VersionLabel = current.VersionNumber
	addon.ReleaseType = ReleaseType(current.VersionType)

	if latest, hasLatest := snapshot.modrinthLatest[item.sha1]; hasLatest && !item.disabled {
		if latest.VersionID != "" && latest.VersionID != current.VersionID {
			addon.Status = AddonStatusUpdateAvailable
			mapped := mapModrinthVersion(latest)
			mapped.ReleaseType = ReleaseType(latest.VersionType)
			addon.Latest = &mapped
		}
	}
}

func (m *Manager) applyCurseForgeAddonMetadata(
	ctx context.Context,
	addon *Addon,
	item scannedAddonFile,
	srv *domain.Server,
	match curseMatch,
) {
	modID := match.resolvedModID()
	addon.Source = AddonSourceCurseForge
	addon.Status = AddonStatusInstalled
	addon.ProjectID = strconv.FormatInt(modID, 10)
	addon.ProjectName = match.Mod.Name
	addon.ProjectSlug = match.Mod.Slug
	addon.ProjectURL = match.Mod.Links.WebsiteURL
	addon.IconURL = match.Mod.iconURL()
	addon.VersionID = strconv.FormatInt(match.File.ID, 10)
	addon.VersionName = match.File.DisplayName
	addon.VersionLabel = match.File.FileName
	addon.ReleaseType = mapCurseReleaseType(match.File.ReleaseType)

	latest, deps := m.findLatestCurseFile(ctx, modID, srv.Version, srv.Loader)
	if latest != nil && latest.ID != match.File.ID && !item.disabled {
		addon.Status = AddonStatusUpdateAvailable
		mapped := mapCurseFile(*latest)
		addon.Latest = &mapped
	}
	addon.MissingDependencies = deps
}

func sortAddons(addons []Addon) {
	sort.Slice(addons, func(i, j int) bool {
		if addons[i].Status != addons[j].Status {
			return addons[i].Status < addons[j].Status
		}
		return strings.ToLower(addons[i].Name) < strings.ToLower(addons[j].Name)
	})
}

func (m *Manager) SearchAddonsWithOptions(
	ctx context.Context,
	serverID string,
	req SearchRequest,
) (*SearchResponse, error) {
	srv, _, _, _, loaders, err := m.resolveServerAddonContext(serverID)
	if err != nil {
		return nil, err
	}
	query := strings.TrimSpace(req.Query)
	source := strings.TrimSpace(req.Source)
	offset := max(req.Offset, 0)
	limit := clampSearchLimit(req.Limit)

	targetVersion := strings.TrimSpace(req.GameVersion)
	if targetVersion == "" {
		targetVersion = srv.Version
	}
	categories := sanitizeCategories(req.Categories)
	releaseTypes := normalizeReleaseTypes(req.ReleaseTypes)

	results := make([]SearchResult, 0, limit)
	allowModrinth := source == "" || source == "all" || source == string(AddonSourceModrinth)
	allowCurse := source == "" || source == "all" || source == string(AddonSourceCurseForge)
	hasMore := false

	if allowModrinth {
		items, modrinthHasMore, err := m.searchModrinth(ctx, modrinthSearchParams{
			Query:        query,
			Loaders:      loaders,
			MCVersion:    targetVersion,
			Categories:   categories,
			ReleaseTypes: releaseTypes,
			Offset:       offset,
			Limit:        limit,
		})
		if err == nil {
			results = append(results, items...)
			hasMore = hasMore || modrinthHasMore
		} else {
			slog.Default().With("component", "addons").Warn("Modrinth addon search failed", "query", query, "err", err)
			if source == string(AddonSourceModrinth) {
				return nil, err
			}
		}
	}

	if allowCurse {
		items, curseHasMore, err := m.searchCurseForge(ctx, curseSearchParams{
			Query:        query,
			MCVersion:    targetVersion,
			Loader:       srv.Loader,
			Categories:   categories,
			ReleaseTypes: releaseTypes,
			Offset:       offset,
			Limit:        limit,
		})
		if err != nil {
			if handleErr := handleCurseSearchError(err, allowModrinth, source, query); handleErr != nil {
				return nil, handleErr
			}
		} else {
			results = append(results, items...)
			hasMore = hasMore || curseHasMore
		}
	}

	nextOffset := offset + limit
	if !hasMore {
		nextOffset = offset + len(results)
	}
	return &SearchResponse{Items: results, HasMore: hasMore, NextOffset: nextOffset}, nil
}

func clampSearchLimit(limit int) int {
	if limit <= 0 {
		return 20
	}
	if limit > 50 {
		return 50
	}
	return limit
}

func handleCurseSearchError(err error, allowModrinth bool, source, query string) error {
	if errors.Is(err, errCurseForgeKeyMissing) {
		if allowModrinth {
			return nil
		}
		return err
	}
	if source == string(AddonSourceCurseForge) {
		return err
	}
	// Mixed searches may still return results from Modrinth, but do not
	// hide CurseForge API/query failures from server logs.
	slog.Default().With("component", "addons").Warn("CurseForge addon search failed", "query", query, "err", err)
	return nil
}

func (m *Manager) ListAddonCategories(
	ctx context.Context,
	serverID string,
	source string,
) (*CategoriesResponse, error) {
	srv, _, addonType, _, _, err := m.resolveServerAddonContext(serverID)
	if err != nil {
		return nil, err
	}

	resolvedSource := AddonSource(strings.ToLower(strings.TrimSpace(source)))
	if resolvedSource == "" {
		resolvedSource = AddonSourceModrinth
	}
	if resolvedSource != AddonSourceModrinth && resolvedSource != AddonSourceCurseForge {
		return nil, fmt.Errorf(errUnsupportedSourceFmt, resolvedSource)
	}

	cacheKey := fmt.Sprintf("%s:%s:%s", resolvedSource, addonType, strings.ToLower(strings.TrimSpace(srv.Loader)))
	if cached, ok := m.getCachedCategories(cacheKey); ok {
		return &CategoriesResponse{Source: resolvedSource, Categories: cached}, nil
	}

	var categories []AddonCategory
	switch resolvedSource {
	case AddonSourceModrinth:
		categories, err = m.listModrinthCategories(ctx, addonType)
	case AddonSourceCurseForge:
		categories, err = m.listCurseForgeCategories(ctx, srv.Loader)
	}
	if err != nil {
		return nil, err
	}

	m.storeCachedCategories(cacheKey, categories)
	return &CategoriesResponse{Source: resolvedSource, Categories: categories}, nil
}

func (m *Manager) getCachedCategories(cacheKey string) ([]AddonCategory, bool) {
	m.categoryCacheMu.Lock()
	defer m.categoryCacheMu.Unlock()
	if m.categoryCache == nil {
		return nil, false
	}
	cached, ok := m.categoryCache[cacheKey]
	if !ok || !time.Now().Before(cached.expiresAt) {
		return nil, false
	}
	return append([]AddonCategory(nil), cached.categories...), true
}

func (m *Manager) storeCachedCategories(cacheKey string, categories []AddonCategory) {
	m.categoryCacheMu.Lock()
	defer m.categoryCacheMu.Unlock()
	if m.categoryCache == nil {
		m.categoryCache = make(map[string]categoryCacheEntry)
	}
	m.categoryCache[cacheKey] = categoryCacheEntry{
		expiresAt:  time.Now().Add(30 * time.Minute),
		categories: append([]AddonCategory(nil), categories...),
	}
}

func (m *Manager) ListAddonVersions(
	ctx context.Context,
	serverID string,
	req VersionsRequest,
) (*VersionsResponse, error) {
	srv, _, _, _, loaders, err := m.resolveServerAddonContext(serverID)
	if err != nil {
		return nil, err
	}
	if strings.TrimSpace(req.ProjectID) == "" {
		return nil, fmt.Errorf(errProjectIDRequired)
	}

	targetVersion := strings.TrimSpace(req.GameVersion)
	if targetVersion == "" {
		targetVersion = srv.Version
	}
	releaseTypes := normalizeReleaseTypes(req.ReleaseTypes)

	switch req.Source {
	case AddonSourceModrinth:
		versions, err := m.listModrinthVersions(ctx, req.ProjectID, loaders, targetVersion)
		if err != nil {
			return nil, err
		}
		mapped := filterAddonVersionsByReleaseTypes(mapModrinthVersions(versions), releaseTypes)
		return &VersionsResponse{Versions: mapped}, nil
	case AddonSourceCurseForge:
		modID, err := strconv.ParseInt(req.ProjectID, 10, 64)
		if err != nil {
			return nil, fmt.Errorf("invalid curseforge project id")
		}
		files, err := m.listCurseFiles(ctx, modID, targetVersion, srv.Loader)
		if err != nil {
			return nil, err
		}
		mapped := filterAddonVersionsByReleaseTypes(
			mapCurseFiles(listCompatibleCurseFiles(files, targetVersion, srv.Loader)),
			releaseTypes,
		)
		return &VersionsResponse{Versions: mapped}, nil
	default:
		return nil, fmt.Errorf(errUnsupportedSourceFmt, req.Source)
	}
}

func (m *Manager) InstallAddon(ctx context.Context, serverID string, req InstallRequest) error {
	srv, _, _, addonDir, loaders, err := m.resolveServerAddonContext(serverID)
	if err != nil {
		return err
	}
	if srv.Status != statusStopped {
		return fmt.Errorf(errServerMustBeStopped)
	}
	if req.ProjectID == "" {
		return fmt.Errorf(errProjectIDRequired)
	}

	source := req.Source
	if source == "" {
		source = AddonSourceModrinth
	}
	defer m.invalidateAddonListCache(serverID)

	switch source {
	case AddonSourceModrinth:
		return m.installModrinthAddon(ctx, addonDir, loaders, srv.Version, req)
	case AddonSourceCurseForge:
		return m.installCurseForgeAddon(ctx, addonDir, srv.Version, srv.Loader, req)
	default:
		return fmt.Errorf(errUnsupportedSourceFmt, source)
	}
}

func (m *Manager) installModrinthAddon(
	ctx context.Context,
	addonDir string,
	loaders []string,
	mcVersion string,
	req InstallRequest,
) error {
	root, dependencies, err := m.resolveModrinthAddonGraph(
		ctx,
		req.ProjectID,
		req.VersionID,
		loaders,
		mcVersion,
		req.IncludeDependencies,
	)
	if err != nil {
		return err
	}
	if root.modrinth == nil {
		return fmt.Errorf("resolved Modrinth version is missing catalog data")
	}
	if err := m.downloadModrinthFile(ctx, addonDir, *root.modrinth, root.ProjectID); err != nil {
		return err
	}
	if !req.IncludeDependencies {
		return nil
	}
	for _, dependency := range dependencies {
		if dependency.modrinth == nil {
			return fmt.Errorf("resolved Modrinth dependency %s is missing catalog data", dependency.ProjectID)
		}
		if err := m.downloadModrinthFile(ctx, addonDir, *dependency.modrinth, dependency.ProjectID); err != nil {
			return fmt.Errorf("failed to download Modrinth dependency %s: %w", dependency.ProjectID, err)
		}
	}
	return nil
}

func (m *Manager) installCurseForgeAddon(
	ctx context.Context,
	addonDir,
	mcVersion,
	loader string,
	req InstallRequest,
) error {
	if m.resolveCurseForgeAPIKey() == "" {
		return errCurseForgeKeyMissing
	}
	root, dependencies, err := m.resolveCurseForgeAddonGraph(
		ctx,
		req.ProjectID,
		req.FileID,
		mcVersion,
		loader,
		req.IncludeDependencies,
	)
	if err != nil {
		return err
	}
	if root.curseForge == nil {
		return fmt.Errorf("resolved CurseForge file is missing catalog data")
	}
	if err := m.downloadCurseForgeFile(ctx, addonDir, *root.curseForge); err != nil {
		return err
	}
	if !req.IncludeDependencies {
		return nil
	}
	for _, dependency := range dependencies {
		if dependency.curseForge == nil {
			return fmt.Errorf("resolved CurseForge dependency %s is missing catalog data", dependency.ProjectID)
		}
		if err := m.downloadCurseForgeFile(ctx, addonDir, *dependency.curseForge); err != nil {
			return fmt.Errorf("failed to download CurseForge dependency %s: %w", dependency.ProjectID, err)
		}
	}
	return nil
}

func (m *Manager) downloadModrinthFile(ctx context.Context, addonDir string, version modrinthVersion, fallbackProjectID string) error {
	fileURL := version.PrimaryFileURL()
	rawFileName := version.PrimaryFilename()
	if fileURL == "" || strings.TrimSpace(rawFileName) == "" {
		return fmt.Errorf("Modrinth version does not provide a downloadable file")
	}
	fileName, err := safeAddonFileName(rawFileName)
	if err != nil {
		return fmt.Errorf("unsafe Modrinth addon filename %q: %w", rawFileName, err)
	}
	if err := m.downloadToFile(ctx, fileURL, filepath.Join(addonDir, fileName), nil); err != nil {
		return err
	}
	projectID := strings.TrimSpace(version.ProjectID)
	if projectID == "" {
		projectID = strings.TrimSpace(fallbackProjectID)
	}
	if err := m.recordAddonProvenance(addonDir, fileName, addonProvenanceEntry{
		Source:    AddonSourceModrinth,
		ProjectID: projectID,
		VersionID: version.VersionID,
	}); err != nil {
		return fmt.Errorf("failed to record Modrinth provenance for %s: %w", fileName, err)
	}
	return nil
}

func (m *Manager) downloadCurseForgeFile(ctx context.Context, addonDir string, file curseFile) error {
	if strings.TrimSpace(file.FileName) == "" {
		return fmt.Errorf("CurseForge file has no filename")
	}
	fileName, err := safeAddonFileName(file.FileName)
	if err != nil {
		return fmt.Errorf("unsafe CurseForge addon filename %q: %w", file.FileName, err)
	}
	downloadURL := file.DownloadURL
	if downloadURL == "" {
		downloadURL, err = m.getCurseFileDownloadURL(ctx, file.ModID, file.ID)
		if err != nil {
			return err
		}
	}
	if strings.TrimSpace(downloadURL) == "" {
		return fmt.Errorf("CurseForge file has no download url")
	}
	if err := m.downloadToFile(ctx, downloadURL, filepath.Join(addonDir, fileName), m.curseForgeHeaders()); err != nil {
		return err
	}
	if err := m.recordAddonProvenance(addonDir, fileName, addonProvenanceEntry{
		Source:    AddonSourceCurseForge,
		ProjectID: strconv.FormatInt(file.ModID, 10),
		VersionID: strconv.FormatInt(file.ID, 10),
		FileID:    file.ID,
	}); err != nil {
		return fmt.Errorf("failed to record CurseForge provenance for %s: %w", fileName, err)
	}
	return nil
}

func (m *Manager) DeleteAddon(serverID, addonID string) error {
	srv, _, _, addonDir, _, err := m.resolveServerAddonContext(serverID)
	if err != nil {
		return err
	}
	if srv.Status != statusStopped {
		return fmt.Errorf(errServerMustBeStopped)
	}
	if strings.TrimSpace(addonID) == "" {
		return fmt.Errorf(errAddonIDRequired)
	}

	base, err := safeAddonFileName(addonID)
	if err != nil {
		return err
	}
	target := filepath.Join(addonDir, base)
	if err := os.Remove(target); err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return fmt.Errorf("addon not found")
		}
		return err
	}
	if err := m.removeAddonProvenance(addonDir, base); err != nil {
		return err
	}
	m.invalidateAddonListCache(serverID)
	return nil
}

func (m *Manager) SetAddonDisabled(serverID, addonID string, disabled bool) error {
	srv, _, _, addonDir, _, err := m.resolveServerAddonContext(serverID)
	if err != nil {
		return err
	}
	if srv.Status != statusStopped {
		return fmt.Errorf(errServerMustBeStopped)
	}
	if strings.TrimSpace(addonID) == "" {
		return fmt.Errorf(errAddonIDRequired)
	}

	base, err := safeAddonFileName(addonID)
	if err != nil {
		return err
	}
	currentDisabled := isAddonDisabledFile(base)
	if currentDisabled == disabled {
		return nil
	}

	source := filepath.Join(addonDir, base)
	targetName := base + ".disabled"
	if !disabled {
		targetName = strings.TrimSuffix(base, ".disabled")
	}
	target := filepath.Join(addonDir, targetName)
	if _, err := os.Stat(target); err == nil {
		return fmt.Errorf("target addon already exists")
	} else if !errors.Is(err, os.ErrNotExist) {
		return err
	}
	if err := os.Rename(source, target); err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return fmt.Errorf("addon not found")
		}
		return err
	}
	if err := m.renameAddonProvenance(addonDir, base, targetName); err != nil {
		return err
	}
	m.invalidateAddonListCache(serverID)
	return nil
}

func (m *Manager) UpdateAddon(ctx context.Context, serverID, addonID string, includeDependencies bool) error {
	list, err := m.ListAddons(ctx, serverID)
	if err != nil {
		return err
	}
	var addon *Addon
	for i := range list.Items {
		if list.Items[i].ID == addonID {
			addon = &list.Items[i]
			break
		}
	}
	if addon == nil {
		return fmt.Errorf("addon not found")
	}
	if addon.Status != AddonStatusUpdateAvailable || addon.Latest == nil {
		return fmt.Errorf("addon does not have an update available")
	}

	var req InstallRequest
	switch addon.Source {
	case AddonSourceModrinth:
		req = InstallRequest{
			Source:              AddonSourceModrinth,
			ProjectID:           addon.ProjectID,
			VersionID:           addon.Latest.VersionID,
			IncludeDependencies: includeDependencies,
		}
	case AddonSourceCurseForge:
		req = InstallRequest{
			Source:              AddonSourceCurseForge,
			ProjectID:           addon.ProjectID,
			FileID:              addon.Latest.FileID,
			IncludeDependencies: includeDependencies,
		}
	default:
		return fmt.Errorf("unsupported addon source for update")
	}

	if err := m.InstallAddon(ctx, serverID, req); err != nil {
		return err
	}
	m.removeReplacedAddonFile(serverID, addon.Latest.Filename, addon.FileName)
	return nil
}

func (m *Manager) removeReplacedAddonFile(serverID, newFileName, oldFileName string) {
	if newFileName != "" && oldFileName != "" && newFileName != oldFileName {
		_ = m.DeleteAddon(serverID, oldFileName)
	}
}

func (m *Manager) UpdateAllAddons(ctx context.Context, serverID string, includeDependencies bool) (*UpdateAllResult, error) {
	list, err := m.ListAddons(ctx, serverID)
	if err != nil {
		return nil, err
	}
	result := &UpdateAllResult{Updated: []Addon{}}
	for _, addon := range list.Items {
		if addon.Status != AddonStatusUpdateAvailable {
			continue
		}
		if err := m.UpdateAddon(ctx, serverID, addon.ID, includeDependencies); err != nil {
			result.Failed = append(result.Failed, struct {
				ID    string `json:"id"`
				Error string `json:"error"`
			}{ID: addon.ID, Error: err.Error()})
			continue
		}
		result.Updated = append(result.Updated, addon)
	}
	return result, nil
}

func (m *Manager) resolveServerAddonContext(serverID string) (*domain.Server, string, AddonType, string, []string, error) {
	return m.resolveServerAddonContextWithOptions(serverID, true)
}

func (m *Manager) resolveServerAddonContextWithOptions(serverID string, createAddonDir bool) (*domain.Server, string, AddonType, string, []string, error) {
	m.adapterMu.RLock()
	if m.adapterServer == nil {
		m.adapterMu.RUnlock()
		return nil, "", "", "", nil, fmt.Errorf("server context not configured")
	}
	if serverID != m.adapterServer.ID {
		m.adapterMu.RUnlock()
		return nil, "", "", "", nil, fmt.Errorf("server context mismatch")
	}
	srvCopy := *m.adapterServer
	srv := &srvCopy
	root := m.adapterRoot
	m.adapterMu.RUnlock()
	addonType, relativePath, loaders, ok := addonScopeForLoader(strings.ToLower(srv.Loader))
	if !ok {
		return nil, "", "", "", nil, fmt.Errorf("addon management is only supported for paper, fabric, forge and neoforge servers")
	}
	addonDir := filepath.Join(root, relativePath)
	if createAddonDir {
		if err := os.MkdirAll(addonDir, 0755); err != nil {
			return nil, "", "", "", nil, fmt.Errorf("failed to create addon directory: %w", err)
		}
	}
	return srv, root, addonType, addonDir, loaders, nil
}

// SupportsLoader reports whether addon management supports the given server loader.
func SupportsLoader(loader string) bool {
	_, _, _, ok := addonScopeForLoader(strings.ToLower(strings.TrimSpace(loader)))
	return ok
}

func addonScopeForLoader(loader string) (AddonType, string, []string, bool) {
	switch loader {
	case "paper":
		return AddonTypePlugin, "plugins", []string{"paper", "spigot", "bukkit", "purpur", "minecraft"}, true
	case "fabric":
		return AddonTypeMod, "mods", []string{"fabric"}, true
	case "forge":
		return AddonTypeMod, "mods", []string{"forge"}, true
	case "neoforge":
		return AddonTypeMod, "mods", []string{"neoforge"}, true
	default:
		return "", "", nil, false
	}
}

func trimJarSuffix(name string) string {
	name = strings.TrimSuffix(name, ".disabled")
	if strings.HasSuffix(strings.ToLower(name), ".jar") {
		return name[:len(name)-4]
	}
	return name
}

func isAddonJarFile(name string) bool {
	lower := strings.ToLower(name)
	return strings.HasSuffix(lower, ".jar") ||
		strings.HasSuffix(lower, ".jar.disabled")
}

func isAddonDisabledFile(name string) bool {
	return strings.HasSuffix(strings.ToLower(name), ".jar.disabled")
}

func normalizeAddonFileName(addonID string) string {
	base := filepath.Base(addonID)
	lower := strings.ToLower(base)
	if strings.HasSuffix(lower, ".jar") || strings.HasSuffix(lower, ".jar.disabled") {
		return base
	}
	return base + ".jar"
}

func safeAddonFileName(raw string) (string, error) {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" || trimmed == "." || trimmed == ".." || strings.ContainsAny(trimmed, "/\\") {
		return "", fmt.Errorf("invalid addon filename %q", raw)
	}
	base := normalizeAddonFileName(trimmed)
	if base == "." || base == ".." || base == ".jar" || filepath.Base(base) != base {
		return "", fmt.Errorf("invalid addon filename %q", raw)
	}
	return base, nil
}

func computeJarMetadata(path string) (sha1Hash string, sha512Hash string, fingerprint uint32, err error) {
	content, err := os.ReadFile(path)
	if err != nil {
		return "", "", 0, err
	}
	// Modrinth requires SHA-1 content identifiers for version-file lookup and
	// update; this digest is not used for authentication, signatures, or trust.
	h1 := sha1.Sum(content)
	h512 := sha512.Sum512(content)
	return hex.EncodeToString(h1[:]), hex.EncodeToString(h512[:]), curseForgeFingerprint(content), nil
}
