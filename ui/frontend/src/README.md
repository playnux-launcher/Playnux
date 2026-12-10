# Frontend layout

`main.ts` is the composition root: it creates Big Picture, the theme frame, the
dialogs, and the runtime registry, wires the events, and starts the app. The
screens themselves live in one of these folders.

| Folder | Responsibility |
| --- | --- |
| `app/` | Shared application plumbing: `state.ts` (the mutable library snapshot, selection, view mode, and operation flags), `runtime.ts` (Big Picture, the theme frame, Settings, Properties, and error reporting, registered by `main.ts`), and `elements.ts` (the element registry every screen reads). |
| `components/` | Reusable DOM builders (`ui.ts`) and library widgets (`game-card`, `store-chip`). No screen-specific logic, no backend calls. |
| `i18n/` | Language switch, `t()`, static translation, and one dictionary per screen in `locales/pt-BR/`. |
| `library/` | **Normal UI (free for themes):** `screen.ts` (sidebar list, details panel, poster grid, drawer, loading), `lifecycle.ts` (launch, install, uninstall), Big Picture (`big-picture.ts` plus `gamepad.ts`), media, compatibility, game information, and the Add game dialog (`manual-add.ts`). Screens read `app/state.ts` and call `app/runtime.ts`. |
| `plugins/` | UI contributed by plugins: settings forms built from manifests, per-store HTML views, and store login helpers. |
| `shared/` | Pure helpers shared by screens: `format`, `artwork-images`, and `feedback` (the error text plus the single toast). |
| `styles/` | **The CSS**, split by the two screen contexts: `theme/` (free for a theme) and `system/` (fixed layout; a theme changes color and text font only). `tokens/` is the only place with a color value inside the bundle; an installed theme supplies its own values. |
| `system/` | **System UI (fixed):** the Settings dialog in `system/settings/`, the Game Properties dialog, notifications, updates, Deep Sleep, background downloads, and the first-run tour. |
| `system/settings/` | Settings dialog only: `index.ts` owns data and commands, `nav.ts` renders the horizontal tabs and the dropdown rail, `plugins.ts` renders the Store and Installed lists. |
| `theme/` | Appearance settings (`appearance.ts`), which loads the stylesheet of an installed theme package after the bundle, and the token contract described in `theme/README.md`. |

## Who may talk to the backend

- `system/` may import the Wails bindings and call `Host.*` directly. These are
  the screens that need live data and commands, and they are the only ones with
  a direct connection to the Core.
- `library/` and `components/` receive data and callbacks from `main.ts`. A view
  that still imports `Host.*` (for example `library/media.ts`) is a pending
  migration, not the pattern to copy.
- Type-only imports of binding models are always fine; they disappear at build
  time.

## Where to change what

- A new settings screen: add a panel section to `index.html`, a case in
  `system/settings/index.ts`, and an entry in `system/settings/nav.ts`.
- A new plugin-provided field: extend `plugins/plugin-settings.ts`; every plugin
  screen picks it up automatically.
- New wording: add the English key to `i18n/locales/pt-BR/<screen>.json`, using
  `common.json` only when several screens share the same sentence.
- A style for a normal screen (details, grid, Big Picture): `styles/theme/`.
- A style for a system screen (Settings, Properties, notifications, the tour):
  `styles/system/`, using the `--system-*` tokens.
- A new color: a token in `styles/tokens/colors.css`; nowhere else.
- Plugin UI: `styles/system/plugins.css`. A plugin never ships its own CSS.

`styles/README.md` lists the folders and the two contexts in full.
