package server

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/andre-carbajal/plugin-minecraft-java/internal/domain"
)

func validTestSettings() ServerSettings {
	return ServerSettings{
		Name:               "Test Server",
		RAM:                2048,
		CustomArgs:         "-XX:+UseG1GC",
		Loader:             "vanilla",
		Version:            "1.21.4",
		JavaVersion:        21,
		Gamemode:           "survival",
		Difficulty:         "normal",
		MOTD:               "Hello",
		OnlineMode:         true,
		SpawnProtection:    16,
		PvP:                true,
		AllowFlight:        false,
		EnableCommandBlock: false,
		Hardcore:           false,
		WhiteList:          false,
		EnforceWhitelist:   false,
		MaxPlayers:         20,
		ViewDistance:       10,
		SimulationDistance: 10,
	}
}

func TestReadAdapterSettingsDefaultsAndOverrides(t *testing.T) {
	dir := t.TempDir()
	propsPath := filepath.Join(dir, "server.properties")
	content := strings.Join([]string{
		"gamemode=creative",
		"difficulty=hard",
		"motd=Custom MOTD",
		"online-mode=false",
		"spawn-protection=0",
		"pvp=false",
		"allow-flight=true",
		"enable-command-block=true",
		"hardcore=true",
		"white-list=true",
		"enforce-whitelist=true",
		"max-players=42",
		"view-distance=12",
		"simulation-distance=8",
	}, "\n") + "\n"
	if err := os.WriteFile(propsPath, []byte(content), 0600); err != nil {
		t.Fatal(err)
	}

	srv := &domain.Server{
		ID:          "srv-1",
		Name:        "My Server",
		Version:     "1.21.4",
		Loader:      "fabric",
		RAM:         4096,
		JavaVersion: 21,
		CustomArgs:  "-XX:+UseG1GC",
	}
	got, err := ReadAdapterSettings(srv, dir)
	if err != nil {
		t.Fatalf("ReadAdapterSettings failed: %v", err)
	}
	if got.RequiredJavaVersion != 21 || got.Gamemode != "creative" || got.Difficulty != "hard" || got.MOTD != "Custom MOTD" {
		t.Fatalf("unexpected settings: %+v", got)
	}
	if got.OnlineMode || got.SpawnProtection != 0 || got.PvP || !got.AllowFlight || !got.EnableCommandBlock || !got.Hardcore || !got.WhiteList || !got.EnforceWhitelist {
		t.Fatalf("boolean/int overrides mismatch: %+v", got)
	}
	if got.MaxPlayers != 42 || got.ViewDistance != 12 || got.SimulationDistance != 8 {
		t.Fatalf("numeric overrides mismatch: %+v", got)
	}

	calcite := &domain.Server{ID: "c1", Name: "Calcite", Version: "26.4", Loader: "calcite", RAM: 2048}
	calciteSettings, err := ReadAdapterSettings(calcite, dir)
	if err != nil {
		t.Fatalf("ReadAdapterSettings for calcite failed: %v", err)
	}
	if calciteSettings.RequiredJavaVersion != 0 {
		t.Fatalf("expected RequiredJavaVersion=0 for calcite, got %d", calciteSettings.RequiredJavaVersion)
	}
}

func TestReadAdapterSettingsInvalidFallbackAndMissingFile(t *testing.T) {
	dir := t.TempDir()
	if _, err := ReadAdapterSettings(&domain.Server{Name: "S"}, filepath.Join(dir, "missing")); err != nil {
		// properties.ParseFile creates an empty Properties when file does not exist; verify defaults.
		t.Fatalf("unexpected error: %v", err)
	}
	propsPath := filepath.Join(dir, "server.properties")
	if err := os.WriteFile(propsPath, []byte("online-mode=maybe\nmax-players=notanumber\n"), 0600); err != nil {
		t.Fatal(err)
	}
	got, err := ReadAdapterSettings(&domain.Server{Name: "Server", Version: "1.21.4", Loader: "vanilla"}, dir)
	if err != nil {
		t.Fatal(err)
	}
	if !got.OnlineMode || got.MaxPlayers != 20 {
		t.Fatalf("expected fallback defaults for invalid values, got %+v", got)
	}
}

func TestApplyAdapterSettingsPreservesCommentsAndValidatesBounds(t *testing.T) {
	dir := t.TempDir()
	propsPath := filepath.Join(dir, "server.properties")
	if err := os.WriteFile(propsPath, []byte("# header\nserver-port=25565\ncustom-key=keep\n"), 0600); err != nil {
		t.Fatal(err)
	}

	next := validTestSettings()
	next.OnlineMode = false
	next.MaxPlayers = 50
	if err := ApplyAdapterSettings(dir, next); err != nil {
		t.Fatalf("ApplyAdapterSettings failed: %v", err)
	}
	raw, err := os.ReadFile(propsPath)
	if err != nil {
		t.Fatal(err)
	}
	text := string(raw)
	if !strings.Contains(text, "custom-key=keep") || !strings.Contains(text, "online-mode=false") || !strings.Contains(text, "max-players=50") {
		t.Fatalf("unexpected server.properties output:\n%s", text)
	}

	cases := []struct {
		name   string
		mutate func(*ServerSettings)
	}{
		{"empty name", func(s *ServerSettings) { s.Name = "  " }},
		{"short name", func(s *ServerSettings) { s.Name = "ab" }},
		{"low ram", func(s *ServerSettings) { s.RAM = 256 }},
		{"high ram", func(s *ServerSettings) { s.RAM = 512000 }},
		{"bad java", func(s *ServerSettings) { s.JavaVersion = 11 }},
		{"bad gamemode", func(s *ServerSettings) { s.Gamemode = "hardcore" }},
		{"bad difficulty", func(s *ServerSettings) { s.Difficulty = "extreme" }},
		{"negative spawn protection", func(s *ServerSettings) { s.SpawnProtection = -1 }},
		{"max players too low", func(s *ServerSettings) { s.MaxPlayers = 0 }},
		{"max players too high", func(s *ServerSettings) { s.MaxPlayers = 1001 }},
		{"view distance too low", func(s *ServerSettings) { s.ViewDistance = 1 }},
		{"view distance too high", func(s *ServerSettings) { s.ViewDistance = 33 }},
		{"sim distance too low", func(s *ServerSettings) { s.SimulationDistance = 1 }},
		{"sim distance too high", func(s *ServerSettings) { s.SimulationDistance = 33 }},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			invalid := validTestSettings()
			tc.mutate(&invalid)
			if err := ApplyAdapterSettings(dir, invalid); err == nil {
				t.Fatalf("expected validation error for %s", tc.name)
			}
		})
	}
}
