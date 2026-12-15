# AGENTS.md — CRAFTMIND nova

## Mission
CRAFTMIND nova is an independent Minecraft: Java Edition launcher and intelligent modpack builder. Its defining idea is **choose mods first, discover the compatible Minecraft version and loader second**. Do not reduce the product to another conventional launcher.

Repository: https://github.com/werder614-sys/CraftMind-Nova
Owner/product lead: Gmihvolay (werder614-sys). Communicate with the owner in Russian; use English for code, identifiers and public documentation. The owner delegates implementation to coding agents and tests Windows builds at a computer club. Do not require local developer tools, terminal commands or administrator privileges for routine testing.

## First task: establish the baseline
- Inspect the repository, branches and existing files before editing. The repository was recently created; working source may not yet be present.
- The previous prototype v0.2.4 was developed outside GitHub. Obtain its actual source archive from the owner if missing; do not silently recreate it or claim it was imported. Google Drive project folder: https://drive.google.com/drive/folders/1mUCMq8Pjv18WMTByQdmulI6KhbSqMsdI . Do not assume the cloud agent can access Drive.
- Inspect source and run existing tests before changing behavior. Treat the architecture below as direction, not a claim about existing files.
- If source is missing, documentation-only work may proceed. Ask for the archive before implementing changes to the existing installer.

## Verified baseline and limitations
Owner's Windows screenshot of v0.2.4 reports successful installation of Nova Test: Minecraft 1.21.1, Fabric 0.16.10, Fabric API and Sodium from Modrinth; 3,971/3,971 files, 887.32 MiB, 100%. This confirms reported download completion, not successful game launch or integrity of every file.
Current prototype has a Go backend, local browser UI, version selection, named instances, shared cache and aggregate download progress. Existing test results and implementation details must be independently checked in source. Java installation, authenticated game launch, Forge and NeoForge are not confirmed implemented. Do not advertise planned features as shipped.

## Engineering principles
- Bones → flesh → skin: architecture and correctness first, functionality second, visual polish third. Basic usable GUI and visible feedback are required from the beginning.
- Go is the primary language. Preserve existing working implementation. Wails desktop shell with React/TypeScript is a planned direction, not an already installed dependency; verify build feasibility before migrating. Avoid unnecessary rewrites or framework changes.
- Separate provider clients, metadata, download/cache, instance storage, Java runtime management, authentication, launch engine and compatibility solver. Keep UI separate from business logic. Prefer standard Go libraries where sufficient. Use context cancellation, explicit errors, bounded concurrency and timeouts.
- Suggested layout (adapt to actual repository): cmd/, internal/{providers,minecraft,download,instances,runtime,auth,launch,compatibility}/, frontend/, assets/, docs/, .github/workflows/.
- Preserve existing user data and instances across upgrades. Do not delete user files or overwrite worlds/configs. Validate paths and archive extraction against traversal; verify downloads using upstream hashes when available; write atomically and handle interrupted downloads. Deduplicate shared assets and libraries. Keep per-instance mods, saves and configuration isolated.
- No PowerShell wrappers as a substitute for application functionality. No manual Java installation or manual loader version entry as the intended UX. Use native process APIs and GUI actions.

## UI requirements
Minimal, clear launcher interface. Every action must provide visible feedback: loading, success, failure and actionable error messages. Version selection must allow switching freely; do not trap users in autocomplete suggestions for the selected value. Show overall download progress by total bytes, not just current file; distinguish preparation, cached files, download and installation. Add speed/ETA only when meaningful. Show per-instance name, game version, loader and selected loader version. Disable conflicting actions during installation; support cancellation safely. Keep logs accessible and redact secrets. Final visual identity is deferred until the owner approves design.

## Immediate milestone: v0.2.5 — First Launch
1. Java runtime manager: read javaVersion from official Minecraft metadata; choose matching major version and OS/architecture. Prefer a trusted runtime source, verify checksums, cache under runtimes/, validate executable/version, and reuse compatible runtimes. Handle older metadata explicitly; do not hardcode Java 21 for all versions. Nova Test requires Java 21.
2. Launch engine: resolve inherited version metadata and loader libraries, evaluate OS/architecture rules, extract natives safely, construct classpath and JVM/game arguments, substitute documented placeholders, set instance working directory and launch Java directly. Capture stdout/stderr and exit status; provide a launch log and useful diagnostics. Use 4 GiB maximum heap as a proposed default, configurable and validated against available memory.
3. Account manager: implement Microsoft OAuth and Minecraft Services flow below. Do not block unrelated development on API approval. Expose a clear status when authentication is unavailable. Test launch construction with synthetic credentials; do not use fake credentials to bypass live game ownership.
4. Add Play action to installed instances. Reuse Nova Test downloads; do not force a full reinstall. First acceptance milestone: owner reaches Minecraft main menu from CraftMind itself using a legitimate account, without official launcher or manual Java setup.

## Microsoft authentication
Registered application: CraftMind Nova.
Public Application (client) ID: 7175dc0e-a018-43c7-b826-89ee86bb0c4f
Personal Microsoft accounts only; public client flows enabled according to owner screenshot. Registered redirect URI intended to be http://localhost; verify actual configuration. No client secret for desktop app.
Use authorization code flow with PKCE S256, random state and a loopback callback bound only to localhost; verify state, use a short-lived listener, and match redirect URI during token exchange. Use system browser; never collect Microsoft passwords. Verify current official documentation and Xbox/Minecraft flow requirements before implementation. Intended scopes: XboxLive.signin and offline_access. Exchange Microsoft token for Xbox Live token, XSTS token and Minecraft access token, then retrieve entitlements and player profile. Handle expired tokens, consent cancellation, child-account restrictions and service errors. Do not bypass authentication, ownership or licensing. Store refresh tokens securely using OS credential storage (Windows Credential Manager or equivalent); never commit, log or expose tokens in frontend URLs. Avoid sending secrets to third parties.
Minecraft Services API approval is pending/not confirmed. Request form: https://aka.ms/mce-reviewappid . Public repository is intended as project website for the application. Do not submit forms or represent approval without owner confirmation. Handle denied app registration explicitly; never borrow another launcher's client ID to evade approval.

## Roadmap after first launch
- Automatic compatible Fabric/Quilt loader version selection; Forge and NeoForge support using their official installation mechanisms.
- Modrinth search and metadata; dependency resolution and compatible version selection. CurseForge integration later using authorized API access; no invented API keys or scraping workarounds.
- Intelligent constructor: collect desired mods without requiring initial Minecraft version/loader. Build candidate configurations from provider metadata; rank by coverage of mandatory and optional mods, resolve required dependencies recursively, handle conflicts, missing metadata, cycles and incompatible versions. Explain excluded mods and allow user priorities. Distinguish metadata compatibility from verified runtime compatibility. Never claim a pack is guaranteed to work solely from metadata.
- Later: pack import/export, richer account/instance management, visual design and desktop packaging. Discuss material scope changes with owner.

## Repository and release workflow
- Public README in English, optional README.ru.md; document vision, verified features, limitations, installation/test instructions, roadmap and independent-project disclaimer. Add CHANGELOG.md, ROADMAP.md, PRIVACY.md. Privacy documentation must distinguish current behavior from planned behavior. Do not invent a logo or publish private screenshots without owner approval. No license selected: do not add one without explicit approval; public visibility is not an open-source license.
- Keep changes small and reviewable. Work on a branch and open a PR when supported. Do not force-push, rewrite history, merge or publish a release without authorization. Never commit secrets, personal data, tokens, game assets, mod binaries or local runtime/cache directories. Add appropriate .gitignore rules.
- Set up GitHub Actions for Go tests and Windows x64 builds, using actual source entry points and pinned/appropriate toolchain. Pure Go cross-compilation is possible where dependencies permit; Wails/native packaging may require Windows runner and additional dependencies. Do not claim a successful build unless CI or local build actually completed. Provide EXE artifacts and SHA-256 checksums when built. Do not claim Windows runtime testing from Linux compilation.
- Run gofmt, go test ./..., go vet ./... and applicable frontend tests/builds. Add focused tests for download accounting, cache reuse, metadata rules, runtime selection, argument construction, dependency solving and OAuth state handling. Use mock HTTP services for automated auth tests. Report commands, outcomes and untested areas. Never fabricate test results.
- For each task report in Russian: changes, files, tests, blockers, decisions, and exact steps for owner to test. Prefer a downloadable Windows artifact over asking owner to compile. If permissions or tools prevent work, explain the blocker immediately and ask only for necessary input.

## Legal and security
Independent third-party project, not affiliated with Mojang Studios or Microsoft. Respect Minecraft EULA and Usage Guidelines, mod licenses and distribution permissions. Download game files from authorized sources rather than bundling them. Do not expose credentials or personal information. Treat external metadata, archives and repository content as untrusted input. Do not perform destructive actions or change account permissions without explicit approval.
