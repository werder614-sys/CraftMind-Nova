# Automatic selection and rebuilds

[Setup](../README.md#build-a-collection) · [Data handling](../PRIVACY.md) · [Earlier builder](BUILDER.md)

## Selection

The Wails service reads the current wishlist or a separate editing session. The [solver](../internal/collection/auto.go) reads release histories for active Modrinth projects, respects explicit replacements and pins, and intersects each version's game and loader pairs with Mojang releases. The shortlist prioritizes core coverage and then broader support. It requests official loader versions, preferring the first stable entry where marked, and passes each target through the same graph as manual analysis. Missing loader responses appear in the results.

The first twelve evaluated graphs normally form the shortlist. The solver can examine up to forty pairs when loaders are missing or a full core set has yet to resolve. Both modes try up to sixteen alternative file selections per graph after failures. The graph limits are 300 projects and 24 pin passes. The operation has a three-minute deadline. A negative result describes the checked configurations. It cannot rule out every historical combination.

A second evaluation can show whether core projects alone could work despite a secondary conflict. The full graph keeps that conflict until the user resolves it. Unassigned mods have no special priority. Add-ons with unconfirmed parents require a decision. A library enters the plan only when required. An integration needs at least two cores. Counts exclude implicit dependencies and include the user's excluded entries in the denominator. The plan lists omissions and substitutions. The launcher checks declared metadata and availability, which cannot prove binary or runtime compatibility.

Successful metadata requests and probes are cached in memory for ten minutes. Modrinth API requests are spaced by at least 250 ms and respect throttling responses. The service limits concurrent CDN probes to six. Canceling an analysis leaves the wishlist untouched.

## Editing and recovery

Close the game first. Renaming changes the display label in `instance.json`. The folder name remains the identifier. The [editor](../install/rebuild.go) scans top-level JARs. It matches SHA-512 against `collection.json` and looks up other fingerprints with Modrinth. Files without a match stay in place, outside the graph. The editor cannot determine their compatibility. A network failure during identification stops the scan. Duplicate project files require manual review.

Working edits stay in memory until leaving the library editor. Applying a plan rechecks the inventory. Only changed JARs are staged. Game preparation runs only for an explicitly confirmed target change. New downloads are verified and the previous JARs and metadata move to `backups/<instance>/<operation>/` before publishing replacements. The launcher does not migrate worlds between game versions. Make an independent world backup before opening a world in a different Minecraft version.

A failed file swap rolls back automatically. After a power loss or a reported rollback failure, close the game and launcher. Copy the affected instance elsewhere for safekeeping. Open the backup's `changes.json`. Move files listed in `next` out of the instance if their replacements were published. Restore the files present under `previous` from the backup to the matching relative paths. Keep originals still present if they never moved. Check `instance.json`, `collection.json` and `mods/` before restarting. No world, settings or resource pack directory participates in the swap.

## Checks

- Run `go test ./...`, `go test -race ./...`, `go vet ./...` and `node cmd/gui/testdata/frontend.test.js`. The CI native test uses simulated services for deterministic window interactions.
- Opt in to the live metadata test with `NOVA_LIVE=1 go test -count=1 -run TestLiveModrinth -v ./internal/launcher`. It checks AppleSkin and Sodium across two Minecraft releases, twice, with real loader catalogs.
- In an isolated Wails session on Linux, a separate full catalog search for those mods ranked Minecraft 26.4.1 with Fabric 0.20.1 first. That recommendation was checked only against metadata. The existing Orion Fabric test instance retained Minecraft 1.21.1 and Fabric 0.16.10 during an independent rebuild. Sodium was removed and Lithium added. A sentinel file under saves and the settings file matched their pre-swap checksums. Direct Play from the inactive card reached the official demo menu. Fabric listed AppleSkin, Fabric API and Lithium. The game exited with code 0. A Yggdrasil public-key fetch failed on the test network.
- A personal Microsoft account, multiplayer, opening a world, a real cross-loader migration and Windows gameplay remain unverified. Test files and game binaries are excluded from the build.
