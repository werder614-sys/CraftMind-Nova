# Library and Discover verification · v0.5.0

[Desktop architecture](DESKTOP.md) · [Installation](../README.md#install-and-run) · [Privacy](../PRIVACY.md)

## Live Modrinth checks on Linux x64

The checks ran in the Wails WebKitGTK window under Xvfb with software rendering. A temporary test driver clicked DOM controls and recorded the screen and status. It used the real Go bindings, Modrinth services, Java and Minecraft. The driver, game, screenshots and test instances are outside the source and build archives. A fresh instance directory reused the existing runtime, game, assets and library caches.

### Install and play · passed

1. Opened **Обзор → Модпаки**, filtered for 1.21.1 and Fabric, searched for **FPS Modpack** and selected [MIRRONAKE's release 2.6](https://modrinth.com/modpack/nJ2Rn3SV/version/RnOABzNk). The UI loaded the project icon and offered release `RnOABzNk`.
2. Installed through the pack dialog. Verified the archived manifest and all ten client JARs against SHA-512. Files included Fabric API, Cloth Config, Sodium, Iris and Mod Menu. All 12 config entries and `options.txt` were present. Four config files differed from their originals after Minecraft ran.
3. Verified the title, icon, author, Minecraft version, Fabric loader and release on the library card. Selected the card and clicked the shared **Играть** button with the built-in demo.
4. The launch log confirmed Minecraft 1.21.1, Fabric Loader 0.16.7 and Java 21.0.13.1. The game reached the main menu displaying **Minecraft 1.21.1 Demo (29 Mods)**. Fabric reported 96 entries including nested modules. Neither count represents the number of downloaded JARs. The game closed with exit code 0.

### Empty project and wishlist · passed

1. Created **Aurora** through **Создать сборку → Пустой проект**. Selected the card and verified that Discover retained the target.
2. Searched for [Sodium](https://modrinth.com/mod/AANobbMI), [Lithium](https://modrinth.com/mod/gvQqBUqZ) and [Mod Menu](https://modrinth.com/mod/modmenu). Verified names, decoded project icons and Modrinth attribution. Added all three. The disabled add buttons prevented repeat clicks and the count remained three.
3. Removed Mod Menu. Switched to FPS Modpack and verified its empty list. Switched back to Aurora and verified both remaining mods. Closed Nova and restarted it in a separate process. The project, two items, source and icons were present.
4. The project contained only `instance.json` and `wishlist.json`. The 309 JAR paths, sizes and modification times across the checked instance, cache and library directories were unchanged.

## Limits

- Mod Menu and Iris update checks and certain Minecraft service calls failed in the test network. These failures did not prevent the demo menu. We did not test a world, multiplayer, live Microsoft sign-in or a Windows game session.
- The CI window and account tests use isolated fixtures. They check regressions independently of the live scenarios.
- CurseForge is disabled without a key. Live provider access, other pack releases and all loader combinations remain unverified in this run.

## Storage and compatibility

`install/projects.go` stores up to 1,000 metadata entries per instance, keyed by source and project ID. The wishlist survives promotion from an empty project to an installed instance. A wishlist does not install files. An active selection is scoped to the current data folder. Re-select a nondefault folder when reopening the launcher.

`install/modpack.go` resolves a selected release again through the official API, validates its archive and required client files, prepares the game and loader, then publishes a staged instance. Canceled operations may leave verified shared downloads. Archive limits include 128 MiB compressed, 512 MiB expanded and 8 GiB of declared client files. Only `options.txt` and approved directories for mods, configs, packs and scripts are accepted. Use trusted projects. Integrity checks cannot establish whether a mod is safe. The game check covers launch preparation and does not restore changed pack overrides or solve undeclared dependencies.
