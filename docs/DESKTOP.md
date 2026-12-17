# Wails desktop architecture

[Installation](../README.md#install-and-run) · [Build commands](../README.md#build-and-test) · [Data handling](../PRIVACY.md)

## Window and assets

[cmd/gui/main.go](../cmd/gui/main.go) embeds the `frontend` directory and passes its filesystem to Wails v2. The production WebView loads these files in process. Wails uses a virtual origin internally. Nova creates no HTTP listener, application routes, WebSocket server or external browser process for the UI.

The production build uses the `desktop,production` tags. Windows uses the installed WebView2 Runtime, with `wv2runtime.error` for missing prerequisites. Linux uses GTK 3 and the `webkit2_41` tag. The Russian UI has a navigation bar, a scrollable library or catalog, a collapsible console and a persistent account and Play bar. No bundler or JavaScript package installation is needed.

## Bound methods and data flow

[App](../cmd/gui/bindings.go) is the only type bound to the production WebView. The [JavaScript adapter](../cmd/gui/frontend/bridge.js) uses the Go methods injected into `window.go.main.App` and the Wails event and quit functions. Only the application origin can call these methods. The page blocks script-initiated network requests and permits provider images from an explicit CDN list with its content security policy and disables file drops. Catalog access stays in Go.

| Binding | Effect |
| --- | --- |
| `Initial` | Read defaults, available memory, the public account view and the latest job snapshot. |
| `SignIn`, `SelectAccount`, `RefreshAccount` | Add or reauthorize a profile, select a saved UUID or the demo, or refresh online access and the local avatar. |
| `SignOut`, `RemoveAccount`, `CancelAccount` | Clear a local session, remove its profile or cancel a pending operation by its ID. |
| `Catalog`, `Loaders`, `Instances`, `DiscoverJava` | Read provider metadata, local records and Java details. Catalog requests and probes have separate deadlines. |
| `Search`, `PackVersions` | Query [catalog providers](../internal/content) and list supported Modrinth archives. |
| `EditWish`, `Target` | Persist local categories and decisions and read the selected game and loader. |
| `Analyze`, `Candidates`, `CancelAnalysis` | Run a bounded [collection analysis](BUILDER.md), try alternatives on a copy or cancel the query. |
| `InstallCollection` | Resolve a confirmed snapshot in Go and start a staged installation. |
| `InstallPack` | Start a cancellable staged installation using an official version ID. |
| `CreateProject`, `Wishlist`, `ChangeWishlist` | Create an empty instance and read or change its metadata list. |
| `Install` | Validate a request and start asynchronous installation or repair. |
| `Check`, `Play` | Reload the installed record, then prepare or run the selected game. The WebView cannot select an arbitrary main class or JVM argument list. |
| `Cancel` | Cancel preparation for the specified job ID. |
| `Stop` | Ask for confirmation in a native dialog. Check both job ID and PID again before signaling the process. |

The [launcher service](../internal/launcher) owns the job lock, cancellation and status. It delegates to [install](../install), [Java discovery](../internal/javaruntime), [authentication](../internal/auth) and the [launch engine](../internal/launch). The CLI stays independent. The Wails error formatter and the job completion handler share the same user-facing error mapping. The launch engine filters process output before publishing or writing it.

### Events and component state

1. [app.js](../cmd/gui/frontend/app.js) registers the `nova:status` and `nova:accounts` listeners before requesting `Initial`. Each channel has its own job IDs and increasing revisions.
2. The service coalesces frequent changes through a single pending signal. It sends full snapshots, including at most 200 recent log lines, with an 80 ms interval during bursts. It waits for changes when idle. Output continues to the filtered log independently of UI refreshes.
3. [store.js](../cmd/gui/frontend/store.js) rejects stale or duplicate revisions from bindings and events. It tracks pending actions and ignores late replies for an older loader or data folder. [Components](../cmd/gui/frontend/components) render controls, catalog choices, instances, Java, progress and the console. Text from instances and logs uses text nodes.
4. To add a page, register its setup function in `app.js` and subscribe to the shared store. Keep toolkit access in `bridge.js` and job logic in the service. Add a binding only when a new backend operation is needed.

The store keeps one selection across both views. Each search, release query and wishlist load has its own generation guard. [Discover](../cmd/gui/frontend/components/browse.js) renders provider data as text and stores selection metadata separately from downloads. See [integration checks](DISCOVERY.md).

## Account boundary

The [account coordinator](../internal/launcher/accounts.go) serializes account operations with installation and game preparation. A late click cannot switch the identity while a game is starting. The UI submits only the active UUID for an online request. Go verifies it against the selection and resolves a live identity after downloads. The UI receives profile and progress information, never a command line, token or OAuth URL.

The only browser interaction is the [Microsoft flow](AUTHENTICATION.md). A temporary OAuth callback accepts the response and brings Nova back to the foreground. Closing the window cancels a pending login. Account metadata is independent of the instance directory and of the Wails WebView profile.

## Window and game lifetime

The title-bar close button triggers the Wails close hooks. They stop UI delivery, cancel catalog reads, Java probes and unfinished preparation. During an install, verified files stay in the shared cache. The application preserves the previous data folder selection rules and instance JSON format.

Before starting Java, the service transfers ownership of the job under the same lock used for closing the window. Closing before this point cancels preparation. Closing after it leaves the game context alive, including the interval before the PID arrives. A late Cancel request cannot become a Stop command. After Wails destroys the window, the Go process waits for outstanding work. It drains both game streams, records the exit code and any new crash report, then releases the instance's temporary native files. A new window does not attach to an existing process.

**Остановить игру** is a separate, confirmed operation. The launch engine first requests a normal close and allows 15 seconds before forcing termination. Save your world first.

## Testing

[CI](../.github/workflows/verify.yml) runs the Go suite, frontend tests, a separate native test and a packaged app check. The native test needs a graphical desktop with the platform WebView. Windows uses the initial OS thread for the WebView2 COM apartment.

On Windows x64 with WebView2 installed, run the following command from the repository root.

```sh
go test -v -count=1 -timeout 90s -tags desktop,production,wv2runtime.error,nativecheck -run '^TestNativeWindow$' ./cmd/gui
```

On Linux with the development libraries, `dbus-run-session`, Xvfb and `xauth` installed, use the following command.

```sh
dbus-run-session -- xvfb-run -a -s "-screen 0 1366x900x24" go test -v -count=1 -timeout 90s -tags desktop,production,webkit2_41,nativecheck -run '^TestNativeWindow$' ./cmd/gui
```

The [native fixture](../cmd/gui/native_test.go) opens the real window with a temporary instance, a test-only probe and an in-memory provider transport. It exercises initialization, validation, cancellation, installation, cache reuse, progress and shutdown. It clicks Check and Play on an incomplete profile to verify that preparation errors reach the console before Java starts. The parent test removes the temporary WebView2 profile after the window process exits. It never authenticates, downloads Minecraft or starts a game. The [package check](../.github/scripts/check_package.py) independently starts the shipping executable outside the checkout, verifies a visible window and checks that the launcher has no listening TCP socket. It finishes by sending the native window-close request.

The [account fixture](../cmd/gui/account_native_test.go) handles simulated browser callbacks and service responses inside the native test. It checks cancel, sign-in, avatar loading, license states, refresh, sign-out, reauthorization, switching between two saved profiles and the demo, and confirmed deletion. A third sign-in without Java rights must leave the previous selection intact. No real user account is involved.

The separate `TestNativeVault` CI step exercises save, replacement, read and delete using a random value in a test-only namespace. After each write a fresh process reads the value and checks its digest. Linux CI starts a temporary keyring on an isolated D-Bus session.

Use a copy of an existing data folder for manual acceptance. Check Nova Test, launch the demo, confirm Fabric in the latest log and close Nova while the game is still open. After normal game exit, inspect `instances/Nova Test/logs/nova-*.log` for the exit code. This manual path requires a compatible graphics driver and game files. Use the [account checklist](AUTHENTICATION.md#manual-acceptance) separately for real sign-in and multiplayer.
