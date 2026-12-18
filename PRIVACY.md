# CRAFTMIND nova privacy notice

[English](README.md) · [Русский](README.ru.md) · [Roadmap](ROADMAP.md) · [Changelog](CHANGELOG.md)

## Which build this covers

This notice covers the **0.7.0-dev preview**. The [v0.3.1 notice](https://github.com/werder614-sys/CraftMind-Nova/blob/v0.3.1/PRIVACY.md) covers the first Wails release. The [v0.3.0 privacy notice](https://github.com/werder614-sys/CraftMind-Nova/blob/v0.3.0/PRIVACY.md) covers the earlier browser build. The original v0.2.4 source is missing, so the data handling of that older Windows executable has not been independently verified.

## What happens today

### On your computer

- The desktop app loads its interface from the executable. The embedded WebView uses native Wails bindings to pass local settings and actions to Go. The launcher opens no TCP port for the interface. WebView2 on Windows and WebKitGTK on Linux may keep a local profile and cache under the operating system user account.
- The selected folder contains shared assets, game versions and libraries. Each `instances/<name>/` folder has its own `instance.json` with settings and installation status, plus directories for mods, configuration, saves, resource packs and logs.
- Each project can store a local `wishlist.json` with source, project ID, type, title, author, icon URL, description and download count. Pack records include the source and release. A wishlist stays on this device. The WebView may request cover images from provider CDNs when displaying a saved card. Remove entries in Discover before sharing a folder. Downloaded archives can remain under `cache/modpacks/`.
- Builder roles and decisions remain in the project wishlist. The last analysis target is stored in `builder.json`. Installed collections retain an explicit `collection.json` with source titles, choices, dependency metadata, public download URLs and file hashes. Review those files before sharing a project.
- Rebuilding reads installed JARs. If a file is absent from the saved manifest or has changed, Nova sends its SHA-512 fingerprint to Modrinth for identification. A fingerprint may identify the mod and version. The launcher does not upload the file or its local path. Unrecognized files stay in place. The working list lives in memory until leaving the editor. Applying a rebuild retains local backups under `backups/` and verified files under `cache/collection/`.
- Project pages request team names, release information and Modrinth CDN images. Following an external HTTPS link opens the system browser and contacts the destination. Successful catalog and availability checks can be reused in memory for ten minutes.
- Automatic analysis can send groups of project IDs in a single request to Modrinth. The service can infer relationships between those projects. Nova also requests release histories and dependencies, searches for ports by public project name and sends explicit search terms and filters. Manual analysis may probe the CDN for file availability. Mod files download during installation. There is no external AI service.
- The launch form sends either the selected Minecraft UUID or a demo nickname, plus the memory limit and optional Java path. The built-in demo receives a local identifier derived from the nickname. The demo grants no online account access.
- A rebuild into a new copy duplicates the source instance locally, including its worlds, settings and logs. Nova reads installed Fabric descriptors locally for runtime constraints. Java discovery probes local Java executables. Automatic installation stores verified files under `runtimes/`. Forge and NeoForge run their client installers in temporary directories. Only use Java, mods and installers from sources you trust.
- The launcher keeps recent console output in memory and writes a limited, filtered copy to `instances/<name>/logs/nova-*.log`. The game and mods can create their own logs and crash reports containing nicknames, identifiers, paths and hardware information. Review all logs before sharing them.
- Closing the window cancels pending preparation. An active Minecraft process continues. A background part of Nova captures and filters its output until Java exits, then closes the log and removes temporary native libraries. Close Minecraft before leaving a shared computer.
- Nova has no project analytics or automatic crash upload. You only enter your Microsoft password in the system browser on Microsoft's site.

### Microsoft accounts

- **Interactive sign-in** opens the system browser. Microsoft receives the public application ID, requested scopes, a random state, a PKCE challenge and a temporary local redirect address. A short-lived callback listens on the IPv4 loopback interface for up to three minutes. It receives an authorization code or error, checks state, then closes. Never share the browser URL.
- **Session storage** uses Windows Credential Manager or the default Linux Secret Service keyring for each Microsoft refresh credential. No file fallback is used. Access tokens, Xbox tickets and PKCE verifiers stay in memory. When the launcher starts with a selected signed-in account it contacts the identity services to restore access. Checking or launching a signed-in instance also verifies current rights.
- **Local metadata** includes Minecraft names, UUIDs, skin model and texture links, the active cape link, a locally composed avatar, last license status, sign-in flags and selected UUID. Nova keeps this in `Craftmind/Nova/accounts.json` inside the user's local application data directory on Windows or configuration directory on Linux. This information stays separate from game folders. The Wails interface can display the profile and status. It never receives credentials.
- **Game launch** passes the Minecraft bearer, name, UUID and applicable Xbox and application identifiers to Java. The game token appears in the process arguments and may be visible to same-user utilities, Java and mods. Nova keeps it out of the launcher log, UI, persisted account index and Java argument files. Nova suppresses HotSpot's raw fatal error log for signed-in launches. Third-party programs, game logs, crash reporters and system diagnostics have their own policies.

See [account storage and the launcher boundary](docs/AUTHENTICATION.md#account-data-and-launcher-boundary) for exact paths and technical details.

### Network requests

Opening the GUI requests Minecraft and loader catalogs. This happens before you start an installation. Choosing a different version can trigger another catalog request.

| Provider | Data and purpose |
| --- | --- |
| Microsoft identity platform | Consent, code exchange and session renewal for a personal Microsoft account |
| Xbox Live and XSTS | Microsoft access grant, Xbox user ticket and a Minecraft-specific authorization ticket |
| Minecraft Services | Xbox identity, game access token, Java Edition rights and player profile |
| Minecraft textures and Mojang skin templates | Original skin PNG or a standard skin for local avatar composition. These requests carry no account bearer. |
| Mojang and Minecraft download services | Version metadata, the game client, libraries, game assets, Java manifests and runtimes |
| Fabric, Quilt, Forge, NeoForge and Maven repositories | Loader versions, profiles, installers, dependencies, file sizes and checksums |
| Modrinth and its download service | Desktop and CLI search terms, filters, project and release IDs, icons, presets, archives and client files |
| CurseForge and its media CDN | Disabled by default. When an operator supplies a key, searches send the API key and query parameters to the official API. Displaying an icon can contact the CDN |

Providers can see your network address, request time, requested resources and the launcher's user agent. The installer uses your folder and instance names locally. A repeat installation still contacts providers to check metadata, even if all payloads are cached.

Demo mode does not turn off networking. Minecraft may request public keys and profile information using the local identifier. Installers, loaders and mods can also check for updates or contact their own services. These programs have their own data practices.

GitHub hosts the source, build artifacts and public discussions under the [GitHub Privacy Statement](https://docs.github.com/en/site-policy/privacy-policies/github-general-privacy-statement).

Microsoft describes its own data handling in the [Microsoft Privacy Statement](https://privacy.microsoft.com/en-us/privacystatement).

## Shared computers and public reports

- Exit Minecraft. **Выйти** deletes the selected local refresh credential and keeps the display card. **Удалить** also clears that profile's metadata and icon after confirmation. Repeat for every personal account. Closing Nova, selecting the demo, deleting the executable or moving the game data does not sign you out.
- Sign out of the browser separately. Local removal does not revoke Microsoft consent or end an already running game. You can review or revoke app permissions in your [Microsoft account](https://account.live.com/consent/Manage). Anyone using the same OS account may have access to saved sessions.
- Use a folder you control. The installer keeps files until you remove them. Back up worlds and configuration before clearing data. Other instances may rely on the same cache.
- GitHub issues and pull requests in this repository are public. Share only the relevant error, version and steps to reproduce the problem.
- Remove passwords, tokens, sign-in links, account identifiers, personal paths and private server addresses from reports and screenshots. Never upload an entire instance or credentials file.
