# CRAFTMIND nova changelog

[English](README.md) · [Русский](README.ru.md) · [Roadmap](ROADMAP.md) · [Privacy](PRIVACY.md)

## Unreleased · 0.7.0-dev

- CN-001. Validate inherited JVM arguments by source, including Mojang's conditional Windows properties in 1.19.2. Report low Java memory clearly.
- CN-002. Accept safe client pack destinations without filename exceptions and reject ambiguous paths across index and override layers.
- CN-003. Retry transient transfers with cancellable waits and resume interrupted, digest-pinned files after restarting installation.
- CN-004. Show pending metadata separately from incompatibility. Retry affected solutions and preserve unrelated successful work. See [recovery and verification](docs/AUTOMATIC.md#incomplete-results-and-retry).

- Start from a wishlist, including unassigned mods. Compare a ranked list of game and loader versions with core coverage, dependencies and blockers. Manual analysis remains available.
- Compare all discovered pairs across original projects and proposed ports. Check integrations using recursive requirements, revisit pinned dependency conflicts and report partial searches. See [the 39-project run](docs/AUTOMATIC.md#measured-run).
- Support a separate rebuilt copy, explicit library retention, local and global alternative searches and shared verified JAR storage.
- Fix INSTALL-001 for client pack icons and override precedence. Harden Windows name checks.
- Fix LAUNCH-001 with precise JVM templates from Minecraft 26.2, profile diagnostics without option values, stronger inherited Java requirements and local checks for simple Fabric predicates. Recognize year-based NeoForge version numbers.
- Inspect project pages and release-specific dependencies inside Wails. Markdown renders from allowlisted elements.
- Right-click any library card to play, rename, open the folder or edit the installed set. Review incremental file changes, additional consent and local backups before applying.
- Cache successful metadata reads, coalesce concurrent requests and respect Modrinth rate limits. See [verification and recovery](docs/AUTOMATIC.md).

## [v0.6.0](https://github.com/werder614-sys/CraftMind-Nova/releases/tag/v0.6.0) · Collection builder · 2026-12-17

- Assign wishlist mods to five local roles by dragging cards or using a selector. Keep roles and decisions per project.
- Analyze Modrinth client versions, availability, transitive requirements, explicit conflicts and fixed dependency versions. Review blockers, optional dependencies and unused libraries.
- Pin, exclude, defer, specify parents or explicitly approve a candidate replacement. Recalculate before installation.
- Confirm an installation plan to create a fresh instance with a versioned file manifest. [Linux verification](docs/BUILDER.md) reached the official demo menu with AppleSkin, Sodium and Fabric API.

## [v0.5.0](https://github.com/werder614-sys/CraftMind-Nova/releases/tag/v0.5.0) · Library and Discover · 2026-12-17

- Select an instance in the adaptive library. Create an empty project or install a Minecraft version and loader. Use the account menu and shared Play button from either view.
- Search, filter and sort Modrinth mods, packs, resource packs and shaders. Save independent wishlists with duplicate protection. CurseForge remains disabled without a key.
- Install compatible Modrinth client packs as separate instances with verified files and staged overrides. Existing account and launch services remain in place.
- [Linux integration checks](docs/DISCOVERY.md) reached the FPS Modpack demo menu and verified a three-mod wishlist, removal and persistence after restart.

## [v0.4.0](https://github.com/werder614-sys/CraftMind-Nova/releases/tag/v0.4.0) · Microsoft accounts · 2026-12-17

[Windows x64](https://github.com/werder614-sys/CraftMind-Nova/releases/download/v0.4.0/CraftMind-Nova.exe) · [Linux x64](https://github.com/werder614-sys/CraftMind-Nova/releases/download/v0.4.0/CraftMind-Nova-linux-x64) · [SHA-256](https://github.com/werder614-sys/CraftMind-Nova/releases/download/v0.4.0/SHA256SUMS.txt)

- Sign in through Microsoft's system-browser flow with PKCE and a short-lived loopback callback. Check Xbox Live, XSTS, Java Edition rights and the current Minecraft profile before signed-in launch.
- Switch between saved accounts, refresh a profile and skin, sign in again, sign out or remove a local account. Render the head with its transparent outer layer locally. Keep the demo as a separate choice.
- Store refresh credentials in Windows Credential Manager or Linux Secret Service. Keep tokens out of public Wails events, the local profile index, JVM response files and launcher logs.
- Prepare Microsoft session arguments for Vanilla, Fabric, Forge, NeoForge and Quilt while keeping existing installations and settings. Check current rights even on a cache hit.
- Test both native WebViews, the system stores and packaged applications. The Linux Fabric demo reached its menu and exited normally. Provider tests use simulated replies. Real personal sign-in, a licensed game session and multiplayer await [manual verification](docs/AUTHENTICATION.md#manual-acceptance).

## [v0.3.1](https://github.com/werder614-sys/CraftMind-Nova/releases/tag/v0.3.1) · Wails desktop · 2026-12-16

[Windows x64](https://github.com/werder614-sys/CraftMind-Nova/releases/download/v0.3.1/CraftMind-Nova.exe) · [Linux x64](https://github.com/werder614-sys/CraftMind-Nova/releases/download/v0.3.1/CraftMind-Nova-linux-x64) · [SHA-256](https://github.com/werder614-sys/CraftMind-Nova/releases/download/v0.3.1/SHA256SUMS.txt)

- Open the existing Russian interface in a native Wails window. Embed its modules and styles, remove the browser launcher, the `-no-browser` option, local HTTP routes and status polling.
- Use typed bindings for actions and queries. Publish ordered progress and console snapshots through Wails events. Keep the installer, Java manager, launch engine, CLI and existing data directories.
- Cancel preparation when the window closes. A running game continues with a background log reader until exit. A separate Stop action checks the operation and process IDs and requires confirmation.
- Build with Go 1.26 or newer. Windows now requires WebView2 Runtime. Linux uses GTK 3 and WebKitGTK 4.1.
- Exercise the native window with in-memory metadata in CI. Check the packaged executable for embedded resources, a visible window, clean shutdown and absence of a launcher TCP listener.

This release retained the existing demo flow. Microsoft sign-in arrived in v0.4.0. See [desktop architecture and checks](docs/DESKTOP.md).

## [v0.3.0](https://github.com/werder614-sys/CraftMind-Nova/releases/tag/v0.3.0) · Launch Engine · 2026-12-15

This checkpoint builds on the reconstructed installer. Windows users can download the portable **CraftMind-Nova.exe** directly from the release. The interface runs in the default browser and needs no WebView2 runtime.

### Added

- Java discovery, manual selection, architecture and version checks, and verified Mojang runtime downloads with cache reuse.
- Preparation and demo launch for installed instances. The engine resolves inherited profiles, selects platform libraries, extracts natives into temporary folders, sets a memory limit and starts Java in the selected instance.
- Official Forge and NeoForge client installers in isolated staging folders, alongside Vanilla, Fabric and Quilt.
- A local demo nickname, preparation check, Play and Stop controls, live stdout and stderr, filtered launcher logs, exit codes and crash report detection.
- Windows and Linux x64 package checks and SHA-256 files in GitHub Actions.

### Fixed

- Install only the native libraries selected for the host. Pin checksums and preset metadata for cached Play and repair damaged shared files.
- Preserve the remapped client classes and resource jar needed by NeoForge. Keep the shared vanilla jar out of the patched module layer.

### Verification and limitations

The [five tested Minecraft 1.21.1 configurations](README.md#tested-game-configurations) reached the demo menu on Linux x64 and exited normally. This was an engine test. The complete interactive Windows game session and browser-to-game sequence remain unverified. Microsoft authentication and entitlement checks are pending. No game files or credentials are distributed.

## v0.2.4-reconstructed.1 · Installation preview

The installer was reconstructed from the original v0.2.0 Go source. The original source for v0.2.1 through v0.2.4 has not been recovered.

### Restored

- The standalone `demo ROOT` command for Minecraft 1.21.1, Fabric Loader 0.16.10, Fabric API and Sodium.
- A Russian browser interface, release selection, named instances, a shared asset and library cache, and a list of installations.
- Overall byte progress, completed file counts, cache hits, an installation log and a Windows x64 GUI entry point.

### Changed

- Fetch available Fabric and Quilt versions from their catalogs. Keep the Nova Test preset selectable.
- Limit parallel downloads, verify available upstream checksums and replace files only after successful downloads. Support cancellation and reuse of complete files.
- Keep mods, worlds and configuration separate for each instance. Refuse conflicting settings for an existing instance name.
- Require Go 1.25 or newer to build the reconstruction. Use directory-scoped filesystem operations to protect the selected data folder.

### Verified

A live Linux installation of Nova Test transferred 3,971 payload files totalling 887.32 MiB. On the second run all 3,971 passed the cache check. These counts exclude metadata. The test stopped at file installation.

## v0.2.4 · Original Windows prototype

The owner's screenshot showed **Nova Test** at 100% with 3,971 of 3,971 files and 887.32 MiB. It records the installer display. Neither file integrity nor successful Minecraft startup can be inferred from that screenshot alone.

## v0.2.0 · Original source

The owner supplied the [Go source ZIP](archive/Craftmind-Nova-Go-v0.2.0-source.zip) with the CLI, target analyzer, Minecraft and loader downloads, demo input and tests. The archive and its [SHA-256 checksum](archive/Craftmind-Nova-Go-v0.2.0-source.zip.sha256) were preserved in Git before the source was extracted and modified.
