# CRAFTMIND nova privacy notice

[English](README.md) · [Русский](README.ru.md) · [Roadmap](ROADMAP.md) · [Changelog](CHANGELOG.md)

## Which build this covers

This notice describes the installer in this repository, **v0.2.4-reconstructed.1**. The original v0.2.4 source is missing, so the data handling of the older Windows executable has not been independently verified.

## What happens today

### On your computer

- The GUI starts a local HTTP server on `127.0.0.1` and opens the system browser. The form sends the instance name, data folder, Minecraft version, loader settings and optional mod selection to that local process.
- The selected folder contains shared assets, game versions and libraries. Each `instances/<name>/` folder has its own `instance.json` with settings and installation status, plus directories for mods, configuration, saves, resource packs and logs.
- The installer keeps its progress and activity log in memory. Selecting **Завершить** (Quit) stops the local server. Closing the tab alone does not stop it. Browser history and downloaded files can remain on the device.
- The current installer has no Microsoft sign-in, project analytics or automatic crash upload. It does not need your Microsoft password.

### Network requests

Opening the GUI requests Minecraft and loader catalogs. This happens before you start an installation. Choosing a different version can trigger another catalog request.

| Provider | What the installer requests |
| --- | --- |
| Mojang and Minecraft download services | Version metadata, the game client, libraries and game assets |
| Fabric, Quilt and their Maven repositories | Loader versions, profiles, libraries, file sizes and checksums |
| Modrinth and its download service | Mod versions and files for the selected preset, or search terms and project IDs entered through the CLI |

Providers can see your network address, request time, requested resources and the launcher's user agent. The installer uses your folder and instance names locally. A repeat installation still contacts providers to check metadata, even if all payloads are cached.

GitHub hosts the source, build artifacts and public discussions under the [GitHub Privacy Statement](https://docs.github.com/en/site-policy/privacy-policies/github-general-privacy-statement).

## Planned sign-in and game launch

The following safeguards are requirements for [First Launch](ROADMAP.md). Minecraft Services API approval is unconfirmed.

| Planned action | Data and purpose | Safeguards |
| --- | --- | --- |
| Microsoft sign-in | A temporary authorization code lets the launcher request a session. | Use the system browser, OAuth with PKCE and a short-lived local callback. Never collect the player's password. |
| Ownership check | The launcher will exchange tokens with Xbox Live and Minecraft Services to verify entitlement and retrieve a player profile. | Keep tokens out of logs and interface URLs. Only send them to the intended service. |
| Session renewal | A refresh token may allow the launcher to renew access. | Keep it in the operating system's credential store, such as Windows Credential Manager. |
| Launch diagnostics | Game output, errors and exit status help explain failures. | Provide a local launch log with credentials redacted. |

Microsoft describes its own data handling in the [Microsoft Privacy Statement](https://privacy.microsoft.com/en-us/privacystatement).

## Shared computers and public reports

- Use a folder you control. The installer keeps files until you remove them. Back up worlds and configuration before clearing data. Other instances may rely on the same cache.
- GitHub issues and pull requests in this repository are public. Share only the relevant error, version and steps to reproduce the problem.
- Remove passwords, tokens, sign-in links, account identifiers, personal paths and private server addresses from reports and screenshots. Never upload an entire instance or credentials file.
