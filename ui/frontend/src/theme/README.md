# Theme contract

## Where a theme comes from

Playnux Dark is the built-in theme package at `builtin/playnux-dark/`. It ships
with the app and runs in the same sandboxed iframe and uses the same Theme API
as an installed theme. Its package manifest id is `theme-playnite-dark` with
`entry: "entry.html"` and `style: "theme.css"`. The library renderer is built
from `library-entry.ts` and `big-picture/bp-entry.ts`; the generated `theme.js`
is copied to `dist/theme-view/theme-playnite-dark/` together with the package
assets. The host side of the frame, validation, actions, and recovery live in
`frontend.ts`.

An installed theme has a `plugin.json` manifest and can provide an HTML `entry`,
a CSS `style`, or both. HTML themes own their content and navigation inside the
library and Big Picture. Playnux hosts them in an isolated frame and sends
public game state and UI preferences through the version 3 theme bridge in
`frontend.ts`. Themes query the library through the Core (`getGames`) and
request aggregated game data for the selected game explicitly; the host
validates every action and keeps uninstall confirmation, operation locking, and
error notifications. See the SDK's `docs/THEMES.md` for the message contract,
public fields, actions, and remaining limitations. The SDK ships three
templates, none of which is a default app theme: `templates/themes/minimal`
(one file, raw bridge), `templates/themes/big-picture` (the minimum controller
navigation and search), and `templates/themes/complete` (the complete
reference).

A CSS-only theme stylesheet continues to supply the allowed appearance tokens
for the fixed System screens. An HTML theme can also declare a stylesheet for
the same purpose. Removing a theme falls back to Playnux Dark. If the selected
theme has no valid entry or does not complete the v3 `ready` handshake, the
host shows the System recovery panel instead of an empty surface.

## Shared runtime

`runtime/` holds the host-owned (optional) theme runtime that ships inside the
app at `/theme-runtime/v3/`: a classic IIFE assigned to `window.PlaynuxTheme`
plus its stylesheet. It is built by `dev/build-runtime.mjs` into
`public/theme-runtime/v3/`, which Vite copies into `dist/`.

| Module | Owner of |
| --- | --- |
| `bridge.ts` | Inbound validation, the published state, `ready`/`action`/`request`, and preference messages. |
| `preferences.ts` | One small JSON object per theme, mirrored to the host. |
| `i18n.ts` | The host language and the runtime's own vocabulary. |
| `input.ts` | Pad reading and the keyboard→action mapping, with edge detection and repeat. |
| `nav.ts` | Pure grid walkers and focus helpers. |
| `search.ts` | The Big Picture search overlay: open, filter, submit, close, and the query cleared on close. |
| `glyphs.ts` | Controller glyphs, the shoulder symbols, and the keyboard icon. |
| `settings.ts` | The settings drawer built from a row schema. |
| `keyboard.ts` | The on-screen keyboard. |
| `data.ts` | Filtering, sorting, the primary action, formatting, and artwork guards. |
| `ui.ts` | Toast and clock. |
| `base.css` | Default skin in the `playnux-runtime` layer; a theme's stylesheet always wins. |

`connection.getGames(options)` asks the Core for a library page (`search`,
`fields`, `filters`, `sort`, `limit`, `offset`) and receives `items`, `total`,
`counts` and `sources`. Filters accept `installed`, `favorite`, `recent`,
`source`, and nested `all`/`any`/`not`. The host drops the `hidden` filter from
theme requests, so themes never see hidden games. `state` does not carry a
library snapshot; use `onGamesUpdated`/`onLibraryChanged` and query again.
The runtime also provides `getGameData`/`addGameData`, `getGameLaunch`/
`addGameLaunch`, `getTrailerSources`, `optimizedArtwork`, `run`, and
`getGameActions` according to the theme scope. Right-clicking any element with
`data-game-id` opens the System-owned game menu through the shared runtime; use
`action("gameMenu", gameId, { x, y })` for an explicit button. Do not implement a
private game context menu or rely on WebView browser entries (Reload, frame,
Inspect): the shared runtime hides the browser context menu in all surfaces.

The current bridge and runtime are version 3 (`/theme-runtime/v3/`); the old v1
and v2 theme runtime outputs are gone. The shared runtime publishes
`reducedEffects` and sets `data-reduced-effects` on the document root when the
user disables visual effects or the OS requests reduced motion. `plugin.json`
`apiVersion` is the separate plugin contract (3) and does not version the theme
bridge.

Declare palette variables on `:root`. View rules can select elements inside the
Playnux shell, game drawer, and notifications. Big Picture has a separate
scope and can also use Playnux Dark independently. The frontend copies only
allowed color and typography values to the fixed dialogs.

## Two slots

Appearance has two independent choices:

- **Theme** — the library and the normal screens. It lists `surface: "app"` and
  `surface: "both"` packages.
- **Big Picture theme** — only the Big Picture screen. It lists
  `surface: "big-picture"` and `surface: "both"` packages, and defaults to
  “Use the library theme”.

A Big Picture theme keeps every selector under `.big-picture`, so the library
never changes with it. The picker filters by surface, and the Core refuses to
save a theme that does not match the slot. The host covers the window, enters
full screen, waits for the theme's `ready` message, and only then reveals the
screen; the reverse happens on exit. Big Picture Cinema is retired as a package,
and its larger-cover tuning is part of the built-in theme.

## The two CSS contexts

| Context | Where it lives | What a theme may change |
| --- | --- | --- |
| Playnux Dark library/Big Picture | `theme/builtin/playnux-dark/styles/` and `big-picture/big-picture.css` | The theme package owns it; installed themes ship their own stylesheet in their frame. |
| System (ours) | `src/styles/system/` | Color and typography through the allowed palette tokens. |

## What a theme may change on a system screen

The frontend accepts these values from the theme palette:

1. **Colors**
   - `--system-surface`, `--system-surface-raised`, `--system-surface-soft`
   - `--system-text`, `--system-text-strong`, `--system-muted`
   - `--system-border`, `--system-accent`
   - Shared palette colors for buttons, fields, and status indicators
2. **Text font**
   - `--system-font`
   - `--system-font-size`
   - `--system-label-weight`

A theme sets them on `:root` in its `theme.css`. It never changes a height, a
padding, a radius, or the order of a screen: the system layout stays the same in
every theme. Field and button shapes are tokens in
`src/styles/tokens/shape.css` and are not part of the theme.

## What a theme must not change on a system screen

- Screen structure, section order, or tab names.
- The list of settings: those come from the Core and from each plugin manifest.
- Field behavior (validation, save, required); the theme only changes appearance.

## Rules for new screens

- Use `src/components/ui.ts` (`el`, `button`, `group`, `field`, `toggleRow`, …)
  instead of writing markup by hand.
- Use `field`, `primary-button`, `ghost-button`, and the `system-*` classes. Do not
  add inline colors or a new font.
- A new shape is a token in `src/styles/tokens/shape.css`, documented there.
- A new color is a token in `src/styles/tokens/colors.css`, nowhere else.
