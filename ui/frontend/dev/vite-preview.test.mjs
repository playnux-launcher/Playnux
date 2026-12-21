import assert from "node:assert/strict";
import { readFile } from "node:fs/promises";
import test from "node:test";
import { themeAssetSource } from "./vite-preview.ts";

test("dev-view serves Playnux Dark assets from the builtin source tree", () => {
  assert.match(themeAssetSource("theme-playnite-dark", "entry.html").pathname,
    /\/ui\/frontend\/src\/theme\/builtin\/playnux-dark\/entry\.html$/);
});

test("dev-view keeps external theme assets on their existing source path", () => {
  assert.match(themeAssetSource("steam-theme", "index.html").pathname,
    /\/Playnux-Plugins\/themes\/steam-theme\/index\.html$/);
  assert.throws(() => themeAssetSource("unknown-theme", "entry.html"), /unknown preview theme/);
});

test("built-in Dark package manifest matches the served asset identity", async () => {
  const manifest = JSON.parse(await readFile(themeAssetSource("theme-playnite-dark", "plugin.json"), "utf8"));
  assert.equal(manifest.id, "theme-playnite-dark");
  assert.equal(manifest.apiVersion, 3);
  assert.equal(manifest.kind, "theme");
  assert.equal(manifest.entry, "entry.html");
  assert.equal(manifest.style, "theme.css");
  assert.equal(manifest.surface, "both");
  assert.match(themeAssetSource(manifest.id, manifest.entry).pathname, /playnux-dark\/entry\.html$/);
});
