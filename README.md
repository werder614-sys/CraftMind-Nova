# CRAFTMIND nova

**English** · [Русский](README.ru.md) · [Roadmap](ROADMAP.md) · [Changelog](CHANGELOG.md) · [Privacy](PRIVACY.md)

**Choose your mods first.** CRAFTMIND nova is an independent launcher and modpack builder in development for Minecraft: Java Edition. The goal is to find a Minecraft version and mod loader that fit your mod list and explain any conflicts.

> **Installation preview · v0.2.4-reconstructed.1**
> This build downloads files. It cannot sign in, install Java or launch Minecraft yet. The original v0.2.4 source is missing. This reconstruction builds on the [original v0.2.0 Go archive](archive/Craftmind-Nova-Go-v0.2.0-source.zip) ([SHA-256](archive/Craftmind-Nova-Go-v0.2.0-source.zip.sha256)).

## What you can do today

- Create named instances in a local browser interface. Select a Minecraft release, then choose Vanilla, Fabric or Quilt and a loader version from the catalog.
- Install Fabric API and Sodium from Modrinth with the Fabric preset. The installer checks file sizes and provider hashes when available.
- Follow overall download progress in bytes, see cache hits and cancel a transfer. Repeat the installation to reuse verified files. Instances share assets and libraries while keeping mods, saves and settings separate.
- Use the command-line tools to search Modrinth or rank Minecraft and loader combinations from a list of declared targets.

The [planned builder](ROADMAP.md#build-a-pack-from-the-players-mod-list) will let you mark a minimap and a world generation mod as required, for example, and a performance mod as optional. If the third mod needs a different loader, nova should show which combination keeps both required mods and explain the trade-off. A metadata match still needs testing in the game.

## Try Nova Test on Windows x64

1. Download the **CRAFTMIND-nova-windows-x64** artifact from a successful [GitHub Actions run](https://github.com/werder614-sys/CraftMind-Nova/actions). Sign in to GitHub if prompted. Extract the ZIP and open **Craftmind-Nova.exe**. The interface opens in your browser in Russian. No developer tools or administrator access are required.
2. Keep the **Nova Test** settings below. Choose a writable data folder of your own. For a first test, use an empty folder away from other launchers.
3. Select **Установить сборку** (Install). Watch the file count and overall progress. Wait for **Файлы установлены** (Files installed).
4. Repeat with **Проверить и дозагрузить** (Check and complete). With unchanged metadata and intact files, the payloads should come from cache. Internet access is still needed for catalogs.
5. Select **Завершить** (Quit) before closing the tab. Closing the tab alone leaves the local process running.

| Nova Test | Reference configuration |
| --- | --- |
| Game | Minecraft: Java Edition 1.21.1 |
| Loader | Fabric Loader 0.16.10 |
| Mods | Fabric API and Sodium from Modrinth |
| Observed first download | 3,971 of 3,971 files · 887.32 MiB · 100% |
| Observed repeat download | 3,971 cache hits · 0 payload bytes transferred |

The reconstructed installer reproduced the original Windows screenshot's download totals in a Linux test. Provider updates can change these numbers. This test covered file installation only. A successful game launch remains the [First Launch milestone](ROADMAP.md#windows-acceptance-test).

<details>
<summary>Build and test from source</summary>

Use Go 1.25 or newer. The browser assets are embedded in the Go binary. There are no third-party Go modules or frontend packages to install.

```sh
go test ./...
go vet ./...
go run ./cmd/gui
```

For the original JSON analyzer and download commands, see [demo.json](demo.json). Run these examples in a shell that supports input redirection.

```sh
go run ./cmd/craftmind < demo.json
go run ./cmd/craftmind search sodium
go run ./cmd/craftmind versions sodium
go run ./cmd/craftmind catalog
go run ./cmd/craftmind demo nova-demo
```

The last command downloads the sample into a standalone folder. The CLI also accepts `install ROOT MC` followed by `loader ROOT MC fabric|quilt VERSION`. The analyzer ranks declared targets by coverage. It does not resolve dependencies or check runtime compatibility.

</details>

## Independence and licensing

CRAFTMIND nova is an independent project. It is not an official Minecraft product and is not affiliated with or endorsed by Mojang Studios or Microsoft.

No project license has been selected. The Minecraft EULA, Minecraft Usage Guidelines and individual mod licenses apply to their respective content.
