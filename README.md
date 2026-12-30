# NaviServer Minecraft Java Plugin

Official Minecraft: Java Edition game plugin for [NaviServer](https://github.com/andre-carbajal/NaviServer), built on [`naviserver-plugin-sdk`](https://github.com/andre-carbajal/naviserver-plugin-sdk).

## Features

- **Loaders**: Vanilla, Paper, Fabric, Forge, NeoForge, and Calcite provisioning and version updates.
- **Managed JVM**: Automatic Adoptium Temurin JRE resolution and installation per Minecraft version.
- **Add-ons**: Modrinth and CurseForge search, dependency preview, installation, updates, and disable/delete management.
- **Server Settings & Backups**: `server.properties` management, online backup hooks (`save-off`/`save-all flush`/`save-on`), and restore preparation.
- **Metrics & Players**: Live Java server status ping via `go-mcstatus`.
- **Creation UI**: Embedded `create.html` and loader icon assets.

## CLI Usage

```bash
# Print plugin manifest JSON
go run ./cmd/minecraft-java --manifest

# Export creation UI (create.html)
go run ./cmd/minecraft-java --write-ui ./out

# Export icon assets (assets/minecraft-java.png, assets/loaders/*.webp)
go run ./cmd/minecraft-java --write-assets ./out

# Run stdio JSON-RPC plugin server (default)
go run ./cmd/minecraft-java
```

## Building with Version Override

```bash
go build -trimpath \
  -ldflags "-s -w -X github.com/andre-carbajal/plugin-minecraft-java/internal/java.PluginVersion=1.1.0" \
  -o minecraft-java ./cmd/minecraft-java
```

## Development

```bash
go test -count=1 ./...
go vet ./...
```

## License

MIT — see [LICENSE](LICENSE).
