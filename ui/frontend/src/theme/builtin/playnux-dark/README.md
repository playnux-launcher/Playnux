# Playnux Dark

Built-in theme package for Playnux (`theme-playnite-dark`, API 3). It runs in the
same sandboxed iframe and uses the same Theme API v3 runtime
(`/theme-runtime/v3/`) as an installed theme.

The package contains `plugin.json`, `entry.html`, `theme.css`, the styles in
`styles/` and `big-picture/big-picture.css`, and the TypeScript sources
(`library-entry.ts`, which imports `big-picture/bp-entry.ts`, plus `host.ts` and
the library/Big Picture modules). `npm run build` bundles `library-entry.ts` into
the package's classic `theme.js` and copies the declared assets to
`dist/theme-view/theme-playnite-dark`. The preview serves the source tree in
`dev-view` and the generated `theme.js` from `dist/`.
