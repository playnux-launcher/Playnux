# Theme contract

## Where a theme comes from

Only Playnite Dark ships inside the app. Every other theme is an installed
package: a folder under `~/.local/share/playnux/themes/<id>/` with `plugin.json`
(`"kind": "theme"`, `"style": "theme.css"`) and the stylesheet. The Core serves
it at `/plugin-theme/<id>.css`, and `src/theme/appearance.ts` loads it into scoped styles
when the saved value is `theme-<id>`. Removing the package falls
back to the builtin theme on the next launch.

Declare palette variables on `:root`. View rules can select elements inside
the Playnux shell, game drawer, and notifications. Big Picture has a separate
scope and can also use Playnite Dark independently. The frontend copies only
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
save a theme that does not match the slot.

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
