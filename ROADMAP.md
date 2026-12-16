# CRAFTMIND nova roadmap

[English](README.md) · [Русский](README.ru.md) · [Changelog](CHANGELOG.md) · [Privacy](PRIVACY.md)

## v0.3.0 · Launch Engine checkpoint

The [reconstructed installer](CHANGELOG.md) now supports Java discovery and provisioning, isolated game instances, cache validation, demo launch and a process console. Vanilla, Fabric, Quilt, Forge and NeoForge reached the demo menu in the [Linux test matrix](README.md#tested-game-configurations). The original v0.2.4 source remains unavailable.

## v0.3.1 · Wails desktop

The [desktop application](docs/DESKTOP.md) uses Wails v2, embedded JavaScript modules, Go bindings and status events. Windows requires WebView2. Linux requires WebKitGTK 4.1. The installer, CLI and saved instances retain their existing formats. The [v0.3.0 release](https://github.com/werder614-sys/CraftMind-Nova/releases/tag/v0.3.0) remains the browser-based checkpoint.

## Next verification milestones

### Windows acceptance test

1. Download the [Wails Windows x64 build](README.md#install-and-run) on a standard user account. Use a copy of an earlier data folder and confirm the launcher lists the existing instances.
2. Prepare **Nova Test** with Minecraft 1.21.1, Fabric Loader 0.16.10, Fabric API and Sodium. Check automatic Java setup, cancellation, retry and cache reuse.
3. Enter a demo nickname, select **Играть**, confirm the demo menu and verify the Fabric version in the current log. Close the launcher window with the game running, then exit Minecraft normally. Check that the log ends with the correct exit code and that worlds and settings remain intact.

### Microsoft accounts

Minecraft Services API approval is pending. After approval, implement browser sign-in with OAuth and PKCE, Xbox Live, XSTS, Minecraft Services, entitlement and profile checks, secure renewal and sign-out. Follow the [privacy requirements](PRIVACY.md). Verify the complete session with an entitled account before advertising full-game support.

## Further development

### Loaders and mod catalogs

- Expand the tested game and loader matrix. Use mod requirements to choose compatible versions from official catalogs.
- Bring Modrinth search from the CLI into the desktop interface and resolve dependencies beyond the preset. Add CurseForge later if authorized API access is available.

### Build a pack from the player's mod list

1. Let the player mark mods as required or optional and set priorities.
2. Compare Minecraft versions and loaders using provider metadata. Follow required dependencies recursively and flag cycles, conflicts and gaps in the data.
3. Rank combinations by how well they cover required mods first, then optional ones. If no combination satisfies every requirement, explain which choices conflict.
4. Show why each excluded mod was left out and let the player adjust priorities. Distinguish a metadata match from a pack tested in the game.

### Later work

Pack import and export, richer account and instance management and visual design remain planned. Wails is the desktop framework.
