package server

import (
	"fmt"
	"strconv"
	"strings"

	"github.com/andre-carbajal/plugin-minecraft-java/internal/jvm"
)

var validGameModes = map[string]bool{
	"survival":  true,
	"creative":  true,
	"adventure": true,
	"spectator": true,
}

var validDifficulties = map[string]bool{
	"peaceful": true,
	"easy":     true,
	"normal":   true,
	"hard":     true,
}

type ServerSettings struct {
	Name                string `json:"name"`
	RAM                 int    `json:"ram"`
	CustomArgs          string `json:"customArgs"`
	Loader              string `json:"loader"`
	Version             string `json:"version"`
	JavaVersion         int    `json:"javaVersion"`
	RequiredJavaVersion int    `json:"requiredJavaVersion"`
	Gamemode            string `json:"gamemode"`
	Difficulty          string `json:"difficulty"`
	MOTD                string `json:"motd"`
	OnlineMode          bool   `json:"onlineMode"`
	SpawnProtection     int    `json:"spawnProtection"`
	PvP                 bool   `json:"pvp"`
	AllowFlight         bool   `json:"allowFlight"`
	EnableCommandBlock  bool   `json:"enableCommandBlock"`
	Hardcore            bool   `json:"hardcore"`
	WhiteList           bool   `json:"whiteList"`
	EnforceWhitelist    bool   `json:"enforceWhitelist"`
	MaxPlayers          int    `json:"maxPlayers"`
	ViewDistance        int    `json:"viewDistance"`
	SimulationDistance  int    `json:"simulationDistance"`
}

func validateSettings(next ServerSettings) error {
	name := strings.TrimSpace(next.Name)
	if name == "" {
		return fmt.Errorf("name is required")
	}
	if len([]rune(name)) < 3 {
		return fmt.Errorf("server name must be at least 3 characters")
	}
	if next.RAM < 512 || next.RAM > 262144 {
		return fmt.Errorf("ram must be between 512 and 262144 MB")
	}
	if !jvm.IsSupportedJavaVersion(next.JavaVersion) {
		return fmt.Errorf("invalid java version")
	}

	gamemode := strings.ToLower(strings.TrimSpace(next.Gamemode))
	if !validGameModes[gamemode] {
		return fmt.Errorf("invalid gamemode")
	}
	difficulty := strings.ToLower(strings.TrimSpace(next.Difficulty))
	if !validDifficulties[difficulty] {
		return fmt.Errorf("invalid difficulty")
	}
	if next.SpawnProtection < 0 {
		return fmt.Errorf("spawn-protection must be greater than or equal to 0")
	}

	if next.MaxPlayers < 1 || next.MaxPlayers > 1000 {
		return fmt.Errorf("max-players must be between 1 and 1000")
	}
	if next.ViewDistance < 2 || next.ViewDistance > 32 {
		return fmt.Errorf("view-distance must be between 2 and 32")
	}
	if next.SimulationDistance < 2 || next.SimulationDistance > 32 {
		return fmt.Errorf("simulation-distance must be between 2 and 32")
	}
	return nil
}

func formatBool(value bool) string {
	if value {
		return "true"
	}
	return "false"
}

func parseBoolOrDefault(value string, fallback bool) bool {
	normalized := strings.TrimSpace(strings.ToLower(value))
	if normalized == "true" {
		return true
	}
	if normalized == "false" {
		return false
	}
	return fallback
}

func parseIntOrDefault(value string, fallback int) int {
	parsed, err := strconv.Atoi(strings.TrimSpace(value))
	if err != nil {
		return fallback
	}
	return parsed
}
