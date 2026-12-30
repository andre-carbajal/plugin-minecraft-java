package main

import (
	sdk "github.com/andre-carbajal/naviserver-plugin-sdk"
	"github.com/andre-carbajal/plugin-minecraft-java/internal/iconassets"
	adapter "github.com/andre-carbajal/plugin-minecraft-java/internal/java"
)

func main() {
	sdk.RunCLI(sdk.CLIOptions{
		Manifest:    adapter.Manifest,
		Handle:      adapter.Handle,
		WriteAssets: iconassets.WriteJava,
		UIFiles: map[string][]byte{
			"create.html":  adapter.CreationHTML,
			"players.html": adapter.PlayersHTML,
		},
	})
}
