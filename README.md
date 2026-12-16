# CRAFTMIND nova

**English** · [Русский](README.ru.md) · [Roadmap](ROADMAP.md) · [Changelog](CHANGELOG.md) · [Privacy](PRIVACY.md)

An independent launcher for **Minecraft: Java Edition**. Create isolated instances, prepare the required Java runtime and launch Minecraft's built-in demo. The longer-term goal is to [choose mods first](ROADMAP.md#build-a-pack-from-the-players-mod-list) and find a compatible game version and loader from that list.

**[Download for Windows x64](https://github.com/werder614-sys/CraftMind-Nova/releases/download/v0.3.1/CraftMind-Nova.exe)** · [Linux x64](https://github.com/werder614-sys/CraftMind-Nova/releases/download/v0.3.1/CraftMind-Nova-linux-x64) · [Latest release](https://github.com/werder614-sys/CraftMind-Nova/releases/latest) · [SHA-256](https://github.com/werder614-sys/CraftMind-Nova/releases/download/v0.3.1/SHA256SUMS.txt) · [Desktop architecture](docs/DESKTOP.md)

> **[v0.3.1 · Wails desktop](https://github.com/werder614-sys/CraftMind-Nova/releases/tag/v0.3.1)**
>
> Nova opens in its own window. To reuse an existing installation, select the same data folder. The [v0.3.0 browser version](https://github.com/werder614-sys/CraftMind-Nova/releases/tag/v0.3.0) remains available.
>
> Microsoft sign-in is pending API approval. A local nickname selects the built-in demo. It grants no full game session or multiplayer access.

## Install and run

1. **Windows x64** · Download [CraftMind-Nova.exe](https://github.com/werder614-sys/CraftMind-Nova/releases/download/v0.3.1/CraftMind-Nova.exe) to a writable folder. This unsigned portable file contains the interface and icons. The command-line tool is optional. You can compare the executable's SHA-256 with [SHA256SUMS.txt](https://github.com/werder614-sys/CraftMind-Nova/releases/download/v0.3.1/SHA256SUMS.txt).
2. Open **CraftMind-Nova.exe**. Windows requires the [Microsoft Edge WebView2 Runtime](https://developer.microsoft.com/microsoft-edge/webview2/), usually installed on current Windows systems. If it is missing, install or update the Evergreen Runtime before starting the launcher. Nova runs as a standard user. The desktop window needs no separate browser, local HTTP listener or Node.js.
3. Choose a writable **Папка данных** (data folder). For an existing installation, select the folder containing `instances`, `assets` and `versions`. For a first install, keep **Nova Test**, Minecraft **1.21.1**, Fabric **0.16.10**, Fabric API and Sodium, then choose **Установить сборку**. Wait for **Файлы установлены**.
4. In **Мои сборки**, enter an offline nickname of 3–16 ASCII letters, digits or underscores. The default heap is up to 4,096 MiB, limited by available memory. Leave the Java path blank to detect or download Java, or specify the trusted Java home or executable in the Java section.
5. Choose **Проверить** to prepare the instance without starting Minecraft, or **Играть** to launch the demo. These actions read the saved instance. The form on the left installs files or checks an existing installation for missing downloads.
6. **Журнал и игровая консоль** shows progress, console output and the exit code. Save the world before using **Остановить игру**. After confirmation this action requests a clean shutdown and can terminate an unresponsive game after 15 seconds.
7. Close the window or choose **Завершить** to leave Nova. This cancels unfinished preparation and downloads. Once launch has started, Minecraft stays open. Nova keeps a background process to drain output, finish the log and clean up temporary native libraries after Java exits. A new window cannot reconnect to this session. Close the game normally before modifying its instance.

The first setup requires internet access. Installation and catalog refreshes contact providers. A prepared instance can reuse verified files without a fresh catalog lookup on Play. The game, loaders and mods may make independent network requests.

On **Linux x64**, install GTK 3 and WebKitGTK 4.1, download [CraftMind-Nova-linux-x64](https://github.com/werder614-sys/CraftMind-Nova/releases/download/v0.3.1/CraftMind-Nova-linux-x64) and give it execute permission. Use a graphical session with a compatible OpenGL driver for Minecraft.

## Tested game configurations

The earlier **v0.3.0** launch engine reached the demo menu on Linux x64 with Java **21.0.13.1** for each configuration below. The Wails migration reused those five installations through the new **Check** binding without downloading files or changing instance records. A separate Linux test invoked **Play** for Nova Test, called the window close handlers after Fabric became active, then observed the Minecraft demo menu and a normal exit with code 0.

| Configuration | Version | Source and installation |
| --- | --- | --- |
| Vanilla | 1.21.1 | Mojang version manifest, client, libraries and assets |
| Fabric | 0.16.10 | Fabric Meta profile with Fabric API 0.116.19+1.21.1 and Sodium 0.8.15+mc1.21.1 from Modrinth |
| Quilt | 0.30.0 | Quilt Meta profile and Maven libraries |
| Forge | 52.1.21 | Official client installer in a temporary directory |
| NeoForge | 21.1.268 | Official client installer with patched, remapped and resource jars |

Forge and NeoForge installation in the test environment used a separate Java copy that trusted the environment's HTTPS proxy certificate. TLS verification stayed enabled. On filtered networks the installer may need a trusted local Java installation. A successful file check or JVM start alone does not prove that the game reached its menu.

## Architecture and data

Wails v2.17.3 hosts the embedded HTML, CSS and JavaScript. The frontend calls typed Go methods and listens for job snapshots. All provider access stays in Go. The [desktop architecture](docs/DESKTOP.md) covers the bindings, event ordering, process ownership and tests.

| Component | Responsibility |
| --- | --- |
| [cmd/gui](cmd/gui) | Native window, Wails lifecycle, bindings and the confirmation dialog for stopping a game |
| [cmd/gui/frontend](cmd/gui/frontend) | Shared UI state, native adapter, catalog, library, Java settings, actions, progress and console |
| [internal/launcher](internal/launcher) | Operation coordination, background work, cancellation, progress snapshots, error messages and window shutdown |
| [install](install) | Provider catalogs, instance records, inherited profiles, loader installers, bounded downloads, hash checks, atomic writes and cache repair |
| [internal/javaruntime](internal/javaruntime) | Probe local Java and manual paths, validate the required major version and architecture. The installer provisions matching Mojang runtimes on Windows and Linux x64 |
| [internal/launch](internal/launch) | Platform rules, classpath, native libraries, JVM and game arguments, heap limits, working directory, process shutdown, exit codes and new crash reports |
| [internal/auth](internal/auth) · [internal/logsafe](internal/logsafe) | Local demo identity, future account interfaces and filtering of launcher logs |
| [core](core) · [cmd/craftmind](cmd/craftmind) | Command-line Modrinth search, file installation and ranking of declared game and loader targets |

Windows reuses `C:\Craftmind\NovaData` when present. Otherwise it defaults to `%LOCALAPPDATA%\Craftmind\NovaData`. Linux defaults to `~/Craftmind/NovaData`. Shared downloads live in `assets/`, `libraries/`, `versions/`, `runtimes/` and `cache/`. Each `instances/<name>/` has its own mods, saves, config, resource packs, logs and crash reports. Back up existing worlds and settings before upgrading. Keep manually changed mod jars safe when resolving an installer conflict.

## Build and test

Use **Go 1.26 or newer** for Wails v2.17.3. CI pins Go 1.27.5. Run commands from the repository root. Go embeds the frontend modules directly. The Wails CLI and a JavaScript package installation are optional. Node.js is used only for the frontend tests.

```sh
go mod download
go mod verify
go test ./...
go vet ./...
node cmd/gui/testdata/frontend.test.js
```

### Windows x64

Run these commands on Windows x64. For a cross-build on Linux, prefix the first command with `GOOS=windows GOARCH=amd64 CGO_ENABLED=0`. The Wails production tags are required. The `wv2runtime.error` policy reports a missing runtime without starting an installer or opening a browser.

```sh
go build -mod=readonly -trimpath -buildvcs=false -tags desktop,production,wv2runtime.error -ldflags="-s -w -H windowsgui" -o CraftMind-Nova.exe ./cmd/gui
go build -trimpath -buildvcs=false -ldflags="-s -w" -o craftmind-cli.exe ./cmd/craftmind
```

Double-click **CraftMind-Nova.exe** to start it.

### Linux x64

On Debian or Ubuntu, install `build-essential`, `pkg-config`, `libgtk-3-dev` and `libwebkit2gtk-4.1-dev`. Enable CGO and use a graphical session.

```sh
CGO_ENABLED=1 go build -mod=readonly -trimpath -buildvcs=false -tags desktop,production,webkit2_41 -ldflags="-s -w" -o CraftMind-Nova-linux-x64 ./cmd/gui
./CraftMind-Nova-linux-x64
```

[GitHub Actions](.github/workflows/verify.yml) runs Go and JavaScript tests, drives an isolated Wails window using fixture metadata, then starts each packaged GUI and checks for a native window, no launcher TCP listener and a clean close. Linux also runs the Go race detector. See [native test instructions](docs/DESKTOP.md#testing).

The optional CLI accepts `search sodium`, `versions sodium`, `catalog`, `demo ROOT`, `install ROOT MC` and `loader ROOT MC LOADER VERSION`. Its `demo` command downloads sample files. Pipe [demo.json](demo.json) to the CLI without arguments to try the target analyzer.

## Known limitations and future work

- Live Microsoft OAuth, Xbox Live, XSTS, Minecraft Services, entitlement checks, profile retrieval and secure refresh-token storage remain pending. Only the built-in demo is available.
- A complete Windows game session and the full sequence from a click inside Wails to the real game menu remain unverified. The native UI and the real Fabric session were tested separately.
- Legacy profiles, unfamiliar JVM options and unsupported installer formats can be rejected. The loader catalog is broader than the test matrix. Java download support targets x64 Windows and Linux.
- The mods-first builder, recursive dependency solver, pack import/export and CurseForge integration are [planned](ROADMAP.md). The CLI analyzer evaluates declared targets only.

## History and independence

v0.3.0 builds on `v0.2.4-reconstructed.1`. The [original v0.2.0 Go source archive](archive/Craftmind-Nova-Go-v0.2.0-source.zip) and its [SHA-256](archive/Craftmind-Nova-Go-v0.2.0-source.zip.sha256) are preserved. The original v0.2.4 source remains unavailable.

CRAFTMIND nova is independent and is not affiliated with or endorsed by Mojang Studios or Microsoft. No project license has been selected. The Minecraft EULA, Minecraft Usage Guidelines and individual mod licenses apply to their respective content.
