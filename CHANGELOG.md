# Changelog

## 0.4.5-alpha — Alpha

### Big Picture selection

- Keep a game selected from Installed or Favorites when returning to the home
  shelf, even when it is outside the ten most recently played games.
- Focus Play after confirming a game so it can be launched immediately.

## 0.4.4-alpha — Alpha

### Plugin stability and context menus

- Validate plugin packages before installation and roll back failed replacements
  without disturbing the previous installation.
- Report plugin manifest/API mismatches with actionable diagnostics and isolate
  incompatible plugins so the rest of the app can start.
- Use one System-owned game context menu across themes and suppress WebView
  browser menus in System, theme, and plugin pages.
- Allow `make dev` to build local plugin changes from a dirty checkout; official
  release builds still require a clean checkout.

## 0.4.3-alpha — Alpha

### Plugin updates

- Add an **Update all** action for installed catalog plugins with compatible
  updates, using the existing sequential install queue and per-plugin progress.
- Skip external packages whose IDs are provided by built-in sources before
  opening their Go binaries. This prevents stale Local/Emulation packages from
  producing ABI errors after those integrations moved into Playnux.

## 0.4.2-alpha — Alpha

### Catalog signing key

- Add the rotated official catalog verification key while retaining the previous public key for existing entries.

## 0.4.1-alpha — Alpha

### Update installation

- Recognize the user-level installation created by `install.sh` so the in-app updater can replace it and preserve the previous binary.

## 0.4.0-alpha — Alpha

### Core architecture and APIs

- Consolidate the System UI boundary: generic plugin lifecycle/settings/actions,
  Core-side metadata sync/status, artwork download/optimization helpers, unified
  file picker, and separated runtime lifecycle hooks that stay out of bindings.
- Add generic action types for store/local/emulation/artwork operations and keep
  declared plugin actions as the only execution path; preserve `apiVersion` 3
  and add plugin API minor version 1 (`apiMinorVersion`).
- Compile Local games and Emulation as built-in plugins with manifests, actions
  and HTML pages, and migrate themes (default, Steam-like, SDK examples) to
  `getGames` queries with `gamesUpdated`/`libraryChanged` instead of a full
  library snapshot.
- Rename plugin action dispatch to `Run` in the public API and plugin pages.

### Themes and interface

- Close the Theme API at bridge and runtime version 3 (`/theme-runtime/v3/`),
  with Core `getGames` queries, optimized artwork, preferences, plugin actions,
  and incremental `gamesUpdated`/`libraryChanged` updates instead of a full
  library snapshot.
- Run Playnux Dark as a built-in HTML theme package through the same sandboxed
  frame and Theme API as installed themes; remove the duplicate native library
  and Big Picture renderer and show the System recovery panel when a theme
  fails.
- Apply the Reduce visual effects preference and the OS reduced-motion setting
  through `reducedEffects`/`data-reduced-effects` and shared solid tokens.
- Page the Steam-like Grid and Big Picture through Core queries and expose the
  shared runtime helpers, tokens, and reduced-effects contract in the SDK docs.

## 0.3.0 — Alpha

### Core architecture and APIs

- Split the Core into domain packages and separate System UI and theme API
  contracts, making the Wails host a transport adapter.
- Move Linux game discovery into the Core sources area and unify manual and
  detected game additions behind `AddGame`, including custom launch commands.

### Plugin store

- Keep the catalog list mounted while an install or update runs, preserving its
  scroll position instead of jumping back to the top.
- Show queued, installing, updating, and completed states on each plugin card,
  with overall download progress and completion status.

### Core and plugins

- Add `GetGameData` and `AddGameData` for the complete game record and
  plugin-owned namespaces, with Core-managed SQLite persistence and migration
  of saved compatibility data.
- Queue missing game data in small background batches and refresh expired
  plugin data gradually. Stable metadata such as IGDB and SteamGridDB data does
  not expire automatically; dynamic compatibility data can set an expiry.
- Migrate official plugins, theme consumers, SDK examples, and developer docs
  to the shared API. Image values remain URL or path references and are loaded
  separately.
- Remove hardcoded plugin-specific branches from the Core and frontend, unifying
  plugin actions (`RunPluginAction`) and plugin-owned HTML pages (`/plugin-page/`).
- Move store login and session management to plugins (`Login`, `UseCredentials`,
  `ListOwnedGames`, `UpdatedCredentials`, `OAuthRefreshSpec`) with keyring-backed
  AES-GCM session encryption (`go-keyring`) and Ed25519 package signature checks.

### Library, compatibility, and performance

- Use a bounded artwork window in list, grid, and Big Picture. Release image
  references when leaving the visible region or closing a details surface.
- Keep optimized artwork on disk and reload it on demand.
- Add free-form launch commands with a reset to the source default and a separate
  Compatibility plugin for installed Proton/Wine runners.
- Display ProtonDB recommendations by hardware and report age, with compact
  library summaries and expandable rankings in its own properties page.
- Match plugin page typography, controls, and translations to the System UI.
  Load game-specific plugin pages when their tab becomes active.

### Plugin development and distribution

- Read the installed README locally, with catalog documentation available before
  installation. Include package documentation images in release archives.
- Keep the current plugin API at version 3, with HTML pages, shared design tokens,
  namespaced actions, and generic game data and launch APIs.
- Keep each native plugin in its own `plugins/<id>/` directory with its manifest,
  documentation, implementation, pages, and tests. SDK author setup uses the
  same layout.
- Introduce the two-mode SDK workflow, shared contract checks, package release
  tooling, and per-package changelogs generated from Git history.
- Add a prototype JSON-RPC host for future out-of-process plugins; native
  plugins remain the supported execution model.
- Improve developer builds with isolated database profiles, local unsigned
  development catalogs, deduplicated release ZIPs, and fresh package artifacts.

## 0.2.2-alpha — Alpha

- Replace the old P mark in the in-app Playnux header with the current logo.

## 0.2.1-alpha — Alpha

### Stability and installs

- Build the app with normalized Go paths so official native plugins load across
  separate CI checkouts.
- Add an install queue to the plugin catalog so multiple plugins can be queued
  while another package is installing.
- Allow games to be hidden without deleting their data. Hidden games remain
  listed in Library settings and can be restored; store sync preserves the
  hidden state.
- Update the Playnux app icon assets to the current mark.

## 0.2.0-alpha — Alpha

### Plugin platform

- Introduced the external plugin system: integrations can now be built and
  versioned independently against the Playnux Core API.
- Added the Playnux SDK with plugin and theme contracts, runnable examples, and
  packaging tools, plus the signed-by-hash catalog workflow for official
  packages.
- Published the first nine official store, metadata, and compatibility
  plugins. Plugin themes remain experimental and are not part of this release.
- Added per-game plugin properties, including Steam app linking for ProtonDB,
  and disabled/reporting behavior when a plugin fails at runtime.

### Library and Big Picture

- Added controller-first Big Picture navigation, an on-screen keyboard, search,
  library filters, and smoother selection and carousel movement.
- Limited the Big Picture Recent section to the ten most recently played games.
- Improved visible-item artwork loading and caching to keep large libraries
  responsive.
- Added editable play time and last-played values, plus favorites and installed
  filters.

### Game details and integrations

- Added game compatibility details and persistent theme preferences.
- Added process-level debug metrics and startup timing information.

The release workflow publishes this section with the automatically generated
commit notes. The root `VERSION` file is the app version source.
