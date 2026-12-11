/**
 * Builds the shared theme runtime into `public/theme-runtime/v1/`.
 *
 * The output is a classic IIFE that assigns `window.PlaynuxTheme`: a sandboxed
 * theme frame has an opaque origin, so a module script would be a cross-origin
 * request. Vite copies `public/` into `dist/`, where the Core's asset handler
 * serves it next to the app.
 *
 * Runs automatically from `npm run dev` and `npm run build`.
 */
import { copyFile, mkdir } from "node:fs/promises";
import { dirname, join } from "node:path";
import { fileURLToPath } from "node:url";
import { rolldown } from "rolldown";

const root = dirname(dirname(fileURLToPath(import.meta.url)));
const source = join(root, "src/theme/runtime");
const output = join(root, "public/theme-runtime/v1");
const production = process.argv.includes("--production");

await mkdir(output, { recursive: true });

const bundle = await rolldown({
  input: join(source, "index.ts"),
  platform: "browser",
  logLevel: "warn",
});
await bundle.write({
  file: join(output, "playnux-theme.js"),
  format: "iife",
  // The entry assigns `window.PlaynuxTheme` itself. A different bundle name
  // keeps the IIFE wrapper from overwriting it with its (small) export set.
  name: "PlaynuxThemeBundle",
  minify: production,
  sourcemap: false,
});
await bundle.close();

// The stylesheet is a single file, so it is copied instead of bundled.
await copyFile(join(source, "base.css"), join(output, "playnux-theme.css"));

console.log(`theme runtime → public/theme-runtime/v1 (${production ? "production" : "development"})`);
