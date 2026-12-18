# Collection builder · v0.6.0

This page records the v0.6.0 workflow. See [automatic analysis](AUTOMATIC.md) for subsequent changes.

[Setup](../README.md#build-a-collection) · [Data handling](../PRIVACY.md) · [Desktop](DESKTOP.md)

## Decisions and installation

- Each mod in `wishlist.json` may carry a local role and explicit choices for exclusion, deferral, a replacement project, a version pin and parent IDs. Existing bookmarks without roles start unassigned. Other content types remain ordinary bookmarks. The source project's `builder.json` stores the last analysis target.
- [The solver](../internal/collection) reads Modrinth project and version metadata, prefers releases and uses publication dates within each channel. It checks declared client support, Minecraft version, loader family, JAR metadata and CDN response headers. A missing file, unavailable service or unrecognized mandatory edge blocks the plan.
- Required edges activate libraries recursively. Embedded dependencies do not trigger downloads. Optional edges are informational. A transitive version ID can change the next pass. Reachability is rebuilt until the pins stabilize. Distinct requirements and explicit pins that disagree block installation. Cycles get warnings. Analysis stops at 24 passes, 300 fetched projects or a three-minute deadline.
- Core mods have the highest default priority. Lower priorities inform suggestions. The user decides which core mod to keep. Required technical edges remain mandatory whatever the assigned role. An integration needs at least two selected core projects and all explicit parents. Missing parent evidence for an add-on raises a warning. A missing explicit parent blocks installation.
- Candidate search uses curated search terms, a shared provider category, a title or a user query. It evaluates up to five candidates by reanalyzing a copy of the collection and shows remaining blockers. The user must confirm changes. There is no AI service. A name match or category match cannot establish functional equivalence.
- The [launcher service](../internal/launcher/collection.go) retains the analyzed snapshot. Confirmation supplies a snapshot identifier, destination and optional Java path. The installer checks the source again, uses the existing preparation and download pipeline, validates SHA-512 and publishes a new instance after all writes succeed. `collection.json` records the target, source choices, exact file and project versions, dependency edges and hashes. Failed preparation can leave shared cache files. The original source and existing game folders remain separate.

## Real integration checks

The test driver used Wails controls in WebKitGTK under Linux x64 and an isolated display. It used the real Modrinth API, its CDN and the desktop launch path. Test profiles, the screen capture driver and all game files stayed outside the Git tree.

| Scenario | Observed result |
| --- | --- |
| A · Classification | Created Horizon. Assigned Sodium, AppleSkin, Cloth Config API, Iris Shaders and Lithium to five roles, moved cards, restored them after restart and verified four native pointer moves, including a return to the unassigned area. No mods directory was created in Horizon. |
| B · Dependencies | AppleSkin required Fabric API. Without a corresponding wishlist entry the solver included it in the plan. Cloth Config API had no incoming requirement and stayed out. |
| C · Conflict | Embeddium had Minecraft 1.21.1 files but no matching Fabric build. Excluding it unblocked Orion. In a separate Altair project, explicitly replacing it with Sodium produced a new plan. The preview alone left the original decision unchanged. |
| D · Install and play | Installed Orion Fabric with Minecraft 1.21.1 and Fabric Loader 0.16.10. The client, libraries, loader and mods were downloaded. Assets and Java 21.0.13.1 were reused. The first launch opened accessibility setup. On the next launch the driver clicked Continue and reached the official demo menu. Exit code 0. |

All three installed JARs matched the manifest SHA-512 values. The Fabric log listed AppleSkin `3.0.6+mc1.21` (`b5ZiCjAr`), Sodium `0.8.15+mc1.21.1` (`P6SEPTir`) and Fabric API `0.116.19+1.21.1` (`xAFIszFy`). Fabric's total of 58 entries includes nested modules. A public-key fetch by the game's Yggdrasil client failed in the test network. The demo reached the menu. A separate regression check installed FPS Modpack 2.6 from Discover.

## Coverage limits

Deterministic tests cover priority conflicts, missing parents, cycles, oscillating pins, server errors, stale plans and cleanup after a failed transfer. Account tests use simulated responses. Windows gameplay, licensed sign-in, multiplayer, world loading and every loader and version combination remain unverified.

The solver uses published Modrinth relationships. It does not inspect executable code, infer every missing parent, prove binary compatibility, or search every possible combination of historic versions. CDN checks may fail on filtered networks. The dependency graph is for a client instance. A server-only project blocks the plan.
