# Automatic selection and rebuilds

[Setup](../README.md#build-a-collection) · [Data handling](../PRIVACY.md) · [Earlier builder](BUILDER.md)

## Selection

The Wails service reads either the saved wishlist or an isolated rebuild draft. [Discover](../internal/collection/auto.go) reads core and integration histories first, then walks mandatory edges for each applicable loader and game release. [Alternative discovery](../internal/collection/candidates.go) queries Modrinth before fixing the target. It uses registry hints, loader-qualified names and port or fork descriptions. Shared source URLs, teams and links supply context. A required edge back to the original disqualifies a supposed replacement. Search uses the provider's first relevance page and explicit hints. Ports may be missed and false positives are possible. Confirm every proposal before installation. The manual picker can search within a target or return to global analysis.

1. Enumerate Fabric, Forge, NeoForge and Quilt from actual releases. Intersect each history with the Mojang release catalog, respecting pins. Include secondary projects without narrowing the search to a fixed number of pairs.
2. Follow required edges for each pair before querying loader versions. Use the first provider-preferred release in each distinct class of known loader constraints. Modrinth v2 usually provides the loader family without a loader version interval. Missing bounds remain unverified. No bulk JAR downloads occur.
3. [Expand the graph](../internal/collection/analyze.go) for each implementation branch. User categories never substitute for technical project IDs. Record automatic origins and shared dependencies. Skip embedded files, explain optional edges and propagate failed requirements to ancestors. Detect dependency cycles and repeated pin states. Revisit affected releases and propagate shared pin choices to their parents. Exact version IDs and simple numeric intervals are supported when supplied. Complex predicates, undeclared binary constraints and combinations requiring multiple simultaneous unrelated changes may escape detection.
4. Rank nonempty supported subsets by isolated and actual core coverage, integrations, add-ons, unassigned and optional mods. Prefer fewer proposals, greater metadata certainty, fewer issues and newer releases, using stable files first. Libraries can be retained explicitly. Implicit dependencies never score. A row can preserve the most cores while still requiring decisions. Installation rejects blockers and pending proposals.
5. The deadline is 20 minutes and the graph has a 300-project safety limit. Error and cancellation paths leave the wishlist intact. The UI distinguishes incomplete analysis, unsupported loader pairs and unresolved conflicts. A completed pass covers the generated domain. It cannot establish a global optimum across every release or guarantee gameplay.

Successful metadata, release histories, loader queries and probes are reused in memory for ten minutes. The provider coalesces identical lookups, batches project metadata, spaces Modrinth requests by 250 ms, uses up to five concurrent API calls and retries transient failures twice with cancellable waits and Retry-After handling. Manual checks probe the CDN in groups of up to six. Automatic analysis checks file metadata locally. Actual transfers verify hashes before publication.

## Editing and recovery

Close the game first. Renaming changes the display label in `instance.json`. The folder name remains the identifier. The [editor](../install/rebuild.go) scans top-level JARs. It matches SHA-512 against `collection.json` and looks up other fingerprints with Modrinth. Files without a match stay in place, outside the graph. The editor cannot determine their compatibility. A network failure during identification stops the scan. Duplicate project files require manual review.

For a target change, optionally choose a new copy. The staged tree receives independent files, including worlds, settings, screenshots and unrecognized mods. Links, unsafe paths and existing destinations are rejected. The copy needs additional free space.

Working edits stay in memory until leaving the library editor. Applying a plan rechecks the inventory. Only changed JARs are staged. Game preparation runs only for an explicitly confirmed target change. New downloads are verified and the previous JARs and metadata move to `backups/<instance>/<operation>/` before publishing replacements. The launcher does not migrate worlds between game versions. Make an independent world backup before opening a world in a different Minecraft version.

A failed file swap rolls back automatically. After a power loss or a reported rollback failure, close the game and launcher. Copy the affected instance elsewhere for safekeeping. Open the backup's `changes.json`. Move files listed in `next` out of the instance if their replacements were published. Restore the files present under `previous` from the backup to the matching relative paths. Keep originals still present if they never moved. Check `instance.json`, `collection.json` and `mods/` before restarting. No world, settings or resource pack directory participates in the swap.

## Pack installation and runtime

The Distant Horizons & Iris Shaders archive `yiYYuulE/K0ADoocA` includes `overrides/icon.png`. The previous directory allowlist rejected that client file. Installation stages verified payloads plus permitted root files and directories. Client overrides supersede generic overrides and the index. Unsupported client entries and server overlays are skipped. The allowlist still rejects unrecognized paths, reserved names, symlinks, traversal and ambiguous collisions. Only supported CDN downloads with SHA-512 are accepted.

Minecraft 26.2 profile `fee09fdb5a5345b3299abdf8c3bf3510ecbb145a` requires `java-runtime-epsilon` (Java 25). The original failure occurred after a successful Java probe. The first rejected argument was `--sun-misc-unsafe-memory-access=allow`. The validator now allows that exact value, `--enable-native-access=ALL-UNNAMED` and four native path templates for Java, JNA, LWJGL and Netty. Fabric Loader 0.19.5 adds three previously supported arguments. The launcher validates templates before substitution and passes arguments directly to Java. Manual, discovered and Mojang-managed runtimes must satisfy the major version and architecture. Installed top-level Fabric descriptors can reject conflicting numeric Java and Fabric Loader predicates. Nested JARs, arrays and complex expressions remain the loader's responsibility.

## Measured run

Run `NOVA_SUITE=1 go test -timeout 25m -count=1 -run TestConceptSuite -v ./internal/launcher`. The [39 inputs](../internal/launcher/testdata/concept.json) omit Botania and Create Fabric. The [offline replay](../internal/launcher/testdata/relations.json) retains 134 selected release records across four targets. It tests dependency relationships with synthetic artifact descriptors. The opt-in run uses live services and no fixed winner.

| Pass | Time | Modrinth requests | All requests | Pairs discovered | Checked | No stable loader | Branch results |
| --- | ---: | ---: | ---: | ---: | ---: | ---: | ---: |
| Cold | 47.995 s | 93 | 180 | 177 | 155 | 22 | 195 |
| Warm | 4.990 s | 0 | 0 | 177 | 155 | 22 | 195 |

Eight Forge and fourteen NeoForge pairs had no matching stable installer. The following rows are diagnostic results. They still have blockers.

| Target | Wishlist | Core | Integration | Add-on | Auto | Blockers | Swap |
| --- | ---: | ---: | ---: | ---: | ---: | ---: | --- |
| Forge 43.5.2 · 1.19.2 | 31 | 5 | 5 | 7 | 4 | 6 | None |
| Forge 43.5.2 · 1.19.2 | 30 | 5 | 4 | 7 | 4 | 8 | Polymorph to Polymorph+ (unverified) |
| Forge 47.4.30 · 1.20.1 | 28 | 4 | 3 | 7 | 7 | 10 | None |
| NeoForge 20.4.253 · 1.20.4 | 23 | 4 | 3 | 2 | 2 | 14 | None |
| Fabric 0.20.1 · 1.20.1 | 30 | 3 | 2 | 5 | 8 | 8 | Create to Create Fabric |

The leading row preserves Create, AE2, Mekanism, Ex Nihilo Sequentia and Polymorph. Integrations include Applied Botanics, Applied Mekanistics, Polymorphic Energistics and the Mekanism and AE2 Ex Nihilo add-ons. Botania, MezzConfig, Patchouli and Curios API are automatic. The JEI integration and five optional mods still need decisions. Two libraries are unused.

### Actual Linux demo launches

The isolated launch harness called the production preparation and game process code. It reached visible menus and recorded exit code 0 for Minecraft 26.2 Fabric 0.19.5, Everything Voxy 1.3.9-26.2, Distant Horizons & Iris Shaders, and 1.21.1 Vanilla, Fabric 0.16.10, Forge 52.1.21 and NeoForge 21.1.268. The Voxy log confirmed `voxy 0.2.19-beta`. Gameplay, a real online account, Windows gameplay and the 39-project wishlist as an installed pack were outside those checks. The demo ran without network access after provisioning.

## Windows acceptance

1. On a standard Windows x64 account with WebView2, extract the CI artifact. Check its SHA-256 against the packaged checksums. Start the EXE with a separate data folder.
2. Install Distant Horizons & Iris Shaders 0.5.0+1.21.1.fabric. Check the icon and options in the instance directory, then repeat under a new name. Cancel a download and verify that no incomplete installation is listed as ready.
3. Install Everything Voxy `pBFoZh84/CZbd0sVU`. Leave Java on automatic. Verify Java 25 x64 and Fabric 0.19.5, then start the demo and check the menu and game log. Repeat with pure Fabric 26.2. Test an incompatible manual Java separately.
4. Create a test wishlist with Create, AE2 and Applied Botanics. Look for an independent Fabric branch and automatic Botania. Inspect dependencies, confirm a port, change a pin and cancel a new analysis. Check saved roles and the original list.
5. Right-click a different instance, rename and launch it. Rebuild a disposable copy with a changed target. Verify the original worlds, settings and screenshots before opening any world. Test Vanilla, Forge and NeoForge separately.

## Checks

- Run `go test ./...`, `go test -race ./...`, `go vet ./...` and `node cmd/gui/testdata/frontend.test.js`. The CI native test uses simulated services for deterministic window interactions.
- Opt in to the live metadata test with `NOVA_LIVE=1 go test -count=1 -run TestLiveModrinth -v ./internal/launcher`. It checks AppleSkin and Sodium across two Minecraft releases, twice, with real loader catalogs.
- In an isolated Wails session on Linux, a separate full catalog search for those mods ranked Minecraft 26.4.1 with Fabric 0.20.1 first. That recommendation was checked only against metadata. The existing Orion Fabric test instance retained Minecraft 1.21.1 and Fabric 0.16.10 during an independent rebuild. Sodium was removed and Lithium added. A sentinel file under saves and the settings file matched their pre-swap checksums. Direct Play from the inactive card reached the official demo menu. Fabric listed AppleSkin, Fabric API and Lithium. The game exited with code 0. A Yggdrasil public-key fetch failed on the test network.
- A personal Microsoft account, multiplayer, opening a world, a real cross-loader migration and Windows gameplay remain unverified. Test files and game binaries are excluded from the build.
