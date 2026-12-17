# Microsoft accounts and Java Edition sessions

[Install Nova](../README.md#install-and-run) · [Desktop architecture](DESKTOP.md) · [Privacy](../PRIVACY.md) · [Manual acceptance](#manual-acceptance)

This document covers v0.4.0. The project owner confirmed Minecraft API approval for the public **CraftMind Nova** application. Approval permits the application to request access. Each player still needs an eligible account and a Java Edition profile.

## Sign-in flow

1. [Microsoft OAuth](../internal/auth/microsoft) opens the operating system's default browser for a personal Microsoft account. It requests `XboxLive.signin offline_access` at the Microsoft identity platform's `consumers` v2 endpoint. The registered public ID is `7175dc0e-a018-43c7-b826-89ee86bb0c4f`. A desktop build needs no client secret.
2. Each attempt creates a fresh random state, a PKCE verifier and an S256 challenge. An IPv4 listener binds to `127.0.0.1` on a free port and accepts a GET at `http://localhost:<port>/`. The app checks the peer, host, path, single-use response and state. The callback closes on completion, cancellation or after three minutes. The browser receives a static message. Nova raises its window and exchanges the code with the original redirect URI and verifier. The callback never serves the UI.
3. [Xbox Live and XSTS](../internal/auth/xbox) exchange the Microsoft access token for a user ticket, then a RETAIL ticket for `rp://api.minecraftservices.com/`. Nova checks the user hash across both replies. The user hash and Xbox user ID serve different purposes.
4. [Minecraft Services](../internal/auth/minecraft) receives the XSTS identity at `/authentication/login_with_xbox`. If that route is absent (404 or 405), Nova uses `/launcher/login` on the same service. The Minecraft access token stays in memory. The XUID can come from Xbox claims, the service response or the returned token's metadata. A token claim alone cannot authorize play.
5. Nova requests `/entitlements/license` with a new request ID. Only an absent endpoint (404 or 405) allows the older `/entitlements/mcstore` route. An empty list or an access denial never triggers a second opinion. It then reads `/minecraft/profile`, validates the Java name and UUID and selects the active skin and cape.
6. [Accounts](../internal/accounts) persists a profile only after the checks succeed and the OS credential store accepts the refresh token. Reauthorization must return the requested Minecraft UUID. Switching clears the previous in-memory game credential. On startup Nova restores only the selected signed-in profile.

The client uses HTTPS for provider requests, rejects redirects, bounds reply sizes and request times, and reports fixed errors instead of provider descriptions. For the public client settings see Microsoft's [authorization code flow](https://learn.microsoft.com/en-us/entra/identity-platform/v2-oauth2-auth-code-flow), [localhost redirect rules](https://learn.microsoft.com/en-us/entra/identity-platform/reply-url#localhost-exceptions) and [refresh token guidance](https://learn.microsoft.com/en-us/entra/identity-platform/refresh-tokens).

## What the license indicator means

| Live result | Behavior |
| --- | --- |
| `product_minecraft` | Show a confirmed Java Edition license once the profile is available. |
| `game_minecraft` without the product entry | Show subscription access. This is a right to play, consistent with Game Pass. Nova cannot see the billing plan or renewal date. |
| Empty list or unrelated products | Block the signed-in launch. A cached profile cannot override missing rights. |
| Java profile returns 404 after a positive entitlement | Ask the player to finish creating the profile. |
| Microsoft consent canceled, Xbox restriction, missing Xbox profile or unavailable service | Explain the specific problem. Keep the explicit demo selection separate. |

The indicator reflects the latest check. **Проверить** and **Играть** check access and profile again after downloads, just before building the command. Nova renews an absent or expiring game session through Microsoft, Xbox Live and XSTS and saves a rotated refresh credential before the next service call. A rejected Minecraft bearer allows one retry. A revoked refresh grant clears the local sign-in and requires an interactive login. Outages do not erase credentials.

## Account data and launcher boundary

| Location | Contents |
| --- | --- |
| Windows Credential Manager or Linux Secret Service | One Microsoft refresh credential per Minecraft UUID, scoped to the OS user and the project's public application ID. There is no plaintext fallback. |
| `%LOCALAPPDATA%\Craftmind\Nova\accounts.json` on Windows, `$XDG_CONFIG_HOME/Craftmind/Nova/accounts.json` or `~/.config/Craftmind/Nova/accounts.json` on Linux | Active UUID, names, UUIDs, last license results, local sign-in flags, active skin and cape URLs, model and cached head PNGs. This index cannot grant a session. |
| Wails bindings and `nova:accounts` | Display metadata, operation IDs, ordered progress, results and fixed errors. Account commands use only a local UUID or operation ID. No token or arbitrary browser URL comes from the UI. |
| Java process | A verified name, UUID and Minecraft access token, plus `msa`, the client ID and XUID when requested by the manifest. Signed-in launches use the same Vanilla, Fabric, Quilt, Forge and NeoForge preparation code as the demo. |

An empty `.accounts.lock` file beside the index coordinates credential rotation and profile changes across launcher windows. The operating system releases the lock when the operation ends or the process exits. No lock is held while waiting for the browser. An outdated window must reload after another window signs out.

[The renderer](../internal/skin) accepts Minecraft texture URLs, upgrades HTTP to HTTPS and downloads original PNGs without credentials. It composites the 8×8 face at (8, 8) and the hat at (40, 8) using alpha, then scales to 64×64 with nearest-neighbor sampling. It reuses a matching cached icon. If the texture is unavailable, it tries Mojang's standard Steve or Alex skin. A local placeholder remains when both the cache and the texture service are unavailable.

[The launch engine](../internal/launch) inserts the Minecraft token into the process argument array only at start. A Windows response file can contain JVM and classpath arguments only. The launcher filters console and log output, discards oversized lines and suppresses HotSpot's raw fatal-error file for signed-in sessions. Java, same-user process inspection tools, mods and third-party crash reporters may still see process arguments. Trust your runtime, mods and computer. Never publish raw game logs or process listings.

## Troubleshooting

| Symptom | Next step |
| --- | --- |
| Browser closed or login timed out | Click **Отменить**, retry, and finish in the default browser on the same computer. Check local loopback permissions. |
| Application rejected | The owner can verify the public desktop registration, `http://localhost` redirect and Minecraft API access for the project ID. Never substitute another client ID. |
| Xbox profile, family, age or region message | Check the personal account at [Xbox](https://www.xbox.com/) and complete the required account or family steps. |
| No Java entitlement or missing profile | Confirm the account and purchase or eligible subscription at [Minecraft](https://www.minecraft.net/). Complete Java profile setup there or in the official launcher, then refresh Nova. |
| Expired or revoked consent | Choose **Войти снова**. Select the original account. To use a different UUID, add another account. |
| Secure storage unavailable | Check Credential Manager on Windows. On Linux, start a graphical session with D-Bus and unlock the default Secret Service collection. |
| Service unavailable | Check connectivity and retry later. A failed online check cannot authorize play. |
| Accounts busy in another window | Wait for the operation to finish and retry. If Nova reports that the selection changed, reopen the stale window. |

**Выйти** removes the local credential while keeping the profile. **Удалить** also removes its local metadata and icon. Neither changes your worlds, Microsoft permissions or browser cookies. See the [shared-computer checklist](../PRIVACY.md#shared-computers-and-public-reports).

## Manual acceptance

Automated tests substitute service replies and never use a personal account to start Minecraft. The public OAuth redirect can be checked without signing in. That check cannot exercise token exchange, entitlement or multiplayer. Use a trusted computer and a real eligible account for the following steps.

1. Start the released desktop app and open the account menu at the bottom left. Cancel the first browser attempt and verify that the account selection stays unchanged. Repeat and sign in only on Microsoft's site.
2. Confirm return to Nova. Compare the Java name, license indicator, face, hat, skin model and optional cape with your Minecraft profile. Refresh after a skin change.
3. Restart Nova. Check silent restoration. Add a second account if available and switch back. Confirm the selected name before launching.
4. Choose **Nova Test** with Minecraft 1.21.1 and Fabric 0.16.10. Use **Проверить**, then **Играть**. Verify the Fabric line in the current log and the expected player in the full game. Join a compatible online-mode server that you have permission to use. Repeat on Vanilla and the other loaders as available.
5. Exit the game. Sign out and restart. The profile in the account menu should require sign-in. Reauthorize, then remove the account and confirm that saved games still exist. Sign out of the browser on a shared device.
6. Where suitable accounts are available, check access through an eligible subscription, missing rights, an uncreated profile and family restrictions. Report only the build, platform, step, and sanitized message. Do not share account links or tokens.
