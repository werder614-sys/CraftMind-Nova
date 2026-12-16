# CRAFTMIND nova privacy notice

[English](README.md) · [Русский](README.ru.md) · [Roadmap](ROADMAP.md) · [Changelog](CHANGELOG.md)

## Which build this covers

This notice covers the **v0.3.1 Wails desktop release**. The [v0.3.0 privacy notice](https://github.com/werder614-sys/CraftMind-Nova/blob/v0.3.0/PRIVACY.md) covers the earlier browser build. The original v0.2.4 source is missing, so the data handling of that older Windows executable has not been independently verified.

## What happens today

### On your computer

- The desktop app loads its interface from the executable. The embedded WebView uses native Wails bindings to pass local settings and actions to Go. The launcher opens no TCP port for the interface. WebView2 on Windows and WebKitGTK on Linux may keep a local profile and cache under the operating system user account.
- The selected folder contains shared assets, game versions and libraries. Each `instances/<name>/` folder has its own `instance.json` with settings and installation status, plus directories for mods, configuration, saves, resource packs and logs.
- The launch form sends a demo nickname, memory limit and optional Java path directly to the application. The game receives a local identifier derived from the nickname. This is a demo identity. It grants no online account access.
- Java discovery probes local Java executables. Automatic installation stores verified files under `runtimes/`. Forge and NeoForge run their client installers in temporary directories. Only use Java, mods and installers from sources you trust.
- The launcher keeps recent console output in memory and writes a limited, filtered copy to `instances/<name>/logs/nova-*.log`. The game and mods can create their own logs and crash reports containing nicknames, identifiers, paths and hardware information. Review all logs before sharing them.
- Closing the window cancels pending preparation. An active Minecraft process continues. A background part of Nova captures and filters its output until Java exits, then closes the log and removes temporary native libraries. Close Minecraft before leaving a shared computer.
- This build has no Microsoft sign-in, project analytics or automatic crash upload. It never needs a Microsoft password.

### Network requests

Opening the GUI requests Minecraft and loader catalogs. This happens before you start an installation. Choosing a different version can trigger another catalog request.

| Provider | What the installer requests |
| --- | --- |
| Mojang and Minecraft download services | Version metadata, the game client, libraries, game assets, Java manifests and runtimes |
| Fabric, Quilt, Forge, NeoForge and Maven repositories | Loader versions, profiles, installers, dependencies, file sizes and checksums |
| Modrinth and its download service | Mod versions and files for the selected preset, or search terms and project IDs entered through the CLI |

Providers can see your network address, request time, requested resources and the launcher's user agent. The installer uses your folder and instance names locally. A repeat installation still contacts providers to check metadata, even if all payloads are cached.

Demo mode does not turn off networking. Minecraft may request public keys and profile information using the local identifier. Installers, loaders and mods can also check for updates or contact their own services. These programs have their own data practices.

GitHub hosts the source, build artifacts and public discussions under the [GitHub Privacy Statement](https://docs.github.com/en/site-policy/privacy-policies/github-general-privacy-statement).

## Planned sign-in

The following safeguards are requirements for [account support](ROADMAP.md). Minecraft Services API approval is pending.

| Planned action | Data and purpose | Safeguards |
| --- | --- | --- |
| Microsoft sign-in | A temporary authorization code lets the launcher request a session. | Use the system browser, OAuth with PKCE and a short-lived local callback. Never collect the player's password. |
| Ownership check | The launcher will exchange tokens with Xbox Live and Minecraft Services to verify entitlement and retrieve a player profile. | Keep tokens out of logs and interface URLs. Only send them to the intended service. |
| Session renewal | A refresh token may allow the launcher to renew access. | Keep it in the operating system's credential store, such as Windows Credential Manager. |

Microsoft describes its own data handling in the [Microsoft Privacy Statement](https://privacy.microsoft.com/en-us/privacystatement).

## Shared computers and public reports

- Use a folder you control. The installer keeps files until you remove them. Back up worlds and configuration before clearing data. Other instances may rely on the same cache.
- GitHub issues and pull requests in this repository are public. Share only the relevant error, version and steps to reproduce the problem.
- Remove passwords, tokens, sign-in links, account identifiers, personal paths and private server addresses from reports and screenshots. Never upload an entire instance or credentials file.
