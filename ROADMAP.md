# CRAFTMIND nova roadmap

[English](README.md) · [Русский](README.ru.md) · [Changelog](CHANGELOG.md) · [Privacy](PRIVACY.md)

The first goal is to launch an existing installation. The longer-term goal is to build a pack from a list of mods before asking the player to choose a Minecraft version or loader.

## Current installation preview

The [reconstructed installer](CHANGELOG.md) uses the original v0.2.0 Go code. It can install game files, list named instances and reuse their shared cache. The original v0.2.4 source remains unavailable.

Before building the launch engine, test the [Nova Test setup](README.md#try-nova-test-on-windows-x64) on a Windows computer with a standard user account. Check cancellation, retry and cache reuse. Use a copy of an earlier data folder to verify that existing worlds and settings survive an upgrade.

## v0.2.5 · First Launch

| Planned work | How to check it |
| --- | --- |
| Java runtime | Read the required Java version from Minecraft metadata. Verify and reuse a runtime for the operating system and architecture. Nova Test needs Java 21. Other versions may differ. |
| Launch engine | Resolve inherited version settings, loader libraries and native files. Start Java in the selected instance and report failures in a log with secrets removed. |
| Microsoft sign-in | Use the system browser, check game ownership and retrieve the player profile. Explain when sign-in is unavailable. Follow the [privacy requirements](PRIVACY.md). |
| Play action | Start an installed instance with visible progress. Reuse valid downloads and leave saves and settings intact. |

Minecraft Services API approval is unconfirmed. Runtime and launch tests can proceed with mock services while access is pending. A live test requires an account entitled to play Minecraft: Java Edition.

### Windows acceptance test

1. Open **Nova Test** with Minecraft 1.21.1, Fabric Loader 0.16.10, Fabric API and Sodium already installed.
2. Sign in through the Microsoft prompt in the system browser and select **Play** in nova.
3. Confirm that Minecraft reaches the main menu without the official launcher, a manual Java installation or a full redownload.

This test is planned. The v0.2.4 download counter does not satisfy it.

## After First Launch

### Loaders and mod catalogs

- Use mod requirements to choose automatically among the Fabric and Quilt versions now shown in the catalog. Add Forge and NeoForge through their official installers.
- Bring Modrinth search from the CLI into the browser interface and resolve dependencies beyond the preset. Add CurseForge later if authorized API access is available.

### Build a pack from the player's mod list

1. Let the player mark mods as required or optional and set priorities.
2. Compare Minecraft versions and loaders using provider metadata. Follow required dependencies recursively and flag cycles, conflicts and gaps in the data.
3. Rank combinations by how well they cover required mods first, then optional ones. If no combination satisfies every requirement, explain which choices conflict.
4. Show why each excluded mod was left out and let the player adjust priorities. Distinguish a metadata match from a pack tested in the game.

### Later work

Pack import and export, richer account and instance management, visual design and desktop packaging are planned. A Wails shell with React and TypeScript is under consideration.
