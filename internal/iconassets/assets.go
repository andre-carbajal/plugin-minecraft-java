package iconassets

import (
	"embed"
	"os"
	"path/filepath"
)

const Java = "minecraft-java.png"

var JavaLoaders = []string{"vanilla.webp", "paper.webp", "fabric.webp", "forge.webp", "neoforge.webp"}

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
	if err := writeAsset(directory, Java, filepath.Join("assets", Java)); err != nil {
		return err
	}
	for _, name := range JavaLoaders {
		if err := writeAsset(directory, "loaders/"+name, filepath.Join("assets", "loaders", name)); err != nil {
			return err
		}
	}
	return nil
}

func writeAsset(directory, embedPath, relTarget string) error {
	data, err := files.ReadFile(embedPath)
	if err != nil {
		return err
	}
	target := filepath.Join(directory, relTarget)
	if err := os.MkdirAll(filepath.Dir(target), 0755); err != nil {
		return err
	}
	return os.WriteFile(target, data, 0644)
}
