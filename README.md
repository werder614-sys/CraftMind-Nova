# CRAFTMIND nova

**English** · [Русский](README.ru.md) · [Roadmap](ROADMAP.md) · [Changelog](CHANGELOG.md) · [Privacy](PRIVACY.md)

An independent launcher for **Minecraft: Java Edition**. Create separate instances, prepare Java and choose a Microsoft account or Minecraft's built-in demo. In **0.7.0-dev**, [choose mods first](ROADMAP.md#build-a-pack-from-the-players-mod-list) and compare suggested game versions and loaders.

**Preview build** · For automatic analysis, project pages and in-place rebuilds, use the Windows x64 artifact of the feature branch's [verification workflow](https://github.com/werder614-sys/CraftMind-Nova/actions). The stable downloads below contain v0.6.0.

**[Download for Windows x64](https://github.com/werder614-sys/CraftMind-Nova/releases/download/v0.6.0/CraftMind-Nova.exe)** · [Linux x64](https://github.com/werder614-sys/CraftMind-Nova/releases/download/v0.6.0/CraftMind-Nova-linux-x64) · [Latest release](https://github.com/werder614-sys/CraftMind-Nova/releases/latest) · [SHA-256](https://github.com/werder614-sys/CraftMind-Nova/releases/download/v0.6.0/SHA256SUMS.txt) · [Desktop architecture](docs/DESKTOP.md)

> **[v0.6.0 · Collection builder](https://github.com/werder614-sys/CraftMind-Nova/releases/tag/v0.6.0)** lets you classify mods, review dependencies and conflicts and install a confirmed plan in a new instance.
>
> **Verification status** · Provider responses were simulated in automated tests. The live sign-in, licensed game session and multiplayer still need an [owner test](docs/AUTHENTICATION.md#manual-acceptance). The earlier [v0.3.1 desktop release](https://github.com/werder614-sys/CraftMind-Nova/releases/tag/v0.3.1) remains available.

## Install and run

1. **Windows x64** · Download [CraftMind-Nova.exe](https://github.com/werder614-sys/CraftMind-Nova/releases/download/v0.6.0/CraftMind-Nova.exe) to a writable folder. This unsigned portable file contains the interface and icons. The command-line tool is optional. You can compare the executable's SHA-256 with [SHA256SUMS.txt](https://github.com/werder614-sys/CraftMind-Nova/releases/download/v0.6.0/SHA256SUMS.txt).
2. Open **CraftMind-Nova.exe**. Windows requires the [Microsoft Edge WebView2 Runtime](https://developer.microsoft.com/microsoft-edge/webview2/), usually installed on current Windows systems. If it is missing, install or update the Evergreen Runtime before starting the launcher. Nova runs as a standard user. The desktop window needs no separate browser, local HTTP listener or Node.js.
3. Open the gear menu. Choose the data folder containing `instances`, `assets` and `versions` or keep the default. In **Библиотека** (Library) select **Создать сборку**. For a first install, keep **Nova Test**, Minecraft **1.21.1**, Fabric **0.16.10**, Fabric API and Sodium, then choose **Установить сборку**.
4. Open the account menu at the bottom left. Choose **Войти через Microsoft** and finish in the system browser. Nova brings its window back, checks Xbox access and Java Edition entitlements, then shows your Minecraft name, head and access status. If you prefer the built-in demo, choose **Деморежим** and enter 3–16 ASCII letters, digits or underscores.
5. Select an installed card and choose **Проверить** to prepare without starting Minecraft or **Играть** to launch with the selected profile. Both actions check signed-in access online. Leave Java blank for automatic setup or select a trusted executable. The default heap is up to 4,096 MiB, limited by available memory.
6. Expand the status bar above the account. **Журнал и игровая консоль** shows progress, console output and the exit code. Save the world before using **Остановить игру**. After confirmation this action requests a clean shutdown and can terminate an unresponsive game after 15 seconds.
7. Close the window to leave Nova. This cancels unfinished preparation and downloads. Once launch has started, Minecraft stays open. Nova keeps a background process to drain output, finish the log and clean up temporary native libraries after Java exits. A new window cannot reconnect to this session. Close the game normally before modifying its instance.

The first setup requires internet access. Installation and catalog refreshes contact providers. A prepared instance can reuse verified files without a fresh catalog lookup on Play. The game, loaders and mods may make independent network requests.

On **Linux x64**, install GTK 3 and WebKitGTK 4.1, enable a Secret Service keyring for sign-in, download [CraftMind-Nova-linux-x64](https://github.com/werder614-sys/CraftMind-Nova/releases/download/v0.6.0/CraftMind-Nova-linux-x64) and give it execute permission. Use a graphical session with a compatible OpenGL driver for Minecraft.

## Library and Discover

- Select a card in **Библиотека**. A check mark and outline identify the active instance. **Обзор** (Discover) keeps that selection and shows its wishlist count. The bottom **Играть** button launches the selected installation.
- Choose **Создать сборку → Пустой проект** for an empty project. Search mods, packs, resource packs and shaders, set filters and sort results. Use **Добавить в желаемое** to save metadata, then **Желаемое** to view or remove items. Use **Установить** on the project card to prepare the game later.
- For a ready-made pack, open **Обзор → Модпаки**, find a trusted Modrinth pack and click **Установить**. Choose an unused instance name and a release, then confirm. Mods run third-party code with your permissions.
- Supported client `.mrpack` archives use Modrinth CDN URLs for required files and safe relative destinations. External download hosts and unsupported paths are rejected. Optional and server-only files are skipped. Install a new version as a separate instance.
- On Linux we installed [FPS Modpack 2.6](https://modrinth.com/modpack/nJ2Rn3SV/version/RnOABzNk) through Discover and reached the demo menu on Fabric 0.16.7. We also verified independent wishlists across restarts. See the [integration report](docs/DISCOVERY.md).

In the account bar, **Minecraft: Java Edition** appears green for verified access, red for missing access and gray for pending or unknown status.

## Build a collection

**Experimental branch** · [Windows and Linux checks](https://github.com/werder614-sys/CraftMind-Nova/actions?query=branch%3Afix%2Finstall-launch-analysis). Open a successful run and download the Windows x64 artifact. Extract it and run `CraftMind-Nova.exe` with WebView2 installed. See the [acceptance checklist](docs/AUTOMATIC.md#windows-acceptance).

Start with the experience you want. The solver checks cores, integrations and their requirements before choosing loader versions. Create Fabric can appear in its own branch even when Create favors Forge. Use **Подобрать альтернативу** to switch between local and global search. Check every proposed substitution and review unused libraries. A global search does not certify equivalence. The [39-project benchmark](docs/AUTOMATIC.md#measured-run) shows how to read the results.

Retry a stopped installation to reuse verified files and eligible partial transfers. In incomplete automatic results choose **Повторить запрос недостающих данных** to [recover missing metadata](docs/AUTOMATIC.md#incomplete-results-and-retry). Client packs can include safe root files and custom directories. Java follows the game profile and stronger loader requirements. Minecraft 26.2 uses Java 25. For target changes, **Создать отдельную копию** keeps the original installation intact.

1. Create an empty project and add **AppleSkin**, **Sodium** and **Cloth Config API** to its wishlist in Discover.
2. Open **Желаемое**. Drag AppleSkin to Core, Sodium to Optional and Cloth Config API to Library. You can also use each card's selector. The launcher saves roles immediately without downloading mods.
3. Choose **Анализ & сборка**. Compare coverage by role, missing mods, blockers and required dependencies. Unassigned mods are included. Pick **Выбрать и изучить** on any result. To check a specific game and loader version, choose **Ручная конфигурация** and click **Анализировать**.
4. Resolve blockers by pinning a version, changing the target, excluding an item or confirming a replacement. Specify the parent core mods of add-ons and integrations where necessary. A deferred issue prevents installation. Run analysis again after a target change.
5. Click **Посмотреть план установки**, review versions and warnings, choose an unused name and click **Подтвердить установку**. Select the new installation in Library and choose **Играть**. Keep the original project for further edits.

Click a mod title or image in the catalog, wishlist or verdicts to open its description, gallery, versions and dependencies. Change the selected release to review its changelog or specific requirements. **Назад** restores the previous view.

Right-click a library card to play, rename, open its folder or choose **Пересобрать через Wishlist**. Close Minecraft first. The temporary editor starts from installed JARs and keeps the current game and loader by default. Review the diff before applying. Changing the target and replacing external files require additional consent. Backups and recovery instructions are described in [Automatic selection and rebuilds](docs/AUTOMATIC.md).

The [v0.6.0 Linux integration check](docs/BUILDER.md) reached **Minecraft 1.21.1 Demo (Modded)**. Declared metadata and reachable files cannot guarantee runtime compatibility. Evaluate suggested alternatives manually.

## Microsoft accounts

Use a personal Microsoft account with Java Edition access and a Minecraft profile. Enter credentials only on Microsoft's site. Sign-in needs a system browser, a temporary localhost callback and access to Windows Credential Manager or an unlocked Secret Service keyring on Linux. The launcher has no client secret and never asks for your password.

- **Добавить Microsoft-аккаунт** adds another profile. Select a saved name to switch. Nova restores the active account on startup and renews expiring sessions when needed.
- **Обновить профиль** checks the license again and reloads the name, skin, model and active cape. **Войти снова** requires the same Minecraft UUID.
- **Выйти** removes the saved credential on this device. **Удалить** also clears the local profile and icon after confirmation. Worlds stay in the game folder. Neither command signs the browser out of Microsoft.
- On a shared computer, close Minecraft, remove each account and sign out in the browser before leaving. See [privacy](PRIVACY.md) and [troubleshooting](docs/AUTHENTICATION.md#troubleshooting).

## Tested game configurations

For **v0.4.0**, we prepared the following five existing Minecraft **1.21.1** installations on Linux x64 with Java **21.0.13.1**. We checked the demo preparation path and inspected signed-in launch arguments with synthetic data. No files were downloaded and no instance record changed. The synthetic sessions were never used to start Minecraft.

The v0.3.0 engine reached the Linux demo menu for each configuration. In v0.4.0 we also ran **Nova Test** in the built-in demo through the Go Play binding. After the window close handlers ran, Fabric remained active, Minecraft reached the demo menu, exited normally with code 0 and Nova removed its temporary native libraries.

| Configuration | Version | Source and installation |
| --- | --- | --- |
| Vanilla | 1.21.1 | Mojang version manifest, client, libraries and assets |
| Fabric | 0.16.10 | Fabric Meta profile with Fabric API 0.116.19+1.21.1 and Sodium 0.8.15+mc1.21.1 from Modrinth |
| Quilt | 0.30.0 | Quilt Meta profile and Maven libraries |
| Forge | 52.1.21 | Official client installer in a temporary directory |
| NeoForge | 21.1.268 | Official client installer with patched, remapped and resource jars |

Forge and NeoForge installation in the test environment used a separate Java copy that trusted the environment's HTTPS proxy certificate. TLS verification stayed enabled. On filtered networks the installer may need a trusted local Java installation. A successful file check or JVM start alone does not prove that the game reached its menu.

## Architecture and data

Wails v2.17.3 hosts the embedded HTML, CSS and JavaScript. The frontend calls typed Go methods and listens for job snapshots. Go handles API requests and game downloads. The WebView loads project icons from approved CDNs. The [desktop architecture](docs/DESKTOP.md) covers the bindings, event ordering, process ownership and tests.

| Component | Responsibility |
| --- | --- |
| [cmd/gui](cmd/gui) | Native window, Wails lifecycle, bindings and the confirmation dialog for stopping a game |
| [cmd/gui/frontend](cmd/gui/frontend) | Shared UI state, native adapter, catalog, library, Java settings, actions, progress and console |
| [internal/launcher](internal/launcher) | Operation coordination, background work, cancellation, progress snapshots, error messages and window shutdown |
| [internal/collection](internal/collection) | Automatic target ranking, dependency graph, version constraints, conflicts, roles and substitution previews |
| [internal/content](internal/content) | Catalog adapters, filters, shared project metadata and Modrinth release selection |
| [install](install) | Provider catalogs, instance records, inherited profiles, loader installers, bounded downloads, hash checks, atomic writes and cache repair |
| [internal/javaruntime](internal/javaruntime) | Probe local Java and manual paths, validate the required major version and architecture. The installer provisions matching Mojang runtimes on Windows and Linux x64 |
| [internal/launch](internal/launch) | Platform rules, classpath, native libraries, JVM and game arguments, heap limits, working directory, process shutdown, exit codes and new crash reports |
| [internal/auth](internal/auth) | Microsoft authorization code flow with PKCE, Xbox Live, XSTS, Minecraft Services, entitlements, Java profiles and demo identities |
| [internal/accounts](internal/accounts) · [internal/vault](internal/vault) | Selected profile, session renewal, OS credential storage and sign-out |
| [internal/skin](internal/skin) · [internal/logsafe](internal/logsafe) | Local face and overlay rendering, pixel scaling and filtered launcher output |
| [core](core) · [cmd/craftmind](cmd/craftmind) | Command-line Modrinth search, file installation and ranking of declared game and loader targets |

Windows reuses `C:\Craftmind\NovaData` when present. Otherwise it defaults to `%LOCALAPPDATA%\Craftmind\NovaData`. Linux defaults to `~/Craftmind/NovaData`. Shared downloads live in `assets/`, `libraries/`, `versions/`, `runtimes/` and `cache/`. Each `instances/<name>/` has its own mods, saves, config, resource packs, logs and crash reports. Back up existing worlds and settings before upgrading. Keep manually changed mod jars safe when resolving an installer conflict.

Nova stores profile metadata separately from the game data. Only the system vault stores a refresh credential. The launch engine uses a short-lived Minecraft token in Java's process arguments. Use trusted Java runtimes and mods. See [authentication architecture](docs/AUTHENTICATION.md) for storage paths and security boundaries.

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

[GitHub Actions](.github/workflows/verify.yml) runs Go and JavaScript tests, checks each OS credential store with a disposable entry, drives an isolated Wails window with mock accounts and installer data, then starts each packaged GUI and checks for a native window, no launcher TCP listener and a clean close. Linux also runs the Go race detector. See [native test instructions](docs/DESKTOP.md#testing).

The optional CLI accepts `search sodium`, `versions sodium`, `catalog`, `demo ROOT`, `install ROOT MC` and `loader ROOT MC LOADER VERSION`. Its `demo` command downloads sample files. Pipe [demo.json](demo.json) to the CLI without arguments to try the target analyzer.

## Known limitations and future work

- Live owner sign-in, a paid or subscription account, licensed server access and a complete Windows game session remain unverified. Family settings, server rules and game compatibility can still limit multiplayer.
- Signed-in preparation requires a current entitlement and Java profile. A cached name or a local demo nickname grants no online privileges. Nova does not renew a running game's session. Restart the game to use a renewed session.
- Legacy profiles, unfamiliar JVM options and unsupported installer formats can be rejected. The loader catalog is broader than the test matrix. Java download support targets x64 Windows and Linux.
- CurseForge stays disabled without a key. The solver checks every discovered pair within its time and resource limits. Port discovery and release backtracking remain heuristic. Missing metadata and undeclared conflicts can affect results. Pack export remains [planned](ROADMAP.md).

## History and independence

v0.3.0 builds on `v0.2.4-reconstructed.1`. The [original v0.2.0 Go source archive](archive/Craftmind-Nova-Go-v0.2.0-source.zip) and its [SHA-256](archive/Craftmind-Nova-Go-v0.2.0-source.zip.sha256) are preserved. The original v0.2.4 source remains unavailable.

CRAFTMIND nova is independent and is not affiliated with or endorsed by Mojang Studios or Microsoft. No project license has been selected. The Minecraft EULA, Minecraft Usage Guidelines and individual mod licenses apply to their respective content.
