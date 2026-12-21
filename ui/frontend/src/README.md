# Frontend layout

`main.ts` is the composition root: it creates the theme frame, the dialogs, and
the runtime registry, wires the events, and starts the app. The screens
themselves live in one of these folders.

| Folder | Responsibility |
| --- | --- |
| `app/` | Shared application plumbing: `state.ts` (selection, view mode, and operation flags) and `runtime.ts` (Big Picture, the theme frame, Settings, Properties, and error reporting, registered by `main.ts`). |
| `components/` | Reusable DOM builders (`ui.ts`, `pick-one.ts`) and the library `store-chip`. No screen-specific logic, no backend calls. |
| `i18n/` | Language switch, `t()`, static translation, and one dictionary per screen in `locales/pt-BR/`. |
| `library/` | Library helpers shared with System actions: `lifecycle.ts` (launch, install, uninstall), `manual-add.ts` (the Add game dialog), `game-information.ts`, `library-layout.ts`, and `quasar-transition.ts`. The visible library and Big Picture renderer lives in the built-in Playnux Dark theme package. |
| `plugins/` | Plugin integration: `actions.ts` (declared action dispatch), `plugin-frame.ts`, `plugin-page.ts`, `page-contract.ts` and `runtime/` (sandboxed plugin pages), `settings.ts` (plugin settings/list), and the built-in Linux, Emulation, Steam, Epic, GOG, and Xbox page helpers. |
| `shared/` | Pure helpers shared by screens and bridges: `format`, `artwork-images`, `game-data`, `preferences`, `theme-tokens`, `file-size`, and `feedback` (the error text plus the single toast). |
| `styles/` | **The CSS of the fixed app:** `tokens/`, `elements/`, `system/` (fixed layout; a theme changes color and text font only), `base.css`, `motion.css`, and `index.css`. Playnux Dark keeps its own library styles in `theme/builtin/playnux-dark/styles/`. |
| `system/` | **System UI (fixed):** the Settings dialog in `system/settings/`, the Game Properties dialog, notifications, updates, Deep Sleep, background downloads, the debug HUD, and the first-run tour. |
| `system/settings/` | Settings dialog only: `index.ts` owns data and commands, `nav.ts` renders the horizontal tabs and the dropdown rail, `plugins.ts` renders the Store and Installed lists. |
| `theme/` | Appearance settings (`appearance.ts`), the host side of the HTML theme bridge (`frontend.ts`), theme game data/actions/launch helpers, the theme package selection (`theme-selection.js`), the shared runtime in `runtime/`, and the built-in Playnux Dark theme package in `builtin/playnux-dark/`. |

## Who may talk to the backend

- `system/` may import the Wails bindings and call `Host.*` directly. These are
  the screens that need live data and commands, and they are the only ones with
  a direct connection to the Core.
- `theme/frontend.ts` and `plugins/plugin-frame.ts` are the host-side bridges for
  sandboxed frames. Frames use the public message contracts (`playnux:theme` v3
  for themes, the plugin page runtime for plugin pages), not the Wails bindings.
- `theme/builtin/playnux-dark/` is an HTML theme package like any installed
  theme. It uses the public Theme API through the shared runtime and `host.ts`.
- `library/`, `components/`, and `shared/` receive data and callbacks from the
  System or the theme frame.
- Type-only imports of binding models are always fine; they disappear at build
  time.

## Where to change what

- A new settings screen: add a panel section to `index.html`, a case in
  `system/settings/index.ts`, and an entry in `system/settings/nav.ts`.
- A plugin screen or tab: use a plugin `pages/*.html` asset declared in `plugin.json` (`screens[].page` or `propertyTabs[].page`); the System opens it in the shared sandboxed iframe.
- New wording: add the English key to `i18n/locales/pt-BR/<screen>.json`, using
  `common.json` only when several screens share the same sentence.
- A Playnux Dark library or Big Picture change: `theme/builtin/playnux-dark/`.
- A style for a fixed system screen (Settings, Properties, notifications, the
  tour): `styles/system/`, using the `--system-*` tokens.
- A new color: a token in `styles/tokens/colors.css` or in the theme package's
  token file; nowhere else.
- Plugin UI: `styles/system/plugins.css` styles the iframe host. Plugins may ship their own CSS beside their HTML page; System tokens `--pnx-*` are injected by the page runtime.

The Appearance setting **Reduce visual effects** and the operating system's
`prefers-reduced-motion` preference feed one effective policy. The native UI
sets `html[data-reduced-effects]`; theme frames receive `reducedEffects` in the
version 3 theme contract, and the shared runtime mirrors it as
`data-reduced-effects` and `--pn-effects-enabled: 0`. The app preference remains
stored separately from the OS setting. This policy stops animations and
transitions and removes decorative blur, filters, and shadows; known blurred
surfaces switch to opaque panel colors. Focus outlines remain visible. It does
not disable WebView GPU acceleration.

`styles/README.md` lists the folders and the two contexts in full.
