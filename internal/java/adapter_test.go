package java

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"github.com/andre-carbajal/go-mcstatus"
	sdk "github.com/andre-carbajal/naviserver-plugin-sdk"
	"github.com/andre-carbajal/plugin-minecraft-java/internal/addons"
	"github.com/andre-carbajal/plugin-minecraft-java/internal/loader"
	"github.com/andre-carbajal/plugin-minecraft-java/internal/server"
	"io"
	"net"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"
)

func invoke(t *testing.T, m string, c sdk.ServerContext) (any, error) {
	t.Helper()
	b, e := json.Marshal(c)
	if e != nil {
		t.Fatal(e)
	}
	return Handle(context.Background(), m, b)
}
func TestExecutionRequiresActualEULA(t *testing.T) {
	dir := t.TempDir()
	os.WriteFile(filepath.Join(dir, "server.jar"), []byte("fixture"), 0600)
	c := sdk.ServerContext{Directory: dir, Version: "1.21.1"}
	for _, content := range []string{"", "# eula=true\neula=false\n", "eula=true\neula=false\n"} {
		os.WriteFile(filepath.Join(dir, "eula.txt"), []byte(content), 0600)
		if _, e := invoke(t, "execution.plan", c); e == nil {
			t.Fatal("accepted EULA not present")
		}
	}
}
func TestDownloadRequiresReceipt(t *testing.T) {
	fixture := &stagedLoader{}
	restore := loader.RegisterLoaderForTest("vanilla", func() loader.ServerLoader { return fixture })
	defer restore()
	dir := t.TempDir()
	if _, err := invoke(t, "provision.install", sdk.ServerContext{Directory: dir, Version: "1.21.1"}); err == nil || !strings.Contains(err.Error(), "consent receipt required") {
		t.Fatalf("missing consent was not rejected before provisioning: %v", err)
	}
	if fixture.loads != 0 {
		t.Fatalf("missing consent reached loader: calls=%d", fixture.loads)
	}
	if entries, err := os.ReadDir(dir); err != nil || len(entries) != 0 {
		t.Fatalf("missing consent changed install directory: entries=%v err=%v", entries, err)
	}
}

type stagedLoader struct {
	loads           int
	writeEULAFalse  bool
	makeEULAPathDir bool
}

func (l *stagedLoader) Load(_ context.Context, _ loader.LoaderOptions, dir string) (string, error) {
	l.loads++
	if err := os.WriteFile(filepath.Join(dir, "server.jar"), []byte("fixture"), 0o600); err != nil {
		return "", err
	}
	if l.makeEULAPathDir {
		return "", os.Mkdir(filepath.Join(dir, "eula.txt"), 0o700)
	}
	if l.writeEULAFalse {
		return "", os.WriteFile(filepath.Join(dir, "eula.txt"), []byte("eula=false\n"), 0o600)
	}
	return "", nil
}

func (*stagedLoader) GetSupportedVersions(context.Context, loader.LoaderOptions) ([]string, error) {
	return []string{"1.21.5"}, nil
}

func (*stagedLoader) GetMetadata(context.Context, loader.LoaderOptions) (*loader.LoaderMetadata, error) {
	return &loader.LoaderMetadata{LatestVersion: "1.21.5"}, nil
}

func fixtureJava(t *testing.T) string {
	t.Helper()
	if runtime.GOOS == "windows" {
		t.Skip("uses a shell-based fake Java runtime")
	}
	runtimes := t.TempDir()
	javaPath := filepath.Join(runtimes, "java-21", "bin", "java")
	if err := os.MkdirAll(filepath.Dir(javaPath), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(javaPath, []byte("#!/bin/sh\nprintf 'openjdk version \\\"21.0.1\\\"\\n' >&2\n"), 0o700); err != nil {
		t.Fatal(err)
	}
	return runtimes
}

func TestProvisionInstallStagesAcceptedEULAAndPropagatesWriteFailure(t *testing.T) {
	for _, tc := range []struct {
		name      string
		loader    *stagedLoader
		wantError bool
	}{
		{name: "accepted creation receipt", loader: &stagedLoader{writeEULAFalse: true}},
		{name: "eula write failure", loader: &stagedLoader{makeEULAPathDir: true}, wantError: true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			runtimes := fixtureJava(t)
			restore := loader.RegisterLoaderForTest("vanilla", func() loader.ServerLoader { return tc.loader })
			defer restore()
			dir := filepath.Join(t.TempDir(), "server")
			_, err := invoke(t, "provision.install", sdk.ServerContext{
				Directory: dir, RuntimesPath: runtimes, Version: "1.21.5", Configuration: map[string]any{"javaVersion": 21},
				Consent: []sdk.ConsentReceipt{{ID: "minecraft-eula", Version: "current", UserID: "fixture-user", AcceptedAt: "2026-11-02T00:00:00Z"}},
			})
			if tc.wantError {
				if err == nil || !strings.Contains(err.Error(), "eula.txt") {
					t.Fatalf("staging write failure was not returned: %v", err)
				}
				if _, statErr := os.Stat(dir); !os.IsNotExist(statErr) {
					t.Fatalf("failed install published its stage: stat err=%v", statErr)
				}
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			got, err := os.ReadFile(filepath.Join(dir, "eula.txt"))
			if err != nil || string(got) != "eula=true\n" {
				t.Fatalf("accepted creation consent did not reach staged EULA: %q err=%v", got, err)
			}
		})
	}
}

func TestProvisionUpdatePreservesAcceptedOrRevokedEULA(t *testing.T) {
	for _, eula := range []string{"eula=true\n", "eula=false\n"} {
		t.Run(strings.TrimSuffix(strings.TrimPrefix(strings.TrimSpace(eula), "eula="), "\n"), func(t *testing.T) {
			runtimes := fixtureJava(t)
			fixture := &stagedLoader{}
			restore := loader.RegisterLoaderForTest("vanilla", func() loader.ServerLoader { return fixture })
			defer restore()
			dir := filepath.Join(t.TempDir(), "server")
			if err := os.Mkdir(dir, 0o700); err != nil {
				t.Fatal(err)
			}
			for name, content := range map[string]string{"server.jar": "old", "eula.txt": eula} {
				if err := os.WriteFile(filepath.Join(dir, name), []byte(content), 0o600); err != nil {
					t.Fatal(err)
				}
			}
			_, err := invoke(t, "provision.update", sdk.ServerContext{
				Directory: dir, RuntimesPath: runtimes, Version: "1.21.5", Configuration: map[string]any{"javaVersion": 21},
				Consent: []sdk.ConsentReceipt{{ID: "minecraft-eula", Version: "current", UserID: "fixture-user", AcceptedAt: "2026-11-02T00:00:00Z"}},
			})
			if err != nil {
				t.Fatal(err)
			}
			got, err := os.ReadFile(filepath.Join(dir, "eula.txt"))
			if err != nil || string(got) != eula {
				t.Fatalf("update changed eula.txt: got=%q want=%q err=%v", got, eula, err)
			}
		})
	}
}
func TestImportPreservesFiles(t *testing.T) {
	dir := t.TempDir()
	os.WriteFile(filepath.Join(dir, "server.jar"), []byte("fixture"), 0600)
	os.WriteFile(filepath.Join(dir, "eula.txt"), []byte("eula=false\n"), 0600)
	if _, e := invoke(t, "provision.import", sdk.ServerContext{Directory: dir, Configuration: map[string]any{"loader": "vanilla"}}); e != nil {
		t.Fatal(e)
	}
	b, _ := os.ReadFile(filepath.Join(dir, "eula.txt"))
	if string(b) != "eula=false\n" {
		t.Fatal(string(b))
	}
}
func TestConfigurationValidation(t *testing.T) {
	for _, c := range []sdk.ServerContext{
		{Port: 70000},
		{Configuration: map[string]any{"ram": 100}},
		{Configuration: map[string]any{"ram": 300000}},
		{Configuration: map[string]any{"name": "ab"}},
		{Configuration: map[string]any{"loader": "missing"}},
		{Configuration: map[string]any{"javaVersion": 13}},
	} {
		if _, e := invoke(t, "configuration.validate", c); e == nil {
			t.Fatal(c)
		}
	}
	v, e := invoke(t, "configuration.validate", sdk.ServerContext{})
	if e != nil {
		t.Fatal(e)
	}
	conf := v.(map[string]any)
	if conf["loader"] != "vanilla" || conf["port"] != 25565 {
		t.Fatal(conf)
	}
}
func TestHandshakeAndReconcile(t *testing.T) {
	manifest := Manifest()
	if err := sdk.ValidateManifest(manifest); err != nil {
		t.Fatal(err)
	}
	if manifest.Icon != "assets/minecraft-java.png" || manifest.Types[0].Icon != "" {
		t.Fatalf("unexpected Java icon metadata: %+v", manifest)
	}
	if property := manifest.PluginConfiguration.Properties["curseforgeKey"]; property.Type != "string" || !property.Secret {
		t.Fatalf("Java settings schema is missing secret CurseForge key: %#v", property)
	}
	v, e := Handle(context.Background(), "handshake", nil)
	if e != nil || v.(sdk.Manifest).ID != ID {
		t.Fatalf("%v %v", v, e)
	}
	if _, e = Handle(context.Background(), "reconcile", json.RawMessage(`{}`)); e != nil {
		t.Fatal(e)
	}
}

func TestConfigurationApplyPreservesUnknownProperties(t *testing.T) {
	dir := t.TempDir()
	os.WriteFile(filepath.Join(dir, "server.properties"), []byte("# comment\nserver-port=25565\nunknown=value\n"), 0600)
	if _, e := invoke(t, "configuration.apply", sdk.ServerContext{Directory: dir, Port: 25566}); e != nil {
		t.Fatal(e)
	}
	b, _ := os.ReadFile(filepath.Join(dir, "server.properties"))
	if !strings.Contains(string(b), "unknown=value") || !strings.Contains(string(b), "server-port=25566") {
		t.Fatal(string(b))
	}
}
func TestAddonOperationsRespectStoppedState(t *testing.T) {
	dir := t.TempDir()
	os.MkdirAll(filepath.Join(dir, "plugins"), 0700)
	os.WriteFile(filepath.Join(dir, "plugins", "fixture.jar"), []byte("fixture"), 0600)
	p := map[string]any{"serverId": "fixture", "directory": dir, "configuration": map[string]any{"loader": "paper"}, "status": "RUNNING", "addonId": "fixture"}
	b, _ := json.Marshal(p)
	if _, e := Handle(context.Background(), "addons.delete", b); e == nil {
		t.Fatal("running mutation allowed")
	}
	p["status"] = "STOPPED"
	p["disabled"] = true
	b, _ = json.Marshal(p)
	if _, e := Handle(context.Background(), "addons.disable", b); e != nil {
		t.Fatal(e)
	}
	if _, e := os.Stat(filepath.Join(dir, "plugins", "fixture.jar.disabled")); e != nil {
		t.Fatal(e)
	}
	p["addonId"] = "fixture.jar.disabled"
	b, _ = json.Marshal(p)
	if _, e := Handle(context.Background(), "addons.delete", b); e != nil {
		t.Fatal(e)
	}
}
func TestEmptyAddonList(t *testing.T) {
	v, e := invoke(t, "addons.list", sdk.ServerContext{ServerID: "fixture", Directory: t.TempDir(), Configuration: map[string]any{"loader": "fabric"}})
	if e != nil {
		t.Fatal(e)
	}
	if len(v.(*addons.ListResponse).Items) != 0 {
		t.Fatal(v)
	}
}

func TestExecutionPlanMapsAllJavaLoaders(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("uses a shell-based fake Java runtime")
	}
	runtimes := t.TempDir()
	javaPath := filepath.Join(runtimes, "java-21", "bin", "java")
	if err := os.MkdirAll(filepath.Dir(javaPath), 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(javaPath, []byte("#!/bin/sh\nprintf 'openjdk version \"21.0.1\"\\n' >&2\n"), 0700); err != nil {
		t.Fatal(err)
	}

	for _, loaderID := range loader.GetAvailableLoaders() {
		t.Run(loaderID, func(t *testing.T) {
			dir := t.TempDir()
			wantExecutable := javaPath
			wantArgs := []string{"-Xmx3072M", "-Xms512M"}
			switch loaderID {
			case "forge", "neoforge":
				argsFile := filepath.Join(dir, "libraries", "unix_args.txt")
				if err := os.MkdirAll(filepath.Dir(argsFile), 0700); err != nil {
					t.Fatal(err)
				}
				if err := os.WriteFile(argsFile, []byte("fixture"), 0600); err != nil {
					t.Fatal(err)
				}
				wantArgs = append(wantArgs, "@"+argsFile, "nogui")
			case "calcite":
				calciteExe := filepath.Join(dir, "calcite")
				if err := os.WriteFile(calciteExe, []byte("fixture"), 0700); err != nil {
					t.Fatal(err)
				}
				wantExecutable = calciteExe
				wantArgs = []string{"--nogui"}
			default:
				if err := os.WriteFile(filepath.Join(dir, "server.jar"), []byte("fixture"), 0600); err != nil {
					t.Fatal(err)
				}
				wantArgs = append(wantArgs, "-jar", "server.jar", "nogui")
			}
			if err := os.WriteFile(filepath.Join(dir, "eula.txt"), []byte("eula=true\n"), 0600); err != nil {
				t.Fatal(err)
			}
			port := 25570
			ctx := sdk.ServerContext{
				Directory:    dir,
				RuntimesPath: runtimes,
				Version:      "1.21.5",
				Port:         port,
				Configuration: map[string]any{
					"loader":      loaderID,
					"version":     "1.21.5",
					"javaVersion": 21,
					"ram":         3072,
					"port":        port,
				},
			}
			value, err := invoke(t, "execution.plan", ctx)
			if err != nil {
				t.Fatal(err)
			}
			plan, ok := value.(sdk.ExecutionPlan)
			if !ok || plan.Executable != wantExecutable || plan.Directory != dir || !equalStrings(plan.Args, wantArgs) {
				t.Fatalf("%s plan = %#v, want executable %q and args %#v", loaderID, value, wantExecutable, wantArgs)
			}
			if len(plan.Endpoints) != 1 || plan.Endpoints[0].Protocol != "tcp" || plan.Endpoints[0].Port != port || plan.Stop.Command != "stop" || plan.Stop.TimeoutSeconds != 30 || plan.ReadyPattern != `Done \(` {
				t.Fatalf("%s lifecycle plan = %#v", loaderID, plan)
			}
		})
	}
}

func TestJavaStatusOperationsMapPlayersAndMetrics(t *testing.T) {
	response := `{"version":{"name":"Fixture","protocol":767},"players":{"max":20,"online":2,"sample":[{"name":"Alex","id":"00000000-0000-0000-0000-000000000001"}]},"description":"fixture"}`
	for _, method := range []string{"metrics", "players"} {
		t.Run(method, func(t *testing.T) {
			port, done := serveJavaStatus(t, response)
			value, err := invoke(t, method, sdk.ServerContext{Port: port})
			if err != nil {
				t.Fatal(err)
			}
			got, ok := value.(sdk.Metrics)
			if !ok || got.Players == nil || got.Players.Online != 2 || got.Players.Max != 20 || len(got.Players.Players) != 1 || got.Players.Players[0].Name != "Alex" || got.Players.Players[0].ID != "00000000-0000-0000-0000-000000000001" {
				t.Fatalf("%s = %#v", method, value)
			}
			select {
			case err := <-done:
				if err != nil {
					t.Fatal(err)
				}
			case <-time.After(5 * time.Second):
				t.Fatal("Java status fixture did not finish")
			}
		})
	}
}

func TestBackupPolicySelectsJavaData(t *testing.T) {
	value, err := invoke(t, "backup.policy", sdk.ServerContext{})
	if err != nil {
		t.Fatal(err)
	}
	policy := value.(sdk.BackupPolicy)
	if !equalStrings(policy.Includes, []string{"."}) || !equalStrings(policy.Excludes, []string{"logs", "crash-reports", ".naviserver"}) {
		t.Fatalf("backup policy = %+v", policy)
	}
}

func serveJavaStatus(t *testing.T, statusJSON string) (int, <-chan error) {
	t.Helper()
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = listener.Close() })
	done := make(chan error, 1)
	go func() {
		conn, err := listener.Accept()
		if err != nil {
			done <- err
			return
		}
		defer conn.Close()
		_ = conn.SetDeadline(time.Now().Add(5 * time.Second))
		reader := bufio.NewReader(conn)
		for range 2 {
			length, err := mcstatus.ReadVarInt(reader)
			if err != nil {
				done <- err
				return
			}
			packet := make([]byte, length)
			if _, err = io.ReadFull(reader, packet); err != nil {
				done <- err
				return
			}
		}
		var payload bytes.Buffer
		if err = mcstatus.WriteVarInt(&payload, 0); err == nil {
			err = mcstatus.WriteString(&payload, statusJSON)
		}
		var framed bytes.Buffer
		if err == nil {
			err = mcstatus.WriteVarInt(&framed, payload.Len())
		}
		if err == nil {
			_, err = framed.Write(payload.Bytes())
		}
		if err == nil {
			_, err = conn.Write(framed.Bytes())
		}
		done <- err
	}()
	return listener.Addr().(*net.TCPAddr).Port, done
}

func equalStrings(left, right []string) bool {
	if len(left) != len(right) {
		return false
	}
	for i := range left {
		if left[i] != right[i] {
			return false
		}
	}
	return true
}

type recordingLoader struct {
	options loader.LoaderOptions
}

func (l *recordingLoader) Load(context.Context, loader.LoaderOptions, string) (string, error) {
	return "", nil
}

func (l *recordingLoader) GetSupportedVersions(_ context.Context, options loader.LoaderOptions) ([]string, error) {
	l.options = options
	return []string{"1.21.5"}, nil
}

func (l *recordingLoader) GetMetadata(_ context.Context, options loader.LoaderOptions) (*loader.LoaderMetadata, error) {
	l.options = options
	return &loader.LoaderMetadata{LatestVersion: "1.21.5"}, nil
}

func TestProviderMetadataAndVersionsUseExistingLoaderContract(t *testing.T) {
	for _, loaderID := range loader.GetAvailableLoaders() {
		t.Run(loaderID, func(t *testing.T) {
			provider := &recordingLoader{}
			restore := loader.RegisterLoaderForTest(loaderID, func() loader.ServerLoader { return provider })
			defer restore()

			ctx := sdk.ServerContext{
				Version: "1.21.5",
				Configuration: map[string]any{
					"loader":           loaderID,
					"includeSnapshots": true,
					"includeUnstable":  true,
					"buildVersion":     "paper-build",
					"loaderVersion":    "loader-build",
					"installerVersion": "installer-build",
				},
			}
			value, err := invoke(t, "provider.metadata", ctx)
			if err != nil || value.(*loader.LoaderMetadata).LatestVersion != "1.21.5" {
				t.Fatalf("provider.metadata = %#v, %v", value, err)
			}
			assertProviderOptions(t, provider.options, loaderID)

			value, err = invoke(t, "provider.versions", ctx)
			versions, ok := value.([]string)
			if err != nil || !ok || len(versions) != 1 || versions[0] != "1.21.5" {
				t.Fatalf("provider.versions = %#v, %v", value, err)
			}
			assertProviderOptions(t, provider.options, loaderID)
		})
	}
}

func assertProviderOptions(t *testing.T, options loader.LoaderOptions, loaderID string) {
	t.Helper()
	if options.MCVersion != "1.21.5" || !options.IncludeSnapshots || !options.IncludeUnstable || options.BuildVersion != "paper-build" || options.LoaderVersion != "loader-build" || options.InstallerVersion != "installer-build" {
		t.Fatalf("%s provider options were not preserved: %+v", loaderID, options)
	}
}

func TestSettingsRPCOnlineModeParity(t *testing.T) {
	dir := t.TempDir()
	os.WriteFile(filepath.Join(dir, "server.properties"), []byte("unknown=keep\n"), 0600)
	c := sdk.ServerContext{ServerID: "fixture", Directory: dir, Version: "1.21.1", Configuration: map[string]any{"name": "Existing", "ram": 2048, "loader": "vanilla"}}
	v, e := invoke(t, "settings.get", c)
	if e != nil {
		t.Fatal(e)
	}
	next := *v.(*server.ServerSettings)
	if !next.OnlineMode {
		t.Fatal("missing online-mode must default true")
	}
	next.OnlineMode = false
	p := map[string]any{"serverId": "fixture", "directory": dir, "status": "RUNNING", "request": next}
	b, _ := json.Marshal(p)
	if _, e = Handle(context.Background(), "settings.apply", b); e == nil {
		t.Fatal("running update allowed")
	}
	p["status"] = "STOPPED"
	b, _ = json.Marshal(p)
	if _, e = Handle(context.Background(), "settings.apply", b); e != nil {
		t.Fatal(e)
	}
	out, _ := os.ReadFile(filepath.Join(dir, "server.properties"))
	if !strings.Contains(string(out), "online-mode=false") || !strings.Contains(string(out), "unknown=keep") {
		t.Fatal(string(out))
	}
}

func TestConfigurationApplyAndReadSyncServerProperties(t *testing.T) {
	dir := t.TempDir()
	os.WriteFile(filepath.Join(dir, "server.properties"), []byte("gamemode=creative\nmax-players=45\nmotd=Custom\n"), 0600)
	readVal, err := invoke(t, "configuration.read", sdk.ServerContext{Directory: dir, Version: "26.4.1", Port: 25565, Configuration: map[string]any{"loader": "vanilla", "ram": 2048}})
	if err != nil {
		t.Fatal(err)
	}
	readMap := readVal.(map[string]any)
	if readMap["gamemode"] != "creative" || readMap["max-players"] != 45 || readMap["motd"] != "Custom" {
		t.Fatalf("unexpected configuration.read result: %+v", readMap)
	}
	overrides, _ := readMap["_schemaOverrides"].(map[string]any)
	javaOverride, _ := overrides["javaVersion"].(map[string]any)
	javaLabels, _ := javaOverride["enumLabels"].(map[string]string)
	if javaLabels["0"] != "Automatic (Java 25)" {
		t.Fatalf("expected Automatic (Java 25) label, got %+v", overrides)
	}

	calciteRead, err := invoke(t, "configuration.read", sdk.ServerContext{Directory: dir, Version: "26.4.1", Port: 25565, Configuration: map[string]any{"loader": "calcite", "ram": 2048}})
	if err != nil {
		t.Fatal(err)
	}
	calciteOverrides, _ := calciteRead.(map[string]any)["_schemaOverrides"].(map[string]any)
	if calciteJava, _ := calciteOverrides["javaVersion"].(map[string]any); calciteJava["hidden"] != true {
		t.Fatalf("expected javaVersion hidden on calcite, got %+v", calciteOverrides)
	}

	applyCtx := sdk.ServerContext{
		Directory: dir,
		Version:   "1.21.1",
		Port:      25566,
		Configuration: map[string]any{
			"loader":              "vanilla",
			"ram":                 4096,
			"gamemode":            "adventure",
			"difficulty":          "hard",
			"motd":                "Updated MOTD",
			"online-mode":         false,
			"max-players":         80,
			"view-distance":       16,
			"simulation-distance": 12,
		},
	}
	if _, err := invoke(t, "configuration.apply", applyCtx); err != nil {
		t.Fatal(err)
	}
	out, _ := os.ReadFile(filepath.Join(dir, "server.properties"))
	for _, want := range []string{"server-port=25566", "gamemode=adventure", "difficulty=hard", "motd=Updated MOTD", "online-mode=false", "max-players=80", "view-distance=16", "simulation-distance=12"} {
		if !strings.Contains(string(out), want) {
			t.Fatalf("missing %q in server.properties:\n%s", want, string(out))
		}
	}
}

func TestRestorePrepareKeepsArchivedRuntimeAndTargetPort(t *testing.T) {
	dir := t.TempDir()
	os.WriteFile(filepath.Join(dir, "server.jar"), []byte("archived-runtime"), 0600)
	os.WriteFile(filepath.Join(dir, "server.properties"), []byte("server-port=25565\nmotd=Archived\nunknown=keep\n"), 0600)
	r := sdk.RestoreContext{ServerContext: sdk.ServerContext{Directory: dir, Status: "STOPPED", Version: "1.21.1", Port: 25570, Configuration: map[string]any{"loader": "vanilla", "port": float64(25565), "ram": float64(3072), "javaVersion": float64(21), "buildVersion": "archived-build"}}, TargetConfiguration: map[string]any{"port": float64(25571), "ram": float64(8192)}}
	b, _ := json.Marshal(r)
	v, e := Handle(context.Background(), "restore.prepare", b)
	if e != nil {
		t.Fatal(e)
	}
	result := v.(sdk.ProvisionResult)
	if result.Configuration["port"] != 25570 || result.Configuration["ram"] != 3072 || result.Configuration["buildVersion"] != "archived-build" || result.Version != "1.21.1" {
		t.Fatal(result)
	}
	out, _ := os.ReadFile(filepath.Join(dir, "server.properties"))
	if !strings.Contains(string(out), "server-port=25570") || !strings.Contains(string(out), "motd=Archived") || !strings.Contains(string(out), "unknown=keep") {
		t.Fatal(string(out))
	}
	jar, _ := os.ReadFile(filepath.Join(dir, "server.jar"))
	if string(jar) != "archived-runtime" {
		t.Fatal("runtime changed")
	}
}
func TestRestorePrepareRejectsIncompleteJavaRuntime(t *testing.T) {
	r := sdk.RestoreContext{Directory: t.TempDir(), Status: "STOPPED", Version: "1.21.1", Port: 25565}
	b, _ := json.Marshal(r)
	if _, e := Handle(context.Background(), "restore.prepare", b); e == nil {
		t.Fatal("missing archived runtime accepted")
	}
}

func TestAddonManagerReusedAcrossStatusChangesAndNoLeak(t *testing.T) {
	dir := t.TempDir()
	baseCtx := sdk.ServerContext{
		ServerID:      "cache-reuse-srv",
		Directory:     dir,
		Status:        "STOPPED",
		Configuration: map[string]any{"loader": "fabric", "version": "1.21.4"},
	}
	cfg := parseJavaConfig(baseCtx)
	mgr1 := getAddonManager(baseCtx, cfg, "key-1")

	runningCtx := baseCtx
	runningCtx.Status = "RUNNING"
	mgr2 := getAddonManager(runningCtx, cfg, "key-2")
	if mgr1 != mgr2 {
		t.Fatal("expected addon manager instance to be reused across status/key updates for the same server")
	}

	addonManagersMu.Lock()
	count := 0
	for k := range addonManagers {
		if k == "cache-reuse-srv" {
			count++
		}
	}
	delete(addonManagers, "cache-reuse-srv")
	addonManagersMu.Unlock()
	if count != 1 {
		t.Fatalf("expected exactly 1 cached entry for server, got %d", count)
	}
}

func TestTunnelDescribeReturnsPlayitHint(t *testing.T) {
	res, err := invoke(t, sdk.MethodTunnelDescribe, sdk.ServerContext{Port: 25565})
	if err != nil {
		t.Fatalf("tunnel.describe failed: %v", err)
	}
	desc, ok := res.(sdk.TunnelDescriptor)
	if !ok {
		t.Fatalf("unexpected type %T", res)
	}
	if !desc.Supported || desc.Protocol != "tcp" || desc.LocalPort != 25565 {
		t.Fatalf("unexpected descriptor: %#v", desc)
	}
	if desc.ProviderHints["playit.tunnelType"] != "minecraft-java" {
		t.Fatalf("expected playit.tunnelType=minecraft-java, got %#v", desc.ProviderHints)
	}
}

type stagedCalciteLoader struct{}

func (l *stagedCalciteLoader) Load(_ context.Context, _ loader.LoaderOptions, dir string) (string, error) {
	name := "calcite"
	if runtime.GOOS == "windows" {
		name = "calcite.exe"
	}
	if err := os.WriteFile(filepath.Join(dir, name), []byte("native-bin"), 0o755); err != nil {
		return "", err
	}
	return "26.4.1", nil
}

func (*stagedCalciteLoader) GetSupportedVersions(context.Context, loader.LoaderOptions) ([]string, error) {
	return []string{"26.4.1"}, nil
}

func (*stagedCalciteLoader) GetMetadata(context.Context, loader.LoaderOptions) (*loader.LoaderMetadata, error) {
	return &loader.LoaderMetadata{LatestVersion: "26.4.1", MinecraftVersions: []string{"26.4.1"}, BuildVersions: []string{"v1.0.2"}}, nil
}

func TestCalciteProvisionInstallSkipsJavaAndPreconfiguresProperties(t *testing.T) {
	restore := loader.RegisterLoaderForTest("calcite", func() loader.ServerLoader { return &stagedCalciteLoader{} })
	defer restore()

	dir := filepath.Join(t.TempDir(), "calcite-server")
	_, err := invoke(t, "provision.install", sdk.ServerContext{
		Directory:     dir,
		Version:       "26.4.1",
		Port:          25565,
		Configuration: map[string]any{"loader": "calcite", "version": "26.4.1"},
		Consent:       []sdk.ConsentReceipt{{ID: "minecraft-eula", Version: "current", UserID: "fixture-user", AcceptedAt: "2026-12-29T00:00:00Z"}},
	})
	if err != nil {
		t.Fatal(err)
	}

	calciteProps, err := os.ReadFile(filepath.Join(dir, "calcite.properties"))
	if err != nil {
		t.Fatal(err)
	}
	text := string(calciteProps)
	for _, want := range []string{"hot-restart=false", "crash-guard=false", "auto-update=off"} {
		if !strings.Contains(text, want) {
			t.Fatalf("calcite.properties missing %q: %s", want, text)
		}
	}

	planVal, err := invoke(t, "execution.plan", sdk.ServerContext{
		Directory:     dir,
		Version:       "26.4.1",
		Port:          25565,
		Configuration: map[string]any{"loader": "calcite", "version": "26.4.1"},
	})
	if err != nil {
		t.Fatal(err)
	}
	plan := planVal.(sdk.ExecutionPlan)
	if len(plan.Args) != 1 || plan.Args[0] != "--nogui" {
		t.Fatalf("unexpected calcite execution plan: %#v", plan)
	}
}

func TestServerCapabilitiesReflectsAddonSupportPerLoader(t *testing.T) {
	for _, tc := range []struct {
		loader     string
		wantAddons bool
	}{
		{loader: "vanilla", wantAddons: false},
		{loader: "calcite", wantAddons: false},
		{loader: "paper", wantAddons: true},
		{loader: "fabric", wantAddons: true},
		{loader: "forge", wantAddons: true},
		{loader: "neoforge", wantAddons: true},
	} {
		t.Run(tc.loader, func(t *testing.T) {
			val, err := invoke(t, "server.capabilities", sdk.ServerContext{
				Configuration: map[string]any{"loader": tc.loader},
			})
			if err != nil {
				t.Fatal(err)
			}
			res, ok := val.(map[string]any)
			if !ok {
				t.Fatalf("unexpected response type %T", val)
			}
			caps, ok := res["capabilities"].(sdk.Capabilities)
			if !ok {
				t.Fatalf("missing capabilities in response: %#v", res)
			}
			if caps.Addons != tc.wantAddons {
				t.Fatalf("loader %s addons = %v, want %v", tc.loader, caps.Addons, tc.wantAddons)
			}
		})
	}
}

func TestAddonManagersCacheIsBounded(t *testing.T) {
	addonManagersMu.Lock()
	savedManagers := addonManagers
	savedUsage := addonManagerUsage
	savedSeq := addonManagerUseSeq
	addonManagers = map[string]*addons.Manager{}
	addonManagerUsage = map[string]uint64{}
	addonManagerUseSeq = 0
	addonManagersMu.Unlock()
	t.Cleanup(func() {
		addonManagersMu.Lock()
		addonManagers = savedManagers
		addonManagerUsage = savedUsage
		addonManagerUseSeq = savedSeq
		addonManagersMu.Unlock()
	})

	dir := t.TempDir()
	for i := range maxCachedAddonManagers + 10 {
		id := fmt.Sprintf("srv-%03d", i)
		c := sdk.ServerContext{ServerID: id, Directory: dir, Configuration: map[string]any{"loader": "fabric"}}
		getAddonManager(c, parseJavaConfig(c), "")
	}
	addonManagersMu.Lock()
	gotLen := len(addonManagers)
	_, oldestPresent := addonManagers["srv-000"]
	_, newestPresent := addonManagers[fmt.Sprintf("srv-%03d", maxCachedAddonManagers+9)]
	addonManagersMu.Unlock()
	if gotLen != maxCachedAddonManagers {
		t.Fatalf("expected bounded cache size %d, got %d", maxCachedAddonManagers, gotLen)
	}
	if oldestPresent || !newestPresent {
		t.Fatalf("expected LRU eviction of oldest entry: oldestPresent=%v newestPresent=%v", oldestPresent, newestPresent)
	}
}

func TestMetricsPropagatesContextCancellation(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := Handle(ctx, "metrics", json.RawMessage(`{"port":25565}`)); err == nil {
		t.Fatal("expected cancelled context error")
	}
}
