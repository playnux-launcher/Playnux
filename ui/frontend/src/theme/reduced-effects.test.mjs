import test from "node:test";
import assert from "node:assert/strict";
import { readFile } from "node:fs/promises";

const sourceRoot = new URL("../", import.meta.url);
const [appearance, motion, main, pluginFrame, bridge, frontend] = await Promise.all([
  readFile(new URL("theme/appearance.ts", sourceRoot), "utf8"),
  readFile(new URL("styles/motion.css", sourceRoot), "utf8"),
  readFile(new URL("main.ts", sourceRoot), "utf8"),
  readFile(new URL("plugins/plugin-frame.ts", sourceRoot), "utf8"),
  readFile(new URL("theme/runtime/bridge.ts", sourceRoot), "utf8"),
  readFile(new URL("theme/frontend.ts", sourceRoot), "utf8"),
]);

test("app and operating-system accessibility preferences share the native effects policy", () => {
  assert.match(appearance, /!transitionsEnabled\s*\|\|\s*osRequestsReduction/);
  assert.match(appearance, /reducedMotion\.addEventListener\("change"/);
  assert.match(main, /prefers-reduced-motion: reduce/);
  assert.match(main, /themeFrontend\.publish\(\)/);
});

test("reduced effects removes blur and makes large native surfaces opaque", () => {
  assert.match(motion, /html\[data-reduced-effects\] \*::before/);
  assert.match(motion, /backdrop-filter:\s*none\s*!important/);
  for (const selector of [".hero-playbar", ".drawer-backdrop", ".big-picture .big-menu", "dialog::backdrop"]) {
    assert.ok(motion.includes(`html[data-reduced-effects] ${selector}`), `missing reduced-effect rule for ${selector}`);
  }
  assert.match(motion, /html\[data-reduced-effects\] :focus-visible/);
});

test("plugin frames refresh the reduced-effects signal while open", () => {
  assert.match(pluginFrame, /reducedMotionQuery\?\.addEventListener\("change", refreshAccessibilityState\)/);
  assert.match(pluginFrame, /reducedMotionQuery\?\.removeEventListener\("change", refreshAccessibilityState\)/);
});

test("theme API exposes only reducedEffects on Runtime v3", () => {
  assert.match(bridge, /reducedEffects:\s*boolean/);
  assert.match(bridge, /reducedEffects: boolean/);
  assert.match(bridge, /next\.reducedEffects === true/);
  assert.match(bridge, /toggleAttribute\("data-reduced-effects", state\.reducedEffects\)/);
  assert.doesNotMatch(bridge, /reducedMotion/);
  assert.match(frontend, /reducedEffects: actions\.reducedEffects\(\)/);
});

test("theme API publishes normalized, System-owned download progress", () => {
  assert.match(bridge, /export interface ThemeDownloadProgress/);
  assert.match(bridge, /downloadProgress\?: ThemeDownloadProgress/);
  assert.match(bridge, /normalizedDownloadProgress\(next\.downloadProgress\)/);
  assert.match(bridge, /error\.slice\(0, 400\)/);
});
