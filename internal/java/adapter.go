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
	"time"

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

const (
	ID                     = "minecraft-java"
	defaultLoader          = "vanilla"
	calciteLoader          = "calcite"
	serverPropertiesFile   = "server.properties"
	statusTimeout          = 5 * time.Second
	maxCachedAddonManagers = 64
)

func floatPtr(v float64) *float64 { return &v }

func Manifest() sdk.Manifest {
	return sdk.Manifest{
		SchemaVersion: sdk.SchemaVersion, ID: ID, Name: "Minecraft Java", Version: PluginVersion,
		NaviServerRange: ">=0.0.0", ProtocolMajor: sdk.ProtocolMajor, EntryPoint: entryPoint(),
		Icon:                "assets/" + iconassets.Java,
		PluginConfiguration: &sdk.Schema{Type: "object", Properties: map[string]sdk.Schema{"curseforgeKey": {Type: "string", Title: "CurseForge API key", Description: "Used to search and download CurseForge add-ons.", Secret: true}}},
		UI: append(
			[]sdk.UIContribution{{ID: "create-java", Title: "Minecraft Java", Scope: "create", TypeID: ID, Path: "create.html", Resources: iconassets.JavaLoaderResourcePaths(), Operations: []string{"create.options"}}},
			playersUIContribution(),
		),
		Operations: append(
			[]sdk.OperationDescriptor{{Method: "create.options", Scope: "create", Permission: "admin"}},
			playersOperationDescriptors()...,
		),
		Platforms: []sdk.Platform{{OS: "linux", Arch: "amd64"}, {OS: "linux", Arch: "arm64"}, {OS: "windows", Arch: "amd64"}, {OS: "windows", Arch: "arm64"}, {OS: "darwin", Arch: "amd64"}, {OS: "darwin", Arch: "arm64"}},
		Types: []sdk.ServerType{{
			ID: ID, Name: "Minecraft Java", IconFile: "server-icon.png", Capabilities: sdk.Capabilities{Console: true, Files: true, Backups: true, Players: true, Addons: true, Tunnels: true},
			PortAllocations: []sdk.PortAllocation{{Name: "game", Protocol: "tcp", ConfigKey: "port", Primary: true}},
			Configuration: sdk.Schema{Type: "object", Properties: map[string]sdk.Schema{
				"loader":               {Type: "string", Default: defaultLoader, Enum: []any{defaultLoader, "paper", "fabric", "forge", "neoforge", calciteLoader}},
				"version":              {Type: "string"},
				"port":                 {Type: "integer", Default: 25565},
				"ram":                  {Type: "integer", Title: "Memory (MiB)", Section: "performance", Default: 2048, Minimum: floatPtr(server.MinServerRAMMB), Maximum: floatPtr(server.MaxServerRAMMB), Description: "Maximum JVM heap memory allocated to the server in MiB."},
				"javaVersion":          {Type: "integer", Title: "Java Version", Section: "performance", Default: 0, Enum: []any{0, 8, 17, 21, 25}, EnumLabels: map[string]string{"0": "Automatic", "8": "Java 8", "17": "Java 17", "21": "Java 21", "25": "Java 25"}, Description: "Select which managed Java runtime version to launch this server with."},
				"customArgs":           {Type: "string", Title: "Custom JVM Arguments", Default: "", Description: "Additional JVM flags passed before the server jar."},
				"buildVersion":         {Type: "string"},
				"loaderVersion":        {Type: "string"},
				"installerVersion":     {Type: "string"},
				"includeSnapshots":     {Type: "boolean"},
				"includeUnstable":      {Type: "boolean"},
				"gamemode":             {Type: "string", Title: "Game Mode", Default: "survival", Enum: []any{"survival", "creative", "adventure", "spectator"}, Description: "Default game mode assigned to players."},
				"difficulty":           {Type: "string", Title: "Difficulty", Default: "easy", Enum: []any{"peaceful", "easy", "normal", "hard"}, Description: "World difficulty level."},
				"motd":                 {Type: "string", Title: "MOTD", Default: "A Minecraft Server", Description: "Message displayed under the server name in the multiplayer list."},
				"online-mode":          {Type: "boolean", Title: "Online Mode", Default: true, Description: "Verify player accounts against Mojang authentication servers."},
				"spawn-protection":     {Type: "integer", Title: "Spawn Protection", Default: 16, Minimum: floatPtr(0), Maximum: floatPtr(256), Description: "Radius around world spawn protected from non-operators (0 disables)."},
				"pvp":                  {Type: "boolean", Title: "PvP", Default: true, Description: "Allow player-versus-player combat."},
				"allow-flight":         {Type: "boolean", Title: "Allow Flight", Default: false, Description: "Allow players to use flight in Survival mode via mods."},
				"enable-command-block": {Type: "boolean", Title: "Enable Command Blocks", Default: false, Description: "Enable execution of command blocks in the world."},
				"hardcore":             {Type: "boolean", Title: "Hardcore", Default: false, Description: "Set world to Hardcore difficulty and spectator mode on death."},
				"white-list":           {Type: "boolean", Title: "Whitelist", Default: false, Description: "Only allow players listed in whitelist.json to join."},
				"enforce-whitelist":    {Type: "boolean", Title: "Enforce Whitelist", Default: false, Description: "Kick non-whitelisted players immediately when whitelist reloads."},
				"max-players":          {Type: "integer", Title: "Max Players", Section: "performance", Default: 20, Minimum: floatPtr(1), Maximum: floatPtr(1000), Description: "Maximum number of concurrent players allowed to connect."},
				"view-distance":        {Type: "integer", Title: "View Distance", Section: "performance", Default: 10, Minimum: floatPtr(2), Maximum: floatPtr(32), Description: "World chunk radius sent to each player (2-32)."},
				"simulation-distance":  {Type: "integer", Title: "Simulation Distance", Section: "performance", Default: 10, Minimum: floatPtr(2), Maximum: floatPtr(32), Description: "Chunk radius around players actively ticked by the server (2-32)."},
			}},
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
		Loader:      sdk.ConfigString(c.Configuration, "loader", defaultLoader),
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
	return loader.LoaderOptions{
		MCVersion:        cfg.Version,
		IncludeSnapshots: sdk.ConfigBool(c.Configuration, "includeSnapshots", false),
		IncludeUnstable:  sdk.ConfigBool(c.Configuration, "includeUnstable", false),
		BuildVersion:     sdk.ConfigString(c.Configuration, "buildVersion", ""),
		LoaderVersion:    sdk.ConfigString(c.Configuration, "loaderVersion", ""),
		InstallerVersion: sdk.ConfigString(c.Configuration, "installerVersion", ""),
	}
}

func validateIntConfigFields(config map[string]any, keys ...string) error {
	for _, key := range keys {
		v, ok := config[key]
		if !ok {
			continue
		}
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
	return nil
}

func validate(c sdk.ServerContext, cfg javaConfig) error {
	if err := validateIntConfigFields(c.Configuration, "port", "ram", "javaVersion"); err != nil {
		return err
	}
	if rawName, ok := c.Configuration["name"]; ok {
		name, ok := rawName.(string)
		if !ok {
			return errors.New("name must be a string")
		}
		if err := server.ValidateServerName(name); err != nil {
			return err
		}
	}
	if cfg.Port < 1 || cfg.Port > 65535 {
		return errors.New("port must be between 1 and 65535")
	}
	if err := server.ValidateServerRAM(cfg.RAM); err != nil {
		return err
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
	if cfg.Loader == calciteLoader {
		return "", nil
	}
	if c.RuntimesPath == "" {
		return "", errors.New("runtimesPath is required")
	}
	m := jvm.NewManager(c.RuntimesPath)
	return m.EnsureJava(ctx, jvm.ResolveJavaVersion(cfg.Version, cfg.JavaVersion))
}

func Handle(ctx context.Context, method string, raw json.RawMessage) (any, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if res, handled, err := handleStatelessMethod(ctx, method, raw); handled {
		return res, err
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
	return handleServerMethod(ctx, method, c, cfg, raw)
}

func handleStatelessMethod(ctx context.Context, method string, raw json.RawMessage) (any, bool, error) {
	switch method {
	case "restore.prepare":
		var restore sdk.RestoreContext
		if err := json.Unmarshal(raw, &restore); err != nil {
			return nil, true, err
		}
		res, err := prepareRestore(restore)
		return res, true, err
	case "handshake":
		return Manifest(), true, nil
	case "reconcile":
		return map[string]bool{"ack": true}, true, nil
	case "consent.requirements":
		return ConsentRequirements(), true, nil
	case "create.options":
		res, err := handleCreateOptions(ctx, raw)
		return res, true, err
	case "provider.loaders":
		return loader.GetAvailableLoaders(), true, nil
	default:
		return nil, false, nil
	}
}

func handleCreateOptions(ctx context.Context, raw json.RawMessage) (any, error) {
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
		request.Params.Loader = defaultLoader
	}
	metadata, err := loader.GetLoaderMetadata(ctx, request.Params.Loader, loader.LoaderOptions{
		MCVersion:        request.Params.Version,
		IncludeSnapshots: request.Params.IncludeSnapshots,
		IncludeUnstable:  request.Params.IncludeUnstable,
	})
	if err != nil {
		return nil, err
	}
	if err := validateCreateOptionsMetadata(request.Params.Loader, metadata); err != nil {
		return nil, err
	}
	return map[string]any{"loaders": loader.GetAvailableLoaders(), "metadata": metadata}, nil
}

func validateCreateOptionsMetadata(loaderName string, metadata *loader.LoaderMetadata) error {
	if (loaderName == "paper" || loaderName == calciteLoader) && len(metadata.BuildVersions) == 0 {
		return errors.New("provider returned no compatible builds")
	}
	if loaderName != defaultLoader && loaderName != "paper" && loaderName != calciteLoader && len(metadata.LoaderVersions) == 0 {
		return errors.New("provider returned no compatible loader versions")
	}
	return nil
}

func handleServerMethod(ctx context.Context, method string, c sdk.ServerContext, cfg javaConfig, raw json.RawMessage) (any, error) {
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
			ProviderHints: map[string]string{"playit.tunnelType": ID},
		}, nil
	case sdk.MethodTunnelSync:
		return sdk.TunnelSyncResult{Handled: false}, nil
	case "settings.get":
		return server.ReadAdapterSettings(&domain.Server{ID: c.ServerID, Name: sdk.ConfigString(c.Configuration, "name", c.ServerID), RAM: cfg.RAM, CustomArgs: cfg.CustomArgs, Loader: cfg.Loader, Version: cfg.Version, JavaVersion: cfg.JavaVersion}, c.Directory)
	case "settings.apply":
		return nil, handleSettingsApply(c, raw)
	case "configuration.read":
		return handleConfigurationRead(c, cfg)
	case "configuration.apply":
		if err := applyProperties(c, cfg); err != nil {
			return nil, err
		}
		return c.Configuration, nil
	case "configuration.validate":
		return handleConfigurationValidate(c, cfg)
	case "provider.versions":
		return loader.GetLoaderVersions(ctx, cfg.Loader, options(c, cfg))
	case "provider.metadata":
		return loader.GetLoaderMetadata(ctx, cfg.Loader, options(c, cfg))
	case "execution.plan":
		return handleExecutionPlan(ctx, c, cfg)
	case "provision.install", "provision.update":
		return handleProvisionInstallOrUpdate(ctx, method == "provision.update", c, cfg)
	case "provision.import":
		return handleProvisionImport(ctx, c, cfg)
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
		return handleStatusMetrics(ctx, c.Port)
	case "players.state", "players.whitelist.toggle", "players.whitelist.add", "players.whitelist.remove", "players.command", "players.pardon", "players.delete-data":
		return handlePlayerMethod(ctx, method, c, cfg, raw)
	default:
		return nil, fmt.Errorf("unsupported method %q on %s/%s", method, runtime.GOOS, runtime.GOARCH)
	}
}

func handleSettingsApply(c sdk.ServerContext, raw json.RawMessage) error {
	if c.Status != "STOPPED" {
		return errors.New("server must be stopped to update settings")
	}
	var params struct {
		Request server.ServerSettings `json:"request"`
	}
	if err := json.Unmarshal(raw, &params); err != nil {
		return err
	}
	return server.ApplyAdapterSettings(c.Directory, params.Request)
}

func handleConfigurationValidate(c sdk.ServerContext, cfg javaConfig) (map[string]any, error) {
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
}

func handleExecutionPlan(ctx context.Context, c sdk.ServerContext, cfg javaConfig) (sdk.ExecutionPlan, error) {
	if err := validate(c, cfg); err != nil {
		return sdk.ExecutionPlan{}, err
	}
	if !eula(c.Directory) {
		if !consent(c) {
			return sdk.ExecutionPlan{}, errors.New("Minecraft EULA must be accepted in eula.txt before launch")
		}
		if err := stageEULA(c.Directory, false); err != nil {
			return sdk.ExecutionPlan{}, err
		}
	}
	javaPath, err := ensureJava(ctx, c, cfg)
	if err != nil {
		return sdk.ExecutionPlan{}, err
	}
	cmd, err := strategy.GetRunner(cfg.Loader).BuildCommand(javaPath, c.Directory, cfg.RAM, cfg.CustomArgs)
	if err != nil {
		return sdk.ExecutionPlan{}, err
	}
	if err := applyProperties(c, cfg); err != nil {
		return sdk.ExecutionPlan{}, err
	}
	return sdk.ExecutionPlan{
		Executable:   cmd.Path,
		Args:         cmd.Args[1:],
		Directory:    c.Directory,
		Endpoints:    []sdk.Endpoint{{Name: "game", Protocol: "tcp", Port: cfg.Port}},
		Stop:         sdk.StopPlan{Command: "stop", TimeoutSeconds: 30},
		ReadyPattern: `Done \(`,
	}, nil
}

func handleProvisionInstallOrUpdate(ctx context.Context, update bool, c sdk.ServerContext, cfg javaConfig) (sdk.ProvisionResult, error) {
	if err := validate(c, cfg); err != nil {
		return sdk.ProvisionResult{}, err
	}
	if !consent(c) {
		return sdk.ProvisionResult{}, errors.New("Minecraft EULA consent receipt required before download")
	}
	if cfg.Version == "" {
		return sdk.ProvisionResult{}, errors.New("Minecraft version is required")
	}
	parent := filepath.Dir(c.Directory)
	if err := os.MkdirAll(parent, 0700); err != nil {
		return sdk.ProvisionResult{}, err
	}
	stage, err := os.MkdirTemp(parent, ".java-stage-")
	if err != nil {
		return sdk.ProvisionResult{}, err
	}
	defer os.RemoveAll(stage)

	progress := func(percent float64, message string) {
		if update {
			percent = 25 + percent*0.6
		}
		reportProgress(ctx, c, percent, message)
	}
	progress(5, "Preparing installation")
	if err := prepareProvisionStage(ctx, update, c.Directory, stage); err != nil {
		return sdk.ProvisionResult{}, err
	}
	if update {
		progress(20, "Copying existing server data")
	}

	javaPath, err := ensureJava(ctx, c, cfg)
	if err != nil {
		return sdk.ProvisionResult{}, err
	}
	reportRuntimeStage(progress, cfg.Loader)

	l, err := loader.GetLoader(cfg.Loader)
	if err != nil {
		return sdk.ProvisionResult{}, err
	}
	opt := options(c, cfg)
	opt.JavaPath = javaPath
	if _, err = l.Load(ctx, opt, stage); err != nil {
		return sdk.ProvisionResult{}, err
	}
	progress(80, "Downloading game files")
	if err = ctx.Err(); err != nil {
		return sdk.ProvisionResult{}, err
	}
	if err = stageProvisionConfigFiles(stage, cfg.Loader, update); err != nil {
		return sdk.ProvisionResult{}, err
	}
	if err = finalizeProvisionStage(progress, update, c, cfg, stage); err != nil {
		return sdk.ProvisionResult{}, err
	}
	progress(100, "Installation complete")
	return sdk.ProvisionResult{Version: cfg.Version, Configuration: c.Configuration}, nil
}

func reportRuntimeStage(progress func(float64, string), loaderName string) {
	if loaderName == calciteLoader {
		progress(35, "Preparing runtime")
		return
	}
	progress(35, "Preparing Java runtime")
}

func prepareProvisionStage(ctx context.Context, update bool, dir, stage string) error {
	if update {
		return copyExisting(ctx, dir, stage)
	}
	entries, err := os.ReadDir(dir)
	if err == nil && len(entries) > 0 {
		return errors.New("install directory must be empty; use import")
	}
	if err != nil && !os.IsNotExist(err) {
		return err
	}
	return nil
}

func stageProvisionConfigFiles(stage, loaderName string, update bool) error {
	if err := stageEULA(stage, update); err != nil {
		return err
	}
	if loaderName == calciteLoader {
		return stageCalciteProperties(stage, update)
	}
	return nil
}

func finalizeProvisionStage(progress func(float64, string), update bool, c sdk.ServerContext, cfg javaConfig, stage string) error {
	if update {
		progress(95, "Applying version update")
		return sdk.SwapDirectory(c.Directory, stage)
	}
	if err := os.Remove(c.Directory); err != nil && !os.IsNotExist(err) {
		return err
	}
	if err := os.Rename(stage, c.Directory); err != nil {
		return err
	}
	return applyProperties(c, cfg)
}

func handleProvisionImport(ctx context.Context, c sdk.ServerContext, cfg javaConfig) (sdk.ProvisionResult, error) {
	reportProgress(ctx, c, 10, "Validating existing installation")
	if _, err := strategy.GetRunner(cfg.Loader).BuildCommand("java", c.Directory, cfg.RAM, cfg.CustomArgs); err != nil {
		return sdk.ProvisionResult{}, err
	}
	conf := map[string]any{}
	maps.Copy(conf, c.Configuration)
	conf["loader"] = cfg.Loader
	conf["version"] = cfg.Version
	conf["ram"] = cfg.RAM
	conf["javaVersion"] = cfg.JavaVersion
	conf["customArgs"] = cfg.CustomArgs
	if props, e := properties.ParseFile(filepath.Join(c.Directory, serverPropertiesFile)); e == nil {
		if rawPort, ok := props.Get("server-port"); ok {
			port, e := strconv.Atoi(strings.TrimSpace(rawPort))
			if e != nil || port < 1 || port > 65535 {
				return sdk.ProvisionResult{}, errors.New("invalid imported server-port")
			}
			conf["port"] = port
		}
	}
	reportProgress(ctx, c, 100, "Import complete")
	return sdk.ProvisionResult{Version: cfg.Version, Configuration: conf}, nil
}

func handleStatusMetrics(ctx context.Context, port int) (sdk.Metrics, error) {
	srv, err := mcstatus.NewJavaServer(fmt.Sprintf("127.0.0.1:%d", port))
	if err != nil {
		return sdk.Metrics{}, err
	}
	statusCtx, cancel := context.WithTimeout(ctx, statusTimeout)
	defer cancel()

	type statusResult struct {
		status mcstatus.StatusResponse
		err    error
	}
	ch := make(chan statusResult, 1)
	go func() {
		st, err := srv.Status()
		ch <- statusResult{status: st, err: err}
	}()

	var status mcstatus.StatusResponse
	select {
	case <-statusCtx.Done():
		return sdk.Metrics{}, statusCtx.Err()
	case res := <-ch:
		if res.err != nil {
			return sdk.Metrics{}, res.err
		}
		status = res.status
	}

	s, ok := status.(*mcstatus.JavaStatusResponse)
	if !ok {
		return sdk.Metrics{}, errors.New("unexpected Java status response")
	}
	players := make([]sdk.Player, 0, len(s.Players.Sample))
	for _, p := range s.Players.Sample {
		players = append(players, sdk.Player{Name: p.Name, ID: p.ID})
	}
	return sdk.Metrics{Players: &sdk.PlayerStats{Online: s.Players.Online, Max: s.Players.Max, Players: players}}, nil
}

func copyExisting(ctx context.Context, src, dst string) error {
	return sdk.CopyDir(ctx, src, dst, sdk.CopyDirOptions{
		SymlinkErr: errors.New("symlink installation updates are unsupported"),
	})
}

var (
	addonManagersMu    sync.Mutex
	addonManagers      = map[string]*addons.Manager{}
	addonManagerUsage  = map[string]uint64{}
	addonManagerUseSeq uint64
)

func getAddonManager(c sdk.ServerContext, cfg javaConfig, curseForgeKey string) *addons.Manager {
	srv := &domain.Server{ID: c.ServerID, Loader: cfg.Loader, Version: cfg.Version, Status: c.Status}
	if strings.TrimSpace(c.ServerID) == "" {
		return addons.NewAdapterManager(srv, c.Directory, curseForgeKey, nil)
	}

	addonManagersMu.Lock()
	defer addonManagersMu.Unlock()
	addonManagerUseSeq++
	if mgr, ok := addonManagers[c.ServerID]; ok {
		mgr.UpdateAdapterContext(srv, c.Directory, curseForgeKey)
		addonManagerUsage[c.ServerID] = addonManagerUseSeq
		return mgr
	}
	if len(addonManagers) >= maxCachedAddonManagers {
		evictOldestAddonManagerLocked()
	}
	mgr := addons.NewAdapterManager(srv, c.Directory, curseForgeKey, nil)
	addonManagers[c.ServerID] = mgr
	addonManagerUsage[c.ServerID] = addonManagerUseSeq
	return mgr
}

func evictOldestAddonManagerLocked() {
	var oldestKey string
	var oldestSeq uint64
	for id := range addonManagers {
		seq := addonManagerUsage[id]
		if oldestKey == "" || seq < oldestSeq {
			oldestKey = id
			oldestSeq = seq
		}
	}
	if oldestKey != "" {
		delete(addonManagers, oldestKey)
		delete(addonManagerUsage, oldestKey)
	}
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

func handleConfigurationRead(c sdk.ServerContext, cfg javaConfig) (map[string]any, error) {
	settings, err := server.ReadAdapterSettings(&domain.Server{
		ID:          c.ServerID,
		Name:        sdk.ConfigString(c.Configuration, "name", c.ServerID),
		RAM:         cfg.RAM,
		CustomArgs:  cfg.CustomArgs,
		Loader:      cfg.Loader,
		Version:     cfg.Version,
		JavaVersion: cfg.JavaVersion,
	}, c.Directory)
	if err != nil {
		return nil, err
	}
	javaOverride := map[string]any{"hidden": true}
	if settings.RequiredJavaVersion > 0 {
		javaOverride = map[string]any{
			"enumLabels": map[string]string{
				"0":  fmt.Sprintf("Automatic (Java %d)", settings.RequiredJavaVersion),
				"8":  "Java 8",
				"17": "Java 17",
				"21": "Java 21",
				"25": "Java 25",
			},
		}
	}
	return map[string]any{
		"gamemode":             settings.Gamemode,
		"difficulty":           settings.Difficulty,
		"motd":                 settings.MOTD,
		"online-mode":          settings.OnlineMode,
		"spawn-protection":     settings.SpawnProtection,
		"pvp":                  settings.PvP,
		"allow-flight":         settings.AllowFlight,
		"enable-command-block": settings.EnableCommandBlock,
		"hardcore":             settings.Hardcore,
		"white-list":           settings.WhiteList,
		"enforce-whitelist":    settings.EnforceWhitelist,
		"max-players":          settings.MaxPlayers,
		"view-distance":        settings.ViewDistance,
		"simulation-distance":  settings.SimulationDistance,
		"_schemaOverrides": map[string]any{
			"javaVersion": javaOverride,
		},
	}, nil
}

func applyProperties(c sdk.ServerContext, cfg javaConfig) error {
	if err := validate(c, cfg); err != nil {
		return err
	}
	path := filepath.Join(c.Directory, serverPropertiesFile)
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
	for _, key := range []string{"gamemode", "difficulty", "motd"} {
		if raw, exists := c.Configuration[key]; exists {
			if value, ok := raw.(string); ok {
				if key != "motd" {
					value = strings.ToLower(strings.TrimSpace(value))
				}
				updates[key] = value
			}
		}
	}
	for _, key := range []string{"online-mode", "pvp", "allow-flight", "enable-command-block", "hardcore", "white-list", "enforce-whitelist"} {
		if raw, exists := c.Configuration[key]; exists {
			if value, ok := raw.(bool); ok {
				updates[key] = strconv.FormatBool(value)
			}
		}
	}
	for _, key := range []string{"spawn-protection", "max-players", "view-distance", "simulation-distance"} {
		if _, exists := c.Configuration[key]; exists {
			updates[key] = strconv.Itoa(sdk.ConfigInt(c.Configuration, key, 0))
		}
	}
	props.SetMany(updates)
	return props.WriteAtomic(path)
}

func entryPoint() string {
	return sdk.EntryPoint(ID)
}

func prepareRestore(r sdk.RestoreContext) (sdk.ProvisionResult, error) {
	return sdk.PrepareRestore(r, func(r sdk.RestoreContext) (sdk.ProvisionResult, error) {
		config := map[string]any{}
		maps.Copy(config, r.Configuration)
		targetPort, err := resolveRestorePort(r)
		if err != nil {
			return sdk.ProvisionResult{}, err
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

func resolveRestorePort(r sdk.RestoreContext) (int, error) {
	targetPort := r.Port
	if targetPort == 0 && r.TargetConfiguration != nil {
		if v, ok := r.TargetConfiguration["port"]; ok {
			switch n := v.(type) {
			case float64:
				if n != float64(int(n)) {
					return 0, errors.New("invalid restore target port")
				}
				targetPort = int(n)
			case int:
				targetPort = n
			default:
				return 0, errors.New("invalid restore target port")
			}
		}
	}
	if targetPort < 1 || targetPort > 65535 {
		return 0, errors.New("restore target port must be between 1 and 65535")
	}
	return targetPort, nil
}
