# CRAFTMIND nova changelog

[English](README.md) · [Русский](README.ru.md) · [Roadmap](ROADMAP.md) · [Privacy](PRIVACY.md)

## Unreleased · v0.2.4-reconstructed.1

The current installer is a reconstruction based on the original v0.2.0 Go source. The original source for v0.2.1 through v0.2.4 has not been recovered.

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
