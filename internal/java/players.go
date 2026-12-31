package java

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/netip"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	sdk "github.com/andre-carbajal/naviserver-plugin-sdk"
	"github.com/andre-carbajal/naviserver-plugin-sdk/properties"
)

const (
	defaultMaxPlayers    = 20
	maxCommandTargetLen  = 16
	whitelistJSONFile    = "whitelist.json"
	opsJSONFile          = "ops.json"
	bannedPlayersFile    = "banned-players.json"
	bannedIPsFile        = "banned-ips.json"
	avatarCacheTTL       = 10 * time.Minute
	avatarMaxCachedItems = 256
	avatarFetchMaxBytes  = 64 * 1024
)

var (
	playerNamePattern = regexp.MustCompile(`^[A-Za-z0-9_]{1,16}$`)
	playerUUIDPattern = regexp.MustCompile(`^[0-9a-fA-F]{8}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{12}$`)

	avatarBaseURL     = "https://api.mineatar.io/head"
	avatarHTTPClient  = &http.Client{Timeout: 1200 * time.Millisecond}
	sendPlayerCommand = defaultSendPlayerCommand

	avatarCacheMu sync.Mutex
	avatarCache   = map[string]cachedAvatar{}
)

type cachedAvatar struct {
	dataURI   string
	expiresAt time.Time
}

type operatorEntry struct {
	UUID                string `json:"uuid,omitempty"`
	Name                string `json:"name,omitempty"`
	Level               int    `json:"level,omitempty"`
	BypassesPlayerLimit bool   `json:"bypassesPlayerLimit,omitempty"`
}

type whitelistEntry struct {
	UUID string `json:"uuid,omitempty"`
	Name string `json:"name,omitempty"`
}

type bannedPlayerEntry struct {
	UUID    string `json:"uuid,omitempty"`
	Name    string `json:"name,omitempty"`
	Created string `json:"created,omitempty"`
	Source  string `json:"source,omitempty"`
	Expires string `json:"expires,omitempty"`
	Reason  string `json:"reason,omitempty"`
}

type bannedIPEntry struct {
	IP      string `json:"ip,omitempty"`
	Created string `json:"created,omitempty"`
	Source  string `json:"source,omitempty"`
	Expires string `json:"expires,omitempty"`
	Reason  string `json:"reason,omitempty"`
}

type playerStateResponse struct {
	Status           string              `json:"status"`
	Running          bool                `json:"running"`
	CanModerate      bool                `json:"canModerate"`
	OnlinePlayers    int                 `json:"onlinePlayers"`
	MaxPlayers       int                 `json:"maxPlayers"`
	WhitelistEnabled bool                `json:"whitelistEnabled"`
	Online           []sdk.Player        `json:"online"`
	Operators        []operatorEntry     `json:"operators"`
	Whitelist        []whitelistEntry    `json:"whitelist"`
	BannedPlayers    []bannedPlayerEntry `json:"bannedPlayers"`
	BannedIPs        []bannedIPEntry     `json:"bannedIps"`
	Avatars          map[string]string   `json:"avatars,omitempty"`
}

type playerOperationEnvelope struct {
	Params      json.RawMessage `json:"params"`
	Permissions struct {
		CanWriteConsole bool `json:"canWriteConsole"`
	} `json:"permissions"`
}

func playersUIContribution() sdk.UIContribution {
	return sdk.UIContribution{
		ID:                   "players",
		Title:                "Players",
		Titles:               map[string]string{"en": "Players", "es": "Jugadores"},
		Scope:                "server",
		TypeID:               ID,
		Path:                 "players.html",
		Placement:            "after:console",
		Icon:                 "users",
		RequiresCapabilities: []string{"players"},
		Operations: []string{
			"players.state",
			"players.whitelist.toggle",
			"players.whitelist.add",
			"players.whitelist.remove",
			"players.command",
			"players.pardon",
			"players.delete-data",
		},
	}
}

func playersOperationDescriptors() []sdk.OperationDescriptor {
	return []sdk.OperationDescriptor{
		{Method: "players.state", Scope: "server", Permission: "console"},
		{Method: "players.whitelist.toggle", Scope: "server", Permission: "console"},
		{Method: "players.whitelist.add", Scope: "server", Permission: "console"},
		{Method: "players.whitelist.remove", Scope: "server", Permission: "console"},
		{Method: "players.command", Scope: "server", Permission: "console"},
		{Method: "players.pardon", Scope: "server", Permission: "console"},
		{Method: "players.delete-data", Scope: "server", Permission: "console"},
	}
}

func handlePlayerMethod(ctx context.Context, method string, c sdk.ServerContext, cfg javaConfig, raw json.RawMessage) (any, error) {
	if c.Directory == "" {
		return nil, errors.New("server directory is required")
	}
	var env playerOperationEnvelope
	if len(raw) > 0 {
		if err := json.Unmarshal(raw, &env); err != nil {
			return nil, errors.New("invalid player operation payload")
		}
	}
	if method == "players.state" {
		return readPlayerState(ctx, c, cfg, env.Permissions.CanWriteConsole)
	}
	if !env.Permissions.CanWriteConsole {
		return nil, errors.New("console write permission required")
	}

	switch method {
	case "players.whitelist.toggle":
		return handleWhitelistToggle(ctx, c, env.Params)
	case "players.whitelist.add":
		return handleWhitelistAdd(ctx, c, env.Params)
	case "players.whitelist.remove":
		return handleWhitelistRemove(ctx, c, env.Params)
	case "players.command":
		return handlePlayerCommand(ctx, c, env.Params)
	case "players.pardon":
		return handlePlayerPardon(ctx, c, env.Params)
	case "players.delete-data":
		return handleDeletePlayerData(c, env.Params)
	default:
		return nil, fmt.Errorf("unsupported player method %q", method)
	}
}

func readPlayerState(ctx context.Context, c sdk.ServerContext, cfg javaConfig, canModerate bool) (playerStateResponse, error) {
	props := readServerProperties(c.Directory)
	maxPlayers := defaultMaxPlayers
	if rawMax, ok := props.Get("max-players"); ok {
		if parsed, err := strconv.Atoi(strings.TrimSpace(rawMax)); err == nil && parsed > 0 {
			maxPlayers = parsed
		}
	}
	whitelistEnabled := false
	if rawWL, ok := props.Get("white-list"); ok {
		whitelistEnabled = strings.EqualFold(strings.TrimSpace(rawWL), "true")
	}

	online := []sdk.Player{}
	onlineCount := 0
	running := strings.EqualFold(strings.TrimSpace(c.Status), "RUNNING")
	if running {
		if metrics, err := handleStatusMetrics(ctx, cfg.Port); err == nil && metrics.Players != nil {
			onlineCount = metrics.Players.Online
			if metrics.Players.Max > 0 {
				maxPlayers = metrics.Players.Max
			}
			if len(metrics.Players.Players) > 0 {
				online = metrics.Players.Players
			}
		}
	}

	operators := readJSONSlice[operatorEntry](filepath.Join(c.Directory, opsJSONFile))
	whitelist := readJSONSlice[whitelistEntry](filepath.Join(c.Directory, whitelistJSONFile))
	bannedPlayers := readJSONSlice[bannedPlayerEntry](filepath.Join(c.Directory, bannedPlayersFile))
	bannedIPs := readJSONSlice[bannedIPEntry](filepath.Join(c.Directory, bannedIPsFile))

	avatars := resolvePlayerAvatars(ctx, online, operators, whitelist)

	return playerStateResponse{
		Status:           c.Status,
		Running:          running,
		CanModerate:      canModerate,
		OnlinePlayers:    onlineCount,
		MaxPlayers:       maxPlayers,
		WhitelistEnabled: whitelistEnabled,
		Online:           online,
		Operators:        operators,
		Whitelist:        whitelist,
		BannedPlayers:    bannedPlayers,
		BannedIPs:        bannedIPs,
		Avatars:          avatars,
	}, nil
}

func readServerProperties(dir string) *properties.File {
	props, err := properties.ParseFile(filepath.Join(dir, serverPropertiesFile))
	if err != nil || props == nil {
		return &properties.File{}
	}
	return props
}

func readJSONSlice[T any](path string) []T {
	raw, err := os.ReadFile(path)
	if err != nil {
		return []T{}
	}
	var out []T
	if err := json.Unmarshal(raw, &out); err != nil || out == nil {
		return []T{}
	}
	return out
}

func resolvePlayerAvatars(ctx context.Context, online []sdk.Player, ops []operatorEntry, wl []whitelistEntry) map[string]string {
	keys := make([]string, 0, len(online)+len(ops)+len(wl))
	seen := map[string]struct{}{}
	addKey := func(uuid, name string) {
		key := strings.TrimSpace(uuid)
		if key == "" {
			key = strings.TrimSpace(name)
		}
		if key == "" {
			return
		}
		norm := strings.ToLower(key)
		if _, ok := seen[norm]; ok {
			return
		}
		seen[norm] = struct{}{}
		keys = append(keys, key)
	}
	for _, p := range online {
		addKey(p.ID, p.Name)
	}
	for _, op := range ops {
		addKey(op.UUID, op.Name)
	}
	for _, entry := range wl {
		addKey(entry.UUID, entry.Name)
	}
	if len(keys) == 0 {
		return nil
	}

	// Keep avatar lookups bounded so a slow upstream never stalls player list rendering.
	fetchCtx, cancel := context.WithTimeout(ctx, 1200*time.Millisecond)
	defer cancel()

	result := make(map[string]string, len(keys))
	var mu sync.Mutex
	var wg sync.WaitGroup
	sem := make(chan struct{}, 6)
	for _, key := range keys {
		norm := strings.ToLower(key)
		if uri, ok := getCachedAvatar(norm); ok {
			if uri != "" {
				result[norm] = uri
			}
			continue
		}
		wg.Add(1)
		go func(rawKey, normKey string) {
			defer wg.Done()
			select {
			case sem <- struct{}{}:
				defer func() { <-sem }()
			case <-fetchCtx.Done():
				return
			}
			uri := fetchAvatarDataURI(fetchCtx, rawKey)
			if uri != "" {
				setCachedAvatar(normKey, uri)
				mu.Lock()
				result[normKey] = uri
				mu.Unlock()
			}
		}(key, norm)
	}
	wg.Wait()
	if len(result) == 0 {
		return nil
	}
	return result
}

func getCachedAvatar(key string) (string, bool) {
	now := time.Now()
	avatarCacheMu.Lock()
	defer avatarCacheMu.Unlock()
	entry, ok := avatarCache[key]
	if !ok || now.After(entry.expiresAt) {
		delete(avatarCache, key)
		return "", false
	}
	return entry.dataURI, true
}

func setCachedAvatar(key, dataURI string) {
	now := time.Now()
	avatarCacheMu.Lock()
	defer avatarCacheMu.Unlock()
	if len(avatarCache) >= avatarMaxCachedItems {
		for k, entry := range avatarCache {
			if now.After(entry.expiresAt) {
				delete(avatarCache, k)
			}
		}
		if len(avatarCache) >= avatarMaxCachedItems {
			clear(avatarCache)
		}
	}
	avatarCache[key] = cachedAvatar{dataURI: dataURI, expiresAt: now.Add(avatarCacheTTL)}
}

func fetchAvatarDataURI(ctx context.Context, key string) string {
	target := strings.TrimRight(avatarBaseURL, "/") + "/" + url.PathEscape(key) + "?scale=8&overlay=true"
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, target, nil)
	if err != nil {
		return ""
	}
	resp, err := avatarHTTPClient.Do(req)
	if err != nil {
		return ""
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode != http.StatusOK {
		return ""
	}
	contentType := strings.ToLower(strings.TrimSpace(strings.Split(resp.Header.Get("Content-Type"), ";")[0]))
	if contentType != "image/png" && contentType != "image/webp" && contentType != "image/jpeg" {
		return ""
	}
	data, err := io.ReadAll(io.LimitReader(resp.Body, avatarFetchMaxBytes+1))
	if err != nil || len(data) == 0 || len(data) > avatarFetchMaxBytes {
		return ""
	}
	return "data:" + contentType + ";base64," + base64.StdEncoding.EncodeToString(data)
}

func defaultSendPlayerCommand(ctx context.Context, serverID, command string) error {
	return sdk.CallCore(ctx, "core.server.command", map[string]string{
		"serverId": serverID,
		"command":  command,
	}, nil)
}

func handleWhitelistToggle(ctx context.Context, c sdk.ServerContext, rawParams json.RawMessage) (map[string]any, error) {
	var params struct {
		Enabled bool `json:"enabled"`
	}
	if err := json.Unmarshal(rawParams, &params); err != nil {
		return nil, errors.New("invalid whitelist toggle params")
	}

	propsPath := filepath.Join(c.Directory, serverPropertiesFile)
	props, err := properties.ParseFile(propsPath)
	if err != nil {
		return nil, err
	}
	props.Set("white-list", strconv.FormatBool(params.Enabled))
	if err := props.WriteAtomic(propsPath); err != nil {
		return nil, err
	}

	if strings.EqualFold(strings.TrimSpace(c.Status), "RUNNING") {
		cmd := "whitelist off"
		if params.Enabled {
			cmd = "whitelist on"
		}
		if err := sendPlayerCommand(ctx, c.ServerID, cmd); err != nil {
			return nil, err
		}
	}
	return map[string]any{"whitelistEnabled": params.Enabled}, nil
}

func handleWhitelistAdd(ctx context.Context, c sdk.ServerContext, rawParams json.RawMessage) (map[string]any, error) {
	var params struct {
		Name string `json:"name"`
	}
	if err := json.Unmarshal(rawParams, &params); err != nil {
		return nil, errors.New("invalid whitelist params")
	}
	name := strings.TrimSpace(params.Name)
	if !validPlayerName(name) {
		return nil, errors.New("invalid Minecraft username")
	}
	if !strings.EqualFold(strings.TrimSpace(c.Status), "RUNNING") {
		return nil, errors.New("server must be running to add players to the whitelist")
	}
	if err := sendPlayerCommand(ctx, c.ServerID, "whitelist add "+name); err != nil {
		return nil, err
	}
	return map[string]any{"added": name}, nil
}

func handleWhitelistRemove(ctx context.Context, c sdk.ServerContext, rawParams json.RawMessage) (map[string]any, error) {
	var params struct {
		Name string `json:"name"`
		UUID string `json:"uuid"`
	}
	if err := json.Unmarshal(rawParams, &params); err != nil {
		return nil, errors.New("invalid whitelist remove params")
	}
	name := strings.TrimSpace(params.Name)
	uuid := strings.TrimSpace(params.UUID)
	if name == "" && uuid == "" {
		return nil, errors.New("player name or uuid is required")
	}
	if name != "" && !validPlayerName(name) {
		return nil, errors.New("invalid Minecraft username")
	}
	if uuid != "" && !validPlayerUUID(uuid) {
		return nil, errors.New("invalid player UUID")
	}

	if strings.EqualFold(strings.TrimSpace(c.Status), "RUNNING") && name != "" {
		if err := sendPlayerCommand(ctx, c.ServerID, "whitelist remove "+name); err != nil {
			return nil, err
		}
		return map[string]any{"removed": name}, nil
	}

	whitelistPath := filepath.Join(c.Directory, whitelistJSONFile)
	entries := readJSONSlice[whitelistEntry](whitelistPath)
	filtered := slices.DeleteFunc(entries, func(entry whitelistEntry) bool {
		if uuid != "" && entry.UUID != "" {
			return strings.EqualFold(entry.UUID, uuid)
		}
		return name != "" && strings.EqualFold(entry.Name, name)
	})
	encoded, err := json.MarshalIndent(filtered, "", "  ")
	if err != nil {
		return nil, err
	}
	if err := writeFileAtomic(whitelistPath, append(encoded, '\n')); err != nil {
		return nil, err
	}
	return map[string]any{"removed": name, "whitelist": filtered}, nil
}

func handlePlayerCommand(ctx context.Context, c sdk.ServerContext, rawParams json.RawMessage) (map[string]any, error) {
	var params struct {
		Action string `json:"action"`
		Target string `json:"target"`
	}
	if err := json.Unmarshal(rawParams, &params); err != nil {
		return nil, errors.New("invalid player command params")
	}
	target := strings.TrimSpace(params.Target)
	if !validPlayerName(target) {
		return nil, errors.New("invalid Minecraft username")
	}
	if !strings.EqualFold(strings.TrimSpace(c.Status), "RUNNING") {
		return nil, errors.New("server must be running to execute player commands")
	}

	var cmd string
	switch params.Action {
	case "kick":
		cmd = "kick " + target
	case "op":
		cmd = "op " + target
	case "deop":
		cmd = "deop " + target
	case "ban":
		cmd = "ban " + target
	case "ban-ip":
		cmd = "ban-ip " + target
	case "whitelist-add":
		cmd = "whitelist add " + target
	case "whitelist-remove":
		cmd = "whitelist remove " + target
	default:
		return nil, errors.New("unsupported player action")
	}

	if err := sendPlayerCommand(ctx, c.ServerID, cmd); err != nil {
		return nil, err
	}
	return map[string]any{"executed": cmd}, nil
}

func handlePlayerPardon(ctx context.Context, c sdk.ServerContext, rawParams json.RawMessage) (map[string]any, error) {
	var params struct {
		Kind   string `json:"kind"`
		Target string `json:"target"`
	}
	if err := json.Unmarshal(rawParams, &params); err != nil {
		return nil, errors.New("invalid pardon params")
	}
	if !strings.EqualFold(strings.TrimSpace(c.Status), "RUNNING") {
		return nil, errors.New("server must be running to pardon players")
	}
	target := strings.TrimSpace(params.Target)
	var cmd string
	switch params.Kind {
	case "player":
		if !validPlayerName(target) {
			return nil, errors.New("invalid Minecraft username")
		}
		cmd = "pardon " + target
	case "ip":
		addr, err := netip.ParseAddr(target)
		if err != nil {
			return nil, errors.New("invalid IP address")
		}
		cmd = "pardon-ip " + addr.String()
	default:
		return nil, errors.New("invalid pardon target kind")
	}
	if err := sendPlayerCommand(ctx, c.ServerID, cmd); err != nil {
		return nil, err
	}
	return map[string]any{"executed": cmd}, nil
}

func handleDeletePlayerData(c sdk.ServerContext, rawParams json.RawMessage) (map[string]any, error) {
	var params struct {
		UUID string `json:"uuid"`
	}
	if err := json.Unmarshal(rawParams, &params); err != nil {
		return nil, errors.New("invalid delete player data params")
	}
	uuid := strings.TrimSpace(params.UUID)
	if !validPlayerUUID(uuid) {
		return nil, errors.New("valid player UUID is required")
	}

	playerdataDir := filepath.Join(c.Directory, "world", "playerdata")
	target := filepath.Join(playerdataDir, uuid+".dat")
	rel, err := filepath.Rel(playerdataDir, target)
	if err != nil || rel != uuid+".dat" || strings.Contains(rel, "..") {
		return nil, errors.New("invalid playerdata path")
	}
	info, err := os.Lstat(target)
	if err != nil {
		return nil, err
	}
	if info.Mode()&os.ModeSymlink != 0 || info.IsDir() {
		return nil, errors.New("refusing to delete non-regular playerdata entry")
	}
	if err := os.Remove(target); err != nil {
		return nil, err
	}
	return map[string]any{"deleted": uuid}, nil
}

func validPlayerName(name string) bool {
	return len(name) > 0 && len(name) <= maxCommandTargetLen && playerNamePattern.MatchString(name)
}

func validPlayerUUID(uuid string) bool {
	return playerUUIDPattern.MatchString(uuid)
}

func writeFileAtomic(path string, content []byte) error {
	dir := filepath.Dir(path)
	tmp, err := os.CreateTemp(dir, ".tmp-*")
	if err != nil {
		return err
	}
	tmpPath := tmp.Name()
	cleanup := true
	defer func() {
		if cleanup {
			_ = os.Remove(tmpPath)
		}
	}()
	if _, err := tmp.Write(content); err != nil {
		_ = tmp.Close()
		return err
	}
	if err := tmp.Chmod(0600); err != nil {
		_ = tmp.Close()
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	if err := os.Rename(tmpPath, path); err != nil {
		return err
	}
	cleanup = false
	return nil
}
