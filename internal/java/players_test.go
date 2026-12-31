package java

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync/atomic"
	"testing"

	sdk "github.com/andre-carbajal/naviserver-plugin-sdk"
)

func TestPlayersManifestContributionAndHTML(t *testing.T) {
	m := Manifest()
	if err := sdk.ValidateManifest(m); err != nil {
		t.Fatalf("manifest invalid: %v", err)
	}
	var playersUI *sdk.UIContribution
	for i := range m.UI {
		if m.UI[i].ID == "players" {
			playersUI = &m.UI[i]
			break
		}
	}
	if playersUI == nil {
		t.Fatal("missing players UI contribution")
	}
	if playersUI.Scope != "server" || playersUI.TypeID != ID || playersUI.Path != "players.html" || playersUI.Placement != "after:console" || playersUI.Icon != "users" {
		t.Fatalf("unexpected players contribution: %+v", *playersUI)
	}
	if playersUI.Titles["en"] != "Players" || playersUI.Titles["es"] != "Jugadores" {
		t.Fatalf("expected localized tab titles, got %+v", playersUI.Titles)
	}
	if !slices.Contains(playersUI.RequiresCapabilities, "players") {
		t.Fatalf("expected players capability gate: %+v", playersUI.RequiresCapabilities)
	}
	for _, token := range []string{"naviserver:init", "naviserver:ready", "naviserver:locale", "players.state", "Gestión de jugadores", "Player Management", "data:image/svg+xml", "var(--border-color)"} {
		if !strings.Contains(string(PlayersHTML), token) {
			t.Fatalf("players.html missing %q", token)
		}
	}
	if strings.Contains(string(PlayersHTML), "var(--border)") {
		t.Fatal("players.html must use var(--border-color), not undefined var(--border)")
	}
	if strings.Contains(string(PlayersHTML), "innerHTML") {
		t.Fatal("players.html must not use innerHTML")
	}
}

func TestPlayersStateReadsFilesAndCachesAvatars(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "server.properties"), []byte("max-players=42\nwhite-list=true\n"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, opsJSONFile), []byte(`[{"uuid":"8667ba71-b85a-4004-af54-457a9734eed7","name":"Steve","level":4}]`), 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, whitelistJSONFile), []byte(`[{"uuid":"069a79f4-44e9-4726-a5be-fca90e38aaf5","name":"Notch"}]`), 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, bannedPlayersFile), []byte(`[{"name":"Griefer","reason":"griefing"}]`), 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, bannedIPsFile), []byte(`[{"ip":"192.0.2.55","reason":"spam"}]`), 0600); err != nil {
		t.Fatal(err)
	}

	var hits atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		hits.Add(1)
		w.Header().Set("Content-Type", "image/png")
		_, _ = w.Write([]byte{0x89, 'P', 'N', 'G', 0x0d, 0x0a, 0x1a, 0x0a})
	}))
	defer srv.Close()

	prevURL := avatarBaseURL
	prevClient := avatarHTTPClient
	avatarBaseURL = srv.URL
	avatarHTTPClient = srv.Client()
	avatarCacheMu.Lock()
	clear(avatarCache)
	avatarCacheMu.Unlock()
	t.Cleanup(func() {
		avatarBaseURL = prevURL
		avatarHTTPClient = prevClient
	})

	payload, _ := json.Marshal(map[string]any{
		"serverId":    "srv-1",
		"directory":   dir,
		"status":      "STOPPED",
		"permissions": map[string]any{"canWriteConsole": false},
	})
	rawRes, err := Handle(context.Background(), "players.state", payload)
	if err != nil {
		t.Fatalf("players.state failed: %v", err)
	}
	res := rawRes.(playerStateResponse)
	if res.MaxPlayers != 42 || !res.WhitelistEnabled || res.CanModerate {
		t.Fatalf("unexpected state metadata: %+v", res)
	}
	if len(res.Operators) != 1 || len(res.Whitelist) != 1 || len(res.BannedPlayers) != 1 || len(res.BannedIPs) != 1 {
		t.Fatalf("unexpected player lists: %+v", res)
	}
	if !strings.HasPrefix(res.Avatars["8667ba71-b85a-4004-af54-457a9734eed7"], "data:image/png;base64,") {
		t.Fatalf("expected PNG data URI avatar, got %+v", res.Avatars)
	}
	firstHits := hits.Load()
	if _, err := Handle(context.Background(), "players.state", payload); err != nil {
		t.Fatalf("second players.state failed: %v", err)
	}
	if hits.Load() != firstHits {
		t.Fatalf("expected avatar cache hit without extra HTTP requests (%d != %d)", hits.Load(), firstHits)
	}
}

func TestPlayerMutationsEnforcePermissionsValidationAndFiles(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "server.properties"), []byte("white-list=false\n"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, whitelistJSONFile), []byte(`[{"uuid":"069a79f4-44e9-4726-a5be-fca90e38aaf5","name":"Notch"},{"name":"Alex"}]`), 0600); err != nil {
		t.Fatal(err)
	}
	playerUUID := "8667ba71-b85a-4004-af54-457a9734eed7"
	playerdataDir := filepath.Join(dir, "world", "playerdata")
	if err := os.MkdirAll(playerdataDir, 0700); err != nil {
		t.Fatal(err)
	}
	datFile := filepath.Join(playerdataDir, playerUUID+".dat")
	if err := os.WriteFile(datFile, []byte("nbt"), 0600); err != nil {
		t.Fatal(err)
	}

	var sent []string
	prevSend := sendPlayerCommand
	sendPlayerCommand = func(_ context.Context, _ string, command string) error {
		sent = append(sent, command)
		return nil
	}
	t.Cleanup(func() { sendPlayerCommand = prevSend })

	call := func(method, status string, canWrite bool, params any) (any, error) {
		raw, _ := json.Marshal(map[string]any{
			"serverId":    "srv-1",
			"directory":   dir,
			"status":      status,
			"permissions": map[string]any{"canWriteConsole": canWrite},
			"params":      params,
		})
		return Handle(context.Background(), method, raw)
	}

	for _, method := range []string{"players.whitelist.toggle", "players.whitelist.add", "players.whitelist.remove", "players.command", "players.pardon", "players.delete-data"} {
		if _, err := call(method, "RUNNING", false, map[string]any{}); err == nil {
			t.Fatalf("%s allowed without console write permission", method)
		}
	}

	// Offline whitelist toggle + offline whitelist.json removal
	if _, err := call("players.whitelist.toggle", "STOPPED", true, map[string]any{"enabled": true}); err != nil {
		t.Fatalf("offline whitelist toggle failed: %v", err)
	}
	propsRaw, _ := os.ReadFile(filepath.Join(dir, "server.properties"))
	if !strings.Contains(string(propsRaw), "white-list=true") {
		t.Fatalf("expected white-list=true in server.properties, got %q", string(propsRaw))
	}
	if _, err := call("players.whitelist.remove", "STOPPED", true, map[string]any{"name": "Notch", "uuid": "069a79f4-44e9-4726-a5be-fca90e38aaf5"}); err != nil {
		t.Fatalf("offline whitelist remove failed: %v", err)
	}
	remaining := readJSONSlice[whitelistEntry](filepath.Join(dir, whitelistJSONFile))
	if len(remaining) != 1 || remaining[0].Name != "Alex" {
		t.Fatalf("unexpected remaining whitelist entries: %+v", remaining)
	}

	// Command injection & validation checks
	for _, badTarget := range []string{"", "bad name", "ok\nstop", "too_long_minecraft_username"} {
		if _, err := call("players.command", "RUNNING", true, map[string]any{"action": "kick", "target": badTarget}); err == nil {
			t.Fatalf("accepted invalid player target %q", badTarget)
		}
	}
	if _, err := call("players.command", "STOPPED", true, map[string]any{"action": "kick", "target": "Steve"}); err == nil {
		t.Fatal("accepted console command while server stopped")
	}

	// Online commands & pardon
	if _, err := call("players.whitelist.toggle", "RUNNING", true, map[string]any{"enabled": false}); err != nil {
		t.Fatal(err)
	}
	if _, err := call("players.whitelist.add", "RUNNING", true, map[string]any{"name": "Steve"}); err != nil {
		t.Fatal(err)
	}
	if _, err := call("players.command", "RUNNING", true, map[string]any{"action": "op", "target": "Steve"}); err != nil {
		t.Fatal(err)
	}
	if _, err := call("players.pardon", "RUNNING", true, map[string]any{"kind": "ip", "target": "192.0.2.55"}); err != nil {
		t.Fatal(err)
	}
	if _, err := call("players.pardon", "RUNNING", true, map[string]any{"kind": "ip", "target": "not-an-ip"}); err == nil {
		t.Fatal("accepted invalid IP")
	}

	expectedCmds := []string{"whitelist off", "whitelist add Steve", "op Steve", "pardon-ip 192.0.2.55"}
	if !slices.Equal(sent, expectedCmds) {
		t.Fatalf("sent commands %v, want %v", sent, expectedCmds)
	}

	// Delete playerdata
	if _, err := call("players.delete-data", "STOPPED", true, map[string]any{"uuid": "../evil"}); err == nil {
		t.Fatal("accepted traversal UUID")
	}
	if _, err := call("players.delete-data", "STOPPED", true, map[string]any{"uuid": playerUUID}); err != nil {
		t.Fatalf("deleteData failed: %v", err)
	}
	if _, err := os.Stat(datFile); !os.IsNotExist(err) {
		t.Fatalf("expected playerdata file removed, stat err=%v", err)
	}
}
