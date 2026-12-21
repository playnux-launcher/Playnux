<h1 align="center">Playnux</h1>

<p align="center">
  A game library manager for Linux, inspired by Playnite.
</p>

<p align="center">
  <img src="https://img.shields.io/github/v/release/playnux-launcher/Playnux?style=for-the-badge&labelColor=111827" />
  <img src="https://img.shields.io/badge/STATUS-ALPHA-f59e0b?style=for-the-badge&labelColor=111827" />
  <img src="https://img.shields.io/badge/PLATFORM-LINUX-8B5CF6?style=for-the-badge&logo=linux&logoColor=white&labelColor=111827" />
  <img src="https://img.shields.io/badge/LICENSE-MIT-22c55e?style=for-the-badge&labelColor=111827" />
</p>

Playnux brings your games together on Linux. Browse your library in list, grid, or Big Picture mode, launch installed games, and see community compatibility reports alongside their artwork and trailers.

Playnux was written from scratch. Playnite's source code was consulted as a reference for the library architecture, data models, and features.

![Playnux game details](docs/screenshots/details.png)

| Cover grid | Big Picture |
| --- | --- |
| ![Cover grid](docs/screenshots/grid.png) | ![Big Picture](docs/screenshots/big-picture.png) |

## Features

- **Stores:** Steam, Epic Games, GOG, and Xbox integrations.
- **Built-in local sources:** the built-in Local games plugin adds Linux and Flatpak shortcuts.
- **Emulation:** the built-in Emulation plugin detects supported emulators, manages ROM folders and emulator profiles, and launches ROMs through them.
- **Compatibility:** ProtonDB reports, anti-cheat status for PC games, and Proton recommendations based on community reports and configurable Proton/Wine runners.
- **Metadata and artwork:** official store data, IGDB, and SteamGridDB.
- **Themes:** built-in Playnux Dark plus installable library and Big Picture themes.
- **Plugin catalog:** install and remove external plugins and themes from Settings.
- **Local-first:** your library lives in a local SQLite database on your machine.

Built with Go and [Wails](https://wails.io/).

## Alpha 0.4.0

This is an early alpha for Linux x86-64. The core works, but expect rough edges and bugs. Some games require a store client, an emulator, or a configured compatibility runner.

External plugins are loaded from `~/.local/share/playnux/plugins` (or `PLAYNUX_PLUGIN_DIR`). Open **Settings → Plugins and stores → Plugin catalog** to install or remove a plugin from the community catalog. The catalog checks the exact version, SHA-256 and Ed25519 signature approved in its registry. See the [roadmap](docs/ROADMAP.md).

## Install

Download the package for your system from [GitHub Releases](https://github.com/playnux-launcher/Playnux/releases). Run the appropriate command from your download directory.

```sh
# Fedora, Nobara, and other DNF-based distributions
sudo dnf install ./playnux-0.4.0-alpha-linux-amd64.rpm

# Debian and Ubuntu systems with WebKitGTK 4.1
sudo apt install ./playnux-0.4.0-alpha-linux-amd64.deb
```

To install as your user, use the binary archive. It needs the GTK3, WebKitGTK 4.1, and X11 runtime libraries.

```sh
tar -xzf playnux-0.4.0-alpha-linux-amd64.tar.gz
cd playnux-0.4.0-alpha-linux-amd64
sh install.sh
```

The installer adds a desktop entry and links `~/.local/bin/playnux` to the installed binary in `~/.local/opt/playnux/`. Open Playnux from the application menu, or run `~/.local/bin/playnux --version` to verify the installation. `sh install.sh --uninstall` removes the app and keeps your library and preferences.

To verify downloads against `SHA256SUMS`, run this in the download directory:

```sh
sha256sum --check --ignore-missing SHA256SUMS
```

## Optional API keys

You can import and launch games without setting up API keys. Each key enables a specific integration.

- **Steam Web API** adds owned games to the library import through Valve's API. To try the local import first, open **Settings → Plugins and stores → Steam**, click **Detect account**, leave the API key blank, and click **Save account**. Playnux imports installed games and also tries to read your public Steam library when available. [Get a Steam Web API key](https://steamcommunity.com/dev/apikey)
- **SteamGridDB** adds cover art, logos, and backgrounds. Generate a key in your SteamGridDB account preferences and paste it in **Settings → SteamGridDB**. [Get a SteamGridDB API key](https://www.steamgriddb.com/profile/preferences/api)
- **IGDB** adds game information such as descriptions and genres. Register an app through Twitch and enter its Client ID and Client Secret in **Settings → IGDB**. [Twitch Developer Console](https://dev.twitch.tv/console/apps) · [IGDB setup guide](https://api-docs.igdb.com/#getting-started)

Keys are stored only on your machine. I’ll explore whether a metadata service just for Playnux could remove the need for personal keys and compare approaches before choosing one. See the [roadmap](docs/ROADMAP.md).

Game data is provided by [IGDB.com](https://www.igdb.com/).

## Updates and language

Playnux checks GitHub Releases on startup. You can also choose **Check for updates** in the application menu. The binary archive installation can download and verify a compatible update from within Playnux. Restart the app to finish. Package-managed installs use the release page to get the new RPM or DEB.

Library migrations run on startup inside a SQLite transaction. Playnux saves a private backup beside the database before it migrates an existing library.

English is the default. Choose **Settings → Appearance and performance → Language** to use Brazilian Portuguese. Missing translations fall back to English.

## Privacy

Playnux runs entirely on your machine. Your library and preferences are stored locally. Store logins are used only to connect to the stores from your own computer and are never shared with anyone.

Playnux contacts external services for store authentication and library synchronization, metadata, artwork, compatibility reports, package downloads and update checks.

Store sessions are encrypted with AES-256-GCM. The local encryption key is stored in the operating system keyring (Secret Service/KWallet on Linux, Credential Manager on Windows, Keychain on macOS). If no keyring is available, Playnux falls back to the legacy `playnux.db.key` file with `0600` permissions; existing key files are migrated to the keyring when it becomes available, preserving saved sessions. If encrypted sessions exist but their key is unavailable, Playnux refuses to create a replacement key. Catalog packages are signed with Ed25519 over their id, version, and SHA-256. New catalog installs retain the signed archive and compare the installed `.so` with its signed copy before loading it. Older catalog installs without a retained archive keep working until reinstalled, but receive only the sidecar signature check.

## Build from source

Install Go 1.26.0 or newer and Node.js 22.12 or newer. The setup target installs the Linux development libraries, Wails CLI, Go modules, and frontend packages. It asks for `sudo` to install system packages.

A newer Go patch release is fine for the application itself. Plugins are stricter: Playnux opens a plugin `.so` with Go's `plugin.Open`, which compares package hashes, so the plugin must be built with the **same Go version, build tags, path normalization, and `github.com/playnux/core` source** as the running binary. Official releases use Go 1.27.2, `-trimpath`, and `-tags gtk3,production`; the `GO_VERSION` values in the Playnux and [Playnux-Plugins release workflows](https://github.com/playnux-launcher/playnux-plugins/blob/main/.github/workflows/release.yml) are kept in sync. Use the toolchain of the binary you are targeting when building a plugin, not simply the newest Go. The [Playnux-Plugins README](https://github.com/playnux-launcher/playnux-plugins#readme) explains the build and tags in more detail.

```sh
make setup
make test
make build
make package-linux
```

With `wails3` on your `PATH`, `make build` creates `bin/playnux`. `make package-linux` adds the RPM, DEB, binary archive, and checksums under `bin/release/` for the build machine's architecture.

## Preview the interface

Run `make dev-view` from this repository to open the browser preview on
`127.0.0.1:9246`. It uses sample plugin data and reads the local fixture in `.playnux-preview/`
when present. Otherwise it uses demo games and public Steam artwork. Use
`screen` with `plugins`, `installed`, `downloads`, `settings`, `library`,
`properties`, `grid`, `big-picture`, or `notifications` to open a specific view.
With the SDK checkout beside Playnux, use `/?theme=theme-example` to preview an
independent theme frontend. Add `scale=140` to preview larger text or `empty=1` to show an
empty library (for example, `/?empty=1&screen=grid`).

Run `make dev` to build and launch the native application with its data isolated
under `/tmp/playnux-dev`.

## Support the project

Playnux is free and open source, and it is built and maintained by one person in their spare time. If it is useful to you, a donation helps me keep working on it and cover future hosting costs.

- [GitHub Sponsors](https://github.com/sponsors/Ywtoo)
- [Ko-fi](https://ko-fi.com/ywtoo)

Not able to donate? Starring the repository, reporting bugs, and sharing Playnux with other Linux gamers helps just as much.

## Roadmap

See the [roadmap](docs/ROADMAP.md) for alpha stabilization, plugin APIs, themes, and an exploration of metadata options.

## Feedback and contributing

Bug reports and ideas are welcome in [Issues](https://github.com/playnux-launcher/Playnux/issues). When reporting a bug, include your Linux distribution, the affected game or integration, and steps to reproduce it. If available, include the message from **Game notifications**.

## License

Released under the [MIT license](LICENSE.md). See the [third-party credits](CREDITS.md).
