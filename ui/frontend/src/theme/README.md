# Theme contract

## Where a theme comes from

Playnux Dark is the built-in frontend and the complete reference theme. Its
real List, Grid, and Big Picture code lives in `library/` and `styles/theme/`.
Big Picture has two local views — the recent shelf and the Library poster grid —
while the rest of the screen keeps the selected game. An installed theme has a
`plugin.json` manifest and can provide an HTML `entry`, a CSS `style`, or both. HTML themes own their content and
navigation inside the library and Big Picture. Playnux hosts them in an isolated
frame and sends public game data, capabilities, and UI preferences through the
versioned theme bridge in `frontend.ts`. Themes request plugin compatibility
data for the selected game explicitly; the host validates every action and keeps
uninstall confirmation, operation locking, and error notifications. See the
SDK's `docs/THEMES.md` for the message contract, public fields, actions, and
remaining limitations. The SDK's `templates/example-theme` package is the
minimal development fixture, not a default app theme.

CSS themes continue to style the built-in frontend. An HTML theme can also
declare a stylesheet to give the fixed Playnux dialogs a matching palette.
Removing a theme falls back to Playnux Dark.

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
