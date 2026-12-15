# CRAFTMIND nova

**English** · [Русский](README.ru.md) · [Roadmap](ROADMAP.md) · [Changelog](CHANGELOG.md) · [Privacy](PRIVACY.md)

An independent launcher for **Minecraft: Java Edition**. Create isolated instances, prepare the required Java runtime and launch Minecraft's built-in demo. The longer-term goal is to [choose mods first](ROADMAP.md#build-a-pack-from-the-players-mod-list) and find a compatible game version and loader from that list.

**[Download the Windows x64 launcher](https://github.com/werder614-sys/CraftMind-Nova/releases/latest/download/CraftMind-Nova.exe)** · [Latest release and checksums](https://github.com/werder614-sys/CraftMind-Nova/releases/latest) · [Linux x64](https://github.com/werder614-sys/CraftMind-Nova/releases/latest/download/CraftMind-Nova-linux-x64)

> **v0.3.0 · Launch Engine checkpoint**
>
> This build supports local nicknames in demo mode. Microsoft sign-in is pending API approval. An offline nickname does not grant game ownership, a full session or multiplayer access.

## Install and run

1. Download **CraftMind-Nova.exe** from the release assets and save it in a writable location. If needed, compare its SHA-256 with `SHA256SUMS.txt` from the same release. The portable EXE needs no installer or administrator privileges. It is unsigned.
2. Open the EXE. The Russian interface opens in your default web browser. **WebView2 is not required.** HTML, CSS, JavaScript and icons are embedded. The executable starts an HTTP server bound to `127.0.0.1` on a random port.
3. Choose a writable **Папка данных** (data folder). For an existing installation, select the folder containing `instances`, `assets` and `versions`. For a first install, keep **Nova Test**, Minecraft **1.21.1**, Fabric **0.16.10**, Fabric API and Sodium, then choose **Установить сборку**. Wait for **Файлы установлены**.
4. In **Мои сборки**, enter an offline nickname of 3–16 ASCII letters, digits or underscores. The default heap is up to 4,096 MiB, limited by available memory. Leave the Java path blank to detect or download Java, or specify the trusted Java home or executable in the Java section.
5. Choose **Проверить** to prepare the instance without starting Minecraft, or **Играть** to launch the demo. These actions read the saved instance. The form on the left installs files or checks an existing installation for missing downloads.
6. See **Журнал и игровая консоль** for progress and process output. Save your world before closing Minecraft. **Остановить игру** requests shutdown and can terminate an unresponsive process after 15 seconds. Choose **Завершить** to stop the launcher. Closing the tab alone leaves the local server running.

The first setup requires internet access. Installation and catalog refreshes contact providers. A prepared instance can reuse verified files without a fresh catalog lookup on Play. The game, loaders and mods may make independent network requests.

On **Linux x64**, install a desktop browser and `xdg-open`, mark `CraftMind-Nova-linux-x64` executable and run it. A graphics driver compatible with your Minecraft version is required. The optional `-no-browser` flag prints the local address for a terminal session.

## Tested game configurations

The following **Minecraft 1.21.1** configurations reached the demo main menu on Linux x64 using Java **21.0.13.1**. Each game process then exited with code 0. Verification used the launch engine and a private software-rendered display. These results cover the listed versions only.

| Configuration | Version | Source and installation |
| --- | --- | --- |
| Vanilla | 1.21.1 | Mojang version manifest, client, libraries and assets |
| Fabric | 0.16.10 | Fabric Meta profile with Fabric API 0.116.19+1.21.1 and Sodium 0.8.15+mc1.21.1 from Modrinth |
| Quilt | 0.30.0 | Quilt Meta profile and Maven libraries |
| Forge | 52.1.21 | Official client installer in a temporary directory |
| NeoForge | 21.1.268 | Official client installer with patched, remapped and resource jars |

Forge and NeoForge installation in the test environment used a separate Java copy that trusted the environment's HTTPS proxy certificate. TLS verification stayed enabled. On filtered networks the installer may need a trusted local Java installation. A successful file check or JVM start alone does not prove that the game reached its menu.

## Architecture and data

The backend uses Go and its standard library. The local browser UI uses plain HTML, CSS and JavaScript. Game and mod files are downloaded from providers and are not bundled in the executables.

| Component | Responsibility |
| --- | --- |
| [cmd/gui](cmd/gui) | Embedded UI, local HTTP API, one active task at a time, progress, cancellation and console |
| [install](install) | Provider catalogs, instance records, inherited profiles, loader installers, bounded downloads, hash checks, atomic writes and cache repair |
| [internal/javaruntime](internal/javaruntime) | Probe local Java and manual paths, validate the required major version and architecture. The installer provisions matching Mojang runtimes on Windows and Linux x64 |
| [internal/launch](internal/launch) | Platform rules, classpath, native libraries, JVM and game arguments, heap limits, working directory, process shutdown, exit codes and new crash reports |
| [internal/auth](internal/auth) · [internal/logsafe](internal/logsafe) | Local demo identity, future account interfaces and filtering of launcher logs |
| [core](core) · [cmd/craftmind](cmd/craftmind) | Command-line Modrinth search, file installation and ranking of declared game and loader targets |

Windows reuses `C:\Craftmind\NovaData` when present. Otherwise it defaults to `%LOCALAPPDATA%\Craftmind\NovaData`. Linux defaults to `~/Craftmind/NovaData`. Shared downloads live in `assets/`, `libraries/`, `versions/`, `runtimes/` and `cache/`. Each `instances/<name>/` has its own mods, saves, config, resource packs, logs and crash reports. Back up existing worlds and settings before upgrading. Keep manually changed mod jars safe when resolving an installer conflict.

## Build and test

Use **Go 1.25 or newer**. CI pins Go 1.27.5. No frontend package manager or external Go modules are required. Run these commands from the repository root.

```sh
go test ./...
go vet ./...
go run ./cmd/gui
```

Build on Windows x64, or set `GOOS=windows` and `GOARCH=amd64` when cross-compiling.

```sh
go build -trimpath -buildvcs=false -ldflags="-s -w -H windowsgui" -o CraftMind-Nova.exe ./cmd/gui
go build -trimpath -buildvcs=false -ldflags="-s -w" -o craftmind-cli.exe ./cmd/craftmind
```

For Linux x64, run `go build -trimpath -buildvcs=false -ldflags="-s -w" -o CraftMind-Nova-linux-x64 ./cmd/gui`. [GitHub Actions](https://github.com/werder614-sys/CraftMind-Nova/actions/workflows/verify.yml) runs tests and package checks on both systems and the race detector on Linux. Tests use synthetic provider data and local child processes. They do not authenticate a Minecraft account.

The optional CLI accepts `search sodium`, `versions sodium`, `catalog`, `demo ROOT`, `install ROOT MC` and `loader ROOT MC LOADER VERSION`. Its `demo` command downloads sample files. Pipe [demo.json](demo.json) to the CLI without arguments to try the target analyzer.

## Known limitations and future work

- Live Microsoft OAuth, Xbox Live, XSTS, Minecraft Services, entitlement checks, profile retrieval and secure refresh-token storage remain pending. Only the built-in demo is available.
- Full interactive Windows gameplay and the complete click-through from browser to game were not verified for this checkpoint. The Linux menu tests were separate from automated UI checks.
- Legacy profiles, unfamiliar JVM options and unsupported installer formats can be rejected. The loader catalog is broader than the test matrix. Java download support targets x64 Windows and Linux.
- The mods-first builder, recursive dependency solver, pack import/export, CurseForge integration and native desktop shell are [planned](ROADMAP.md). The CLI analyzer evaluates declared targets only.

## History and independence

v0.3.0 builds on `v0.2.4-reconstructed.1`. The [original v0.2.0 Go source archive](archive/Craftmind-Nova-Go-v0.2.0-source.zip) and its [SHA-256](archive/Craftmind-Nova-Go-v0.2.0-source.zip.sha256) are preserved. The original v0.2.4 source remains unavailable.

CRAFTMIND nova is independent and is not affiliated with or endorsed by Mojang Studios or Microsoft. No project license has been selected. The Minecraft EULA, Minecraft Usage Guidelines and individual mod licenses apply to their respective content.
