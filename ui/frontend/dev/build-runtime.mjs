/**
 * Builds the shared theme runtime into `public/theme-runtime/v3/`.
 *
 * The output is a classic IIFE that assigns `window.PlaynuxTheme`: a sandboxed
 * theme frame has an opaque origin, so a module script would be a cross-origin
 * request. Vite copies `public/` into `dist/`, where the Core's asset handler
 * serves it next to the app.
 *
 * Runs automatically from `npm run dev` and `npm run build`.
 */
import { copyFile, mkdir, readFile } from "node:fs/promises";
import { dirname, join } from "node:path";
import { fileURLToPath } from "node:url";
import { rolldown } from "rolldown";

const root = dirname(dirname(fileURLToPath(import.meta.url)));
const source = join(root, "src/theme/runtime");
const goContract = await readFile(join(root, "../../core/api/theme/contract.go"), "utf8");
const tsContract = await readFile(join(source, "contract.ts"), "utf8");
const goString = (name) => {
  const match = new RegExp(`${name}\\s*=\\s*"([^"]+)"`).exec(goContract);
  if (!match) throw new Error(`Theme contract is missing ${name}`);
  return match[1];
};
const goNumber = (name) => {
  const match = new RegExp(`${name}\\s*=\\s*(\\d+)`).exec(goContract);
  if (!match) throw new Error(`Theme contract is missing ${name}`);
  return Number(match[1]);
};
const tsString = (name) => {
  const match = new RegExp(`${name}\\s*=\\s*"([^"]+)"`).exec(tsContract);
  if (!match) throw new Error(`Theme TypeScript contract is missing ${name}`);
  return match[1];
};
const tsNumber = (name) => {
  const match = new RegExp(`${name}\\s*=\\s*(\\d+)`).exec(tsContract);
  if (!match) throw new Error(`Theme TypeScript contract is missing ${name}`);
  return Number(match[1]);
};
const bridgeChannel = goString("ThemeBridgeChannel");
const bridgeVersion = goNumber("ThemeBridgeVersion");
const framePrefix = goString("ThemeFramePrefix");
const runtimePrefix = goString("ThemeRuntimePrefix");
if (tsString("CHANNEL") !== bridgeChannel || tsNumber("VERSION") !== bridgeVersion ||
    tsString("THEME_FRAME_PREFIX") !== framePrefix ||
    tsString("THEME_RUNTIME_PREFIX") !== runtimePrefix ||
    runtimePrefix !== `/theme-runtime/v${bridgeVersion}/`) {
  throw new Error("Go and TypeScript theme bridge contracts differ");
}
const output = join(root, `public/theme-runtime/v${bridgeVersion}`);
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

console.log(`theme runtime → public/theme-runtime/v${bridgeVersion} (${production ? "production" : "development"})`);

// Plugin page runtime: injected into every served plugin HTML page. It exposes
// window.Playnux (context, tokens, translations, plugin actions, game data and
// launch bridge) inside the sandboxed page iframe.
const pluginSource = join(root, "src/plugins/runtime");
const pluginOutput = join(root, "public/plugin-runtime/v1");
await mkdir(pluginOutput, { recursive: true });
const pluginBundle = await rolldown({
  input: join(pluginSource, "index.ts"),
  platform: "browser",
  logLevel: "warn",
});
await pluginBundle.write({
  file: join(pluginOutput, "playnux-plugin.js"),
  format: "iife",
  name: "PlaynuxPluginBundle",
  minify: production,
  sourcemap: false,
});
await pluginBundle.close();
await copyFile(join(pluginSource, "base.css"), join(pluginOutput, "playnux-plugin.css"));
console.log(`plugin runtime → public/plugin-runtime/v1 (${production ? "production" : "development"})`);
