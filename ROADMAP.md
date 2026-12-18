# CRAFTMIND nova roadmap

[English](README.md) · [Русский](README.ru.md) · [Changelog](CHANGELOG.md) · [Privacy](PRIVACY.md)

## v0.3.0 · Launch Engine checkpoint

The [reconstructed installer](CHANGELOG.md) now supports Java discovery and provisioning, isolated game instances, cache validation, demo launch and a process console. Vanilla, Fabric, Quilt, Forge and NeoForge reached the demo menu in the [Linux test matrix](README.md#tested-game-configurations). The original v0.2.4 source remains unavailable.

## v0.3.1 · Wails desktop

The [desktop application](docs/DESKTOP.md) uses Wails v2, embedded JavaScript modules, Go bindings and status events. Windows requires WebView2. Linux requires WebKitGTK 4.1. The installer, CLI and saved instances retain their existing formats. The [v0.3.0 release](https://github.com/werder614-sys/CraftMind-Nova/releases/tag/v0.3.0) remains the browser-based checkpoint.

## v0.4.0 · Microsoft accounts

The [account module](docs/AUTHENTICATION.md) adds a system-browser sign-in, session recovery, Xbox Live and XSTS, Minecraft access and profile checks, skin-based avatars and account switching. The Wails UI keeps the existing built-in demo available separately. Windows and Linux CI exercise the native credential stores and simulated account actions. See [the verification matrix](README.md#tested-game-configurations).

## v0.5.0 · Library and Discover

The desktop now supports empty projects, library cards, Modrinth discovery and separate wishlists. Supported client archives install into a fresh instance. [Live tests](docs/DISCOVERY.md) cover one Fabric pack and three mods.

## v0.6.0 · Collection builder

[Manual classification and analysis](docs/BUILDER.md) work for one selected Minecraft and loader target. Users can inspect dependency and conflict verdicts, preview substitutions and install a confirmed plan in a separate instance.

## In review · Automatic selection and library editing

The [development build](docs/AUTOMATIC.md) compares Minecraft and loader pairs, prioritizes cores, shows declared conflicts and lets players approve incremental rebuilds. In-app project pages expose the requirements of each published version.

The solver now checks the entire discovered loader/game domain, considers alternative implementations before target selection and follows technical dependencies independently of wishlist roles. [Measured run and Windows acceptance](docs/AUTOMATIC.md#measured-run).

## Next verification milestones

### Windows acceptance test

1. Download the [Wails Windows x64 build](README.md#install-and-run) on a standard user account. Use a copy of an earlier data folder and confirm the launcher lists the existing instances.
2. Prepare **Nova Test** with Minecraft 1.21.1, Fabric Loader 0.16.10, Fabric API and Sodium. Check automatic Java setup, cancellation, retry and cache reuse.
3. Enter a demo nickname, select **Играть**, confirm the demo menu and verify the Fabric version in the current log. Close the launcher window with the game running, then exit Minecraft normally. Check that the log ends with the correct exit code and that worlds and settings remain intact.

### Live account verification

Follow the [manual acceptance steps](docs/AUTHENTICATION.md#manual-acceptance) with an eligible personal account. Verify profile restoration, purchase and subscription responses, revoked consent, a licensed launch and a connection to an authorized online-mode server. Repeat across the tested loaders. Keep personal data and credentials out of test reports.

## Further development

### Loaders and mod catalogs

- Expand the tested game and loader matrix. Use mod requirements to choose compatible versions from official catalogs.
- Verify more pack formats and loaders. Test the CurseForge adapter only with authorized API access.

### Build a pack from the player's mod list

1. Allow fine-grained priorities beyond the five current roles.
2. Expand port evidence and support additional version grammars and cross-project conflict sets.
3. Test larger collections with missing metadata, verify installed mod requirements beyond Fabric and validate year-based NeoForge installers.
4. Add a recovery interface for interrupted rebuilds. Verify world loading on disposable copies.

### Later work

Local archive import and pack export, richer account and instance management and visual design remain planned. Wails is the desktop framework.
