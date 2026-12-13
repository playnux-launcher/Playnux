# Theme contract

## Where a theme comes from

Playnux Dark is the built-in frontend and the complete reference theme. Its
real List, Grid, and Big Picture code lives in `library/` and `styles/theme/`.
Big Picture has two local views — the recent shelf and the Library poster grid —
while the rest of the screen keeps the selected game. An installed theme has a
`plugin.json` manifest and can provide an HTML `entry`, a CSS `style`, or both. HTML themes own their content and
navigation inside the library and Big Picture. Playnux hosts them in an isolated
frame and sends public game data, capabilities, and UI preferences through the
versioned theme bridge in `frontend.ts`. Themes request aggregated game data
for the selected game explicitly; the host validates every action and keeps
uninstall confirmation, operation locking, and error notifications. See the
SDK's `docs/THEMES.md` for the message contract, public fields, actions, and
remaining limitations. The SDK ships three fixtures, none of which is a default
app theme: `templates/minimal-theme` (one file, raw bridge),
`templates/minimal-big-picture` (the minimum controller navigation and search),
and `templates/example-theme` (the complete reference).

CSS themes continue to style the built-in frontend. An HTML theme can also
declare a stylesheet to give the fixed Playnux dialogs a matching palette.
Removing a theme falls back to Playnux Dark.

## Shared runtime

`runtime/` holds the host-owned (optional) theme runtime that ships inside the
app at `/theme-runtime/v2/`: a classic IIFE assigned to `window.PlaynuxTheme`
plus its stylesheet. It is built by `dev/build-runtime.mjs` into
`public/theme-runtime/v2/`, which Vite copies into `dist/`.

| Module | Owner of |
| --- | --- |
| `bridge.ts` | Inbound validation, the published state, `ready`/`action`/`request`, and preference messages. |
| `preferences.ts` | One small JSON object per theme, mirrored to the host. |
| `i18n.ts` | The host language and the runtime's own vocabulary. |
| `input.ts` | Pad reading and the keyboard→action mapping, with edge detection and repeat. It is shared with the native Big Picture. |
| `nav.ts` | Pure grid walkers and focus helpers. |
| `search.ts` | The Big Picture search overlay: open, filter, submit, close, and the query cleared on close. |
| `glyphs.ts` | Controller glyphs, the shoulder symbols, and the keyboard icon. |
| `settings.ts` | The settings drawer built from a row schema. |
| `keyboard.ts` | The on-screen keyboard. |
| `data.ts` | Filtering, sorting, the primary action, formatting, and artwork guards. |
| `ui.ts` | Toast and clock. |
| `base.css` | Default skin in the `playnux-runtime` layer; a theme's stylesheet always wins. |

The data-request protocol changed in v2, so the runtime uses `/theme-runtime/v2/`.
Themes that use bridge v1 must update to the v2 runtime or Playnux will fall back
to its built-in interface for that theme. `plugin.json` `apiVersion` is the
separate plugin contract and does not version the theme bridge.

Declare palette variables on `:root`. View rules can select elements inside
the Playnux shell, game drawer, and notifications. Big Picture has a separate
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
full screen, waits for the external theme's `ready` message, and only then
reveals the screen; the reverse happens on exit. Big Picture Cinema is retired
as a package, and its larger-cover tuning is part of the built-in theme.

## The two CSS contexts

The app has two CSS contexts, and they live side by side in `src/styles/`:

| Context | Folder | What a theme may change |
| --- | --- | --- |
| Normal (free for themes) | `src/styles/theme/` | The whole rule. The views belong to the theme. |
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
