package iconassets

import (
	"embed"
	"path/filepath"

	sdk "github.com/andre-carbajal/naviserver-plugin-sdk"
)

const Java = "minecraft-java.png"

var JavaLoaders = []string{"vanilla.webp", "paper.webp", "fabric.webp", "forge.webp", "neoforge.webp", "calcite.webp"}

func JavaLoaderResourcePaths() []string {
	paths := make([]string, len(JavaLoaders))
	for i, name := range JavaLoaders {
		paths[i] = "assets/loaders/" + name
	}
	return paths
}

//go:embed minecraft-java.png loaders/*.webp
var files embed.FS

func WriteJava(directory string) error {
	return sdk.WriteEmbeddedFS(files, filepath.Join(directory, "assets"))
}
