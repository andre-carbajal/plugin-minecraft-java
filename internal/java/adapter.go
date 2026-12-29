// Package java implements the default Minecraft Java adapter outside the daemon.
package java

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"sync"

	"github.com/andre-carbajal/go-mcstatus"
	sdk "github.com/andre-carbajal/naviserver-plugin-sdk"
	"github.com/andre-carbajal/naviserver-plugin-sdk/properties"
	"github.com/andre-carbajal/plugin-minecraft-java/internal/addons"
	"github.com/andre-carbajal/plugin-minecraft-java/internal/domain"
	"github.com/andre-carbajal/plugin-minecraft-java/internal/iconassets"
	"github.com/andre-carbajal/plugin-minecraft-java/internal/jvm"
	"github.com/andre-carbajal/plugin-minecraft-java/internal/loader"
	"github.com/andre-carbajal/plugin-minecraft-java/internal/runner/strategy"
	"github.com/andre-carbajal/plugin-minecraft-java/internal/server"
)

var PluginVersion = "1.0.0"

const ID = "minecraft-java"

func Manifest() sdk.Manifest {
	return sdk.Manifest{
		SchemaVersion: sdk.SchemaVersion, ID: ID, Name: "Minecraft Java", Version: PluginVersion,
		NaviServerRange: ">=0.0.0", ProtocolMajor: sdk.ProtocolMajor, EntryPoint: entryPoint(),
		Icon:                "assets/" + iconassets.Java,
		PluginConfiguration: &sdk.Schema{Type: "object", Properties: map[string]sdk.Schema{"curseforgeKey": {Type: "string", Title: "CurseForge API key", Description: "Used to search and download CurseForge add-ons.", Secret: true}}},
		UI:                  []sdk.UIContribution{{ID: "create-java", Title: "Minecraft Java", Scope: "create", TypeID: ID, Path: "create.html", Resources: iconassets.JavaLoaderResourcePaths(), Operations: []string{"create.options"}}},
		Operations:          []sdk.OperationDescriptor{{Method: "create.options", Scope: "create", Permission: "admin"}},
		Platforms:           []sdk.Platform{{OS: "linux", Arch: "amd64"}, {OS: "linux", Arch: "arm64"}, {OS: "windows", Arch: "amd64"}, {OS: "windows", Arch: "arm64"}, {OS: "darwin", Arch: "amd64"}, {OS: "darwin", Arch: "arm64"}},
		Types: []sdk.ServerType{{
			ID: ID, Name: "Minecraft Java", IconFile: "server-icon.png", Capabilities: sdk.Capabilities{Console: true, Files: true, Backups: true, Players: true, Addons: true, Tunnels: true},
			PortAllocations: []sdk.PortAllocation{{Name: "game", Protocol: "tcp", ConfigKey: "port", Primary: true}},
			Configuration:   sdk.Schema{Type: "object", Properties: map[string]sdk.Schema{"loader": {Type: "string", Default: "vanilla", Enum: []any{"vanilla", "paper", "fabric", "forge", "neoforge", "calcite"}}, "version": {Type: "string"}, "port": {Type: "integer", Default: 25565}, "ram": {Type: "integer", Default: 2048}, "javaVersion": {Type: "integer"}, "customArgs": {Type: "string"}, "buildVersion": {Type: "string"}, "loaderVersion": {Type: "string"}, "installerVersion": {Type: "string"}, "includeSnapshots": {Type: "boolean"}, "includeUnstable": {Type: "boolean"}}},
		}},
	}
}
func ConsentRequirements() []sdk.ConsentRequirement {
	return []sdk.ConsentRequirement{{ID: "minecraft-eula", Title: "Minecraft EULA", URL: "https://www.minecraft.net/en-us/eula", Version: "current"}}
}
func consent(c sdk.ServerContext) bool {
	return sdk.HasAllConsents(c.Consent, ConsentRequirements())
}

func reportProgress(ctx context.Context, c sdk.ServerContext, percent float64, message string) {
	sdk.ReportServerProgress(ctx, c, percent, message)
}

type javaConfig struct {
	Loader      string
	Version     string
	Port        int
	RAM         int
	JavaVersion int
	CustomArgs  string
}

func parseJavaConfig(c sdk.ServerContext) javaConfig {
	cfg := javaConfig{
		Loader:      sdk.ConfigString(c.Configuration, "loader", "vanilla"),
		Version:     sdk.ConfigString(c.Configuration, "version", c.Version),
		Port:        sdk.ConfigInt(c.Configuration, "port", c.Port),
		RAM:         sdk.ConfigInt(c.Configuration, "ram", 2048),
		JavaVersion: sdk.ConfigInt(c.Configuration, "javaVersion", 0),
		CustomArgs:  sdk.ConfigString(c.Configuration, "customArgs", ""),
	}
	if cfg.Port == 0 {
		cfg.Port = 25565
	}
	if cfg.RAM == 0 {
		cfg.RAM = 2048
	}
	return cfg
}

func options(c sdk.ServerContext, cfg javaConfig) loader.LoaderOptions {
	snaps := sdk.ConfigBool(c.Configuration, "includeSnapshots", false)
	unstable := sdk.ConfigBool(c.Configuration, "includeUnstable", false)
	return loader.LoaderOptions{
		MCVersion:        cfg.Version,
		IncludeSnapshots: snaps,
		IncludeUnstable:  unstable,
		BuildVersion:     sdk.ConfigString(c.Configuration, "buildVersion", ""),
		LoaderVersion:    sdk.ConfigString(c.Configuration, "loaderVersion", ""),
		InstallerVersion: sdk.ConfigString(c.Configuration, "installerVersion", ""),
	}
}

func validate(c sdk.ServerContext, cfg javaConfig) error {
	for _, key := range []string{"port", "ram", "javaVersion"} {
		if v, ok := c.Configuration[key]; ok {
			switch n := v.(type) {
			case float64:
				if n != float64(int(n)) {
					return fmt.Errorf("%s must be integer", key)
				}
			case int:
			default:
				return fmt.Errorf("%s must be integer", key)
			}
		}
	}

	if cfg.Port < 1 || cfg.Port > 65535 {
		return errors.New("port must be between 1 and 65535")
	}
	if cfg.RAM < 512 {
		return errors.New("RAM must be at least 512 MB")
	}
	if cfg.JavaVersion != 0 && !jvm.IsSupportedJavaVersion(cfg.JavaVersion) {
		return errors.New("unsupported Java version")
	}
	_, err := loader.GetLoader(cfg.Loader)
	return err
}
func eula(dir string) bool {
	b, err := os.ReadFile(filepath.Join(dir, "eula.txt"))
	if err != nil {
		return false
	}
	accepted := false
	for line := range strings.SplitSeq(string(b), "\n") {
		line = strings.TrimSpace(line)
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		key, value, ok := strings.Cut(line, "=")
		if ok && strings.TrimSpace(key) == "eula" {
			accepted = strings.EqualFold(strings.TrimSpace(value), "true")
		}
	}
	return accepted
}

func stageEULA(dir string, update bool) error {
	path := filepath.Join(dir, "eula.txt")
	if !update {
		return os.WriteFile(path, []byte("eula=true\n"), 0600)
	}
	if _, err := os.Stat(path); err == nil {
		return nil
	} else if !os.IsNotExist(err) {
		return err
	}
	return os.WriteFile(path, []byte("eula=false\n"), 0600)
}

func stageCalciteProperties(dir string, update bool) error {
	if update {
		return nil
	}
	path := filepath.Join(dir, "calcite.properties")
	props, err := properties.ParseFile(path)
	if err != nil {
		return err
	}
	updates := map[string]string{}
	for key, value := range map[string]string{
		"hot-restart": "false",
		"crash-guard": "false",
		"auto-update": "off",
	} {
		if _, ok := props.Get(key); !ok {
			updates[key] = value
		}
	}
	if len(updates) == 0 {
		return nil
	}
	props.SetMany(updates)
	return props.WriteAtomic(path)
}

func ensureJava(ctx context.Context, c sdk.ServerContext, cfg javaConfig) (string, error) {
	if cfg.Loader == "calcite" {
		return "", nil
	}
	if c.RuntimesPath == "" {
		return "", errors.New("runtimesPath is required")
	}
	m := jvm.NewManager(c.RuntimesPath)
	m.Context = ctx
	return m.EnsureJava(jvm.ResolveJavaVersion(cfg.Version, cfg.JavaVersion))
}
func Handle(ctx context.Context, method string, raw json.RawMessage) (any, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if method == "restore.prepare" {
		var restore sdk.RestoreContext
		if err := json.Unmarshal(raw, &restore); err != nil {
			return nil, err
		}
		return prepareRestore(restore)
	}
	if method == "handshake" {
		return Manifest(), nil
	}
	if method == "reconcile" {
		return map[string]bool{"ack": true}, nil
	}
	if method == "consent.requirements" {
		return ConsentRequirements(), nil
	}
	if method == "create.options" {
		var request struct {
			TypeID string `json:"typeId"`
			Params struct {
				Loader           string `json:"loader"`
				Version          string `json:"version"`
				IncludeSnapshots bool   `json:"includeSnapshots"`
				IncludeUnstable  bool   `json:"includeUnstable"`
			} `json:"params"`
		}
		if err := json.Unmarshal(raw, &request); err != nil {
			return nil, err
		}
		if request.TypeID != ID {
			return nil, errors.New("invalid creation type")
		}
		if request.Params.Loader == "" {
			request.Params.Loader = "vanilla"
		}
		metadata, err := loader.GetLoaderMetadata(request.Params.Loader, loader.LoaderOptions{Context: ctx, MCVersion: request.Params.Version, IncludeSnapshots: request.Params.IncludeSnapshots, IncludeUnstable: request.Params.IncludeUnstable})
		if err != nil {
			return nil, err
		}
		if (request.Params.Loader == "paper" || request.Params.Loader == "calcite") && len(metadata.BuildVersions) == 0 {
			return nil, errors.New("provider returned no compatible builds")
		}
		if request.Params.Loader != "vanilla" && request.Params.Loader != "paper" && request.Params.Loader != "calcite" && len(metadata.LoaderVersions) == 0 {
			return nil, errors.New("provider returned no compatible loader versions")
		}
		return map[string]any{"loaders": loader.GetAvailableLoaders(), "metadata": metadata}, nil
	}
	if method == "provider.loaders" {
		return loader.GetAvailableLoaders(), nil
	}
	var c sdk.ServerContext
	if err := json.Unmarshal(raw, &c); err != nil {
		return nil, err
	}
	cfg := parseJavaConfig(c)
	c.Version = cfg.Version
	c.Port = cfg.Port
	if strings.HasPrefix(method, "addons.") {
		return handleAddons(ctx, method, c, cfg, raw)
	}
	switch method {
	case "server.capabilities":
		caps := Manifest().Types[0].Capabilities
		caps.Addons = addons.SupportsLoader(cfg.Loader)
		return map[string]any{"capabilities": caps}, nil
	case sdk.MethodTunnelDescribe:
		return sdk.TunnelDescriptor{
			Supported:     true,
			Protocol:      "tcp",
			LocalPort:     cfg.Port,
			ProviderHints: map[string]string{"playit.tunnelType": "minecraft-java"},
		}, nil
	case sdk.MethodTunnelSync:
		return sdk.TunnelSyncResult{Handled: false}, nil
	case "settings.get":
		return server.ReadAdapterSettings(&domain.Server{ID: c.ServerID, Name: sdk.ConfigString(c.Configuration, "name", c.ServerID), RAM: cfg.RAM, CustomArgs: cfg.CustomArgs, Loader: cfg.Loader, Version: cfg.Version, JavaVersion: cfg.JavaVersion}, c.Directory)
	case "settings.apply":
		if c.Status != "STOPPED" {
			return nil, errors.New("server must be stopped to update settings")
		}
		var params struct {
			Request server.ServerSettings `json:"request"`
		}
		if err := json.Unmarshal(raw, &params); err != nil {
			return nil, err
		}
		return nil, server.ApplyAdapterSettings(c.Directory, params.Request)
	case "configuration.apply":
		if err := applyProperties(c, cfg); err != nil {
			return nil, err
		}
		return c.Configuration, nil
	case "configuration.validate":
		if err := validate(c, cfg); err != nil {
			return nil, err
		}
		conf := c.Configuration
		if conf == nil {
			conf = map[string]any{}
		}
		conf["loader"] = cfg.Loader
		conf["version"] = cfg.Version
		conf["port"] = cfg.Port
		conf["ram"] = cfg.RAM
		return conf, nil
	case "provider.versions":
		opt := options(c, cfg)
		opt.Context = ctx
		return loader.GetLoaderVersions(cfg.Loader, opt)
	case "provider.metadata":
		opt := options(c, cfg)
		opt.Context = ctx
		return loader.GetLoaderMetadata(cfg.Loader, opt)
	case "execution.plan":
		if err := validate(c, cfg); err != nil {
			return nil, err
		}
		if !eula(c.Directory) {
			if consent(c) {
				if err := stageEULA(c.Directory, false); err != nil {
					return nil, err
				}
			} else {
				return nil, errors.New("Minecraft EULA must be accepted in eula.txt before launch")
			}
		}
		javaPath, err := ensureJava(ctx, c, cfg)
		if err != nil {
			return nil, err
		}
		cmd, err := strategy.GetRunner(cfg.Loader).BuildCommand(javaPath, c.Directory, cfg.RAM, cfg.CustomArgs)
		if err != nil {
			return nil, err
		}
		if err := applyProperties(c, cfg); err != nil {
			return nil, err
		}
		return sdk.ExecutionPlan{Executable: cmd.Path, Args: cmd.Args[1:], Directory: c.Directory, Endpoints: []sdk.Endpoint{{Name: "game", Protocol: "tcp", Port: cfg.Port}}, Stop: sdk.StopPlan{Command: "stop", TimeoutSeconds: 30}, ReadyPattern: `Done \(`}, nil
	case "provision.install", "provision.update":
		if err := validate(c, cfg); err != nil {
			return nil, err
		}
		if !consent(c) {
			return nil, errors.New("Minecraft EULA consent receipt required before download")
		}
		if cfg.Version == "" {
			return nil, errors.New("Minecraft version is required")
		}
		parent := filepath.Dir(c.Directory)
		if err := os.MkdirAll(parent, 0700); err != nil {
			return nil, err
		}
		stage, err := os.MkdirTemp(parent, ".java-stage-")
		if err != nil {
			return nil, err
		}
		defer os.RemoveAll(stage)
		update := method == "provision.update"
		progress := func(percent float64, message string) {
			if update {
				percent = 25 + percent*0.6
			}
			reportProgress(ctx, c, percent, message)
		}
		progress(5, "Preparing installation")
		if update {
			if err = copyExisting(ctx, c.Directory, stage); err != nil {
				return nil, err
			}
			progress(20, "Copying existing server data")
		} else {
			if entries, e := os.ReadDir(c.Directory); e == nil && len(entries) > 0 {
				return nil, errors.New("install directory must be empty; use import")
			} else if e != nil && !os.IsNotExist(e) {
				return nil, e
			}
		}
		javaPath, err := ensureJava(ctx, c, cfg)
		if err != nil {
			return nil, err
		}
		if cfg.Loader == "calcite" {
			progress(35, "Preparing runtime")
		} else {
			progress(35, "Preparing Java runtime")
		}
		l, err := loader.GetLoaderContext(ctx, cfg.Loader)
		if err != nil {
			return nil, err
		}
		opt := options(c, cfg)
		opt.Context = ctx
		opt.JavaPath = javaPath
		if _, err = l.Load(opt, stage, nil); err != nil {
			return nil, err
		}
		progress(80, "Downloading game files")
		if err = ctx.Err(); err != nil {
			return nil, err
		}
		if err = stageEULA(stage, update); err != nil {
			return nil, err
		}
		if cfg.Loader == "calcite" {
			if err = stageCalciteProperties(stage, update); err != nil {
				return nil, err
			}
		}
		if update {
			progress(95, "Applying version update")
			if err = sdk.SwapDirectory(c.Directory, stage); err != nil {
				return nil, err
			}
		} else {
			if err = os.Remove(c.Directory); err != nil && !os.IsNotExist(err) {
				return nil, err
			}
			if err = os.Rename(stage, c.Directory); err != nil {
				return nil, err
			}
			if err = applyProperties(c, cfg); err != nil {
				return nil, err
			}
		}
		progress(100, "Installation complete")
		return sdk.ProvisionResult{Version: cfg.Version, Configuration: c.Configuration}, nil
	case "provision.import":
		reportProgress(ctx, c, 10, "Validating existing installation")
		if _, err := strategy.GetRunner(cfg.Loader).BuildCommand("java", c.Directory, cfg.RAM, cfg.CustomArgs); err != nil {
			return nil, err
		}
		conf := c.Configuration
		if conf == nil {
			conf = map[string]any{}
		}
		conf["loader"] = cfg.Loader
		conf["version"] = cfg.Version
		conf["ram"] = cfg.RAM
		conf["javaVersion"] = cfg.JavaVersion
		conf["customArgs"] = cfg.CustomArgs
		if props, e := properties.ParseFile(filepath.Join(c.Directory, "server.properties")); e == nil {
			if rawPort, ok := props.Get("server-port"); ok {
				port, e := strconv.Atoi(strings.TrimSpace(rawPort))
				if e != nil || port < 1 || port > 65535 {
					return nil, errors.New("invalid imported server-port")
				}
				conf["port"] = port
			}
		}
		reportProgress(ctx, c, 100, "Import complete")
		return sdk.ProvisionResult{Version: cfg.Version, Configuration: conf}, nil
	case "backup.policy":
		return sdk.BackupPolicy{Includes: []string{"."}, Excludes: []string{"logs", "crash-reports", ".naviserver"}}, nil
	case sdk.MethodPrepareOnlineBackup:
		return sdk.OnlineBackupHookResult{
			Handled:          true,
			Commands:         []string{"save-off", "save-all flush"},
			WaitMilliseconds: 1500,
		}, nil
	case sdk.MethodFinalizeOnlineBackup:
		return sdk.OnlineBackupHookResult{
			Handled:  true,
			Commands: []string{"save-on"},
		}, nil
	case "metrics", "players":
		server, err := mcstatus.NewJavaServer(fmt.Sprintf("127.0.0.1:%d", c.Port))
		if err != nil {
			return nil, err
		}
		status, err := server.Status()
		if err != nil {
			return nil, err
		}
		s, ok := status.(*mcstatus.JavaStatusResponse)
		if !ok {
			return nil, errors.New("unexpected Java status response")
		}
		players := []sdk.Player{}
		for _, p := range s.Players.Sample {
			players = append(players, sdk.Player{Name: p.Name, ID: p.ID})
		}
		return sdk.Metrics{Players: &sdk.PlayerStats{Online: s.Players.Online, Max: s.Players.Max, Players: players}}, nil
	default:
		return nil, fmt.Errorf("unsupported method %q on %s/%s", method, runtime.GOOS, runtime.GOARCH)
	}
}

func copyExisting(ctx context.Context, src, dst string) error {
	return sdk.CopyDir(ctx, src, dst, sdk.CopyDirOptions{
		SymlinkErr: errors.New("symlink installation updates are unsupported"),
	})
}

var (
	addonManagersMu sync.Mutex
	addonManagers   = map[string]*addons.Manager{}
)

func getAddonManager(c sdk.ServerContext, cfg javaConfig, curseForgeKey string) *addons.Manager {
	srv := &domain.Server{ID: c.ServerID, Loader: cfg.Loader, Version: cfg.Version, Status: c.Status}
	addonManagersMu.Lock()
	defer addonManagersMu.Unlock()
	if mgr, ok := addonManagers[c.ServerID]; ok {
		mgr.UpdateAdapterContext(srv, c.Directory, curseForgeKey)
		return mgr
	}
	mgr := addons.NewAdapterManager(srv, c.Directory, curseForgeKey, nil)
	addonManagers[c.ServerID] = mgr
	return mgr
}

// Addon request fields live beside the standard ServerContext fields.
func handleAddons(ctx context.Context, method string, c sdk.ServerContext, cfg javaConfig, raw json.RawMessage) (any, error) {
	var p struct {
		Query               string          `json:"query"`
		Source              string          `json:"source"`
		Offset              int             `json:"offset"`
		Limit               int             `json:"limit"`
		GameVersion         string          `json:"gameVersion"`
		Categories          []string        `json:"categories"`
		ReleaseTypes        []string        `json:"releaseTypes"`
		AddonID             string          `json:"addonId"`
		Disabled            bool            `json:"disabled"`
		IncludeDependencies bool            `json:"includeDependencies"`
		Request             json.RawMessage `json:"request"`
		Status              string          `json:"status"`
	}
	if err := json.Unmarshal(raw, &p); err != nil {
		return nil, err
	}
	curseForgeKey, _ := c.PluginConfiguration["curseforgeKey"].(string)
	mgr := getAddonManager(c, cfg, curseForgeKey)
	switch method {
	case "addons.list":
		return mgr.ListAddons(ctx, c.ServerID)
	case "addons.sync":
		return mgr.SyncAddons(ctx, c.ServerID)
	case "addons.categories":
		return mgr.ListAddonCategories(ctx, c.ServerID, p.Source)
	case "addons.search":
		return mgr.SearchAddonsWithOptions(ctx, c.ServerID, addons.SearchRequest{
			Query:        p.Query,
			Source:       p.Source,
			Offset:       p.Offset,
			Limit:        p.Limit,
			GameVersion:  p.GameVersion,
			Categories:   p.Categories,
			ReleaseTypes: p.ReleaseTypes,
		})
	case "addons.versions":
		var r addons.VersionsRequest
		if err := json.Unmarshal(p.Request, &r); err != nil {
			return nil, err
		}
		return mgr.ListAddonVersions(ctx, c.ServerID, r)
	case "addons.preview":
		var r addons.InstallPreviewRequest
		if err := json.Unmarshal(p.Request, &r); err != nil {
			return nil, err
		}
		return mgr.PreviewInstallAddon(ctx, c.ServerID, r)
	case "addons.install":
		var r addons.InstallRequest
		if err := json.Unmarshal(p.Request, &r); err != nil {
			return nil, err
		}
		return nil, mgr.InstallAddon(ctx, c.ServerID, r)
	case "addons.delete":
		return nil, mgr.DeleteAddon(c.ServerID, p.AddonID)
	case "addons.disable":
		return nil, mgr.SetAddonDisabled(c.ServerID, p.AddonID, p.Disabled)
	case "addons.update":
		return nil, mgr.UpdateAddon(ctx, c.ServerID, p.AddonID, p.IncludeDependencies)
	case "addons.update-all":
		return mgr.UpdateAllAddons(ctx, c.ServerID, p.IncludeDependencies)
	case "addons.update-server-version":
		return mgr.UpdateAddonsForServerVersion(ctx, c.ServerID, p.IncludeDependencies)
	default:
		return nil, fmt.Errorf("unsupported addon operation %q", method)
	}
}
func applyProperties(c sdk.ServerContext, cfg javaConfig) error {
	if err := validate(c, cfg); err != nil {
		return err
	}
	path := filepath.Join(c.Directory, "server.properties")
	props, err := properties.ParseFile(path)
	if err != nil {
		return err
	}
	updates := map[string]string{
		"server-port": strconv.Itoa(cfg.Port),
	}
	if _, ok := props.Get("white-list"); !ok {
		updates["white-list"] = "false"
	}
	if _, ok := props.Get("enforce-whitelist"); !ok {
		updates["enforce-whitelist"] = "false"
	}
	props.SetMany(updates)
	return props.WriteAtomic(path)
}

func entryPoint() string {
	return sdk.EntryPoint("minecraft-java")
}

func prepareRestore(r sdk.RestoreContext) (sdk.ProvisionResult, error) {
	return sdk.PrepareRestore(r, func(r sdk.RestoreContext) (sdk.ProvisionResult, error) {
		config := map[string]any{}
		maps.Copy(config, r.Configuration)
		targetPort := r.Port
		if targetPort == 0 && r.TargetConfiguration != nil {
			if v, ok := r.TargetConfiguration["port"]; ok {
				switch n := v.(type) {
				case float64:
					if n != float64(int(n)) {
						return sdk.ProvisionResult{}, errors.New("invalid restore target port")
					}
					targetPort = int(n)
				case int:
					targetPort = n
				default:
					return sdk.ProvisionResult{}, errors.New("invalid restore target port")
				}
			}
		}
		if targetPort < 1 || targetPort > 65535 {
			return sdk.ProvisionResult{}, errors.New("restore target port must be between 1 and 65535")
		}
		config["port"] = targetPort
		if r.Version != "" {
			config["version"] = r.Version
		}
		c := r.ServerContext
		c.Configuration = config
		c.Port = targetPort
		cfg := parseJavaConfig(c)
		if err := validate(c, cfg); err != nil {
			return sdk.ProvisionResult{}, err
		}
		if _, err := strategy.GetRunner(cfg.Loader).BuildCommand("java", c.Directory, cfg.RAM, cfg.CustomArgs); err != nil {
			return sdk.ProvisionResult{}, fmt.Errorf("restored Java runtime incomplete: %w", err)
		}
		if err := applyProperties(c, cfg); err != nil {
			return sdk.ProvisionResult{}, err
		}
		config["loader"] = cfg.Loader
		config["version"] = cfg.Version
		config["ram"] = cfg.RAM
		config["javaVersion"] = cfg.JavaVersion
		config["customArgs"] = cfg.CustomArgs
		return sdk.ProvisionResult{Version: cfg.Version, Configuration: config}, nil
	})
}
