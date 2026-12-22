import test from "node:test";
import assert from "node:assert/strict";
import { readFileSync } from "node:fs";
import { fileURLToPath } from "node:url";
import { dirname, join } from "node:path";
import { hideBrowserContextMenu } from "../shared/browser-context-menu.ts";

const here = dirname(fileURLToPath(import.meta.url));
const read = (path) => readFileSync(join(here, path), "utf8");

test("browser context menu is prevented for every target, including editable fields", () => {
  class FakeElement {
    closest() { return this; }
  }
  const previousElement = globalThis.Element;
  globalThis.Element = FakeElement;
  try {
    const doc = new EventTarget();
    hideBrowserContextMenu(doc);
    for (const target of [new FakeElement(), new FakeElement()]) {
      const event = new Event("contextmenu", { cancelable: true });
      Object.defineProperty(event, "target", { value: target });
      doc.dispatchEvent(event);
      assert.equal(event.defaultPrevented, true);
    }
  } finally {
    globalThis.Element = previousElement;
  }
});

test("System, themes and plugin pages suppress the WebView browser menu", () => {
  for (const path of ["../main.ts", "../theme/runtime/index.ts", "../plugins/runtime/index.ts"]) {
    const source = read(path);
    assert.match(source, /hideBrowserContextMenu\(\)/, `${path} must install the shared guard`);
  }
});

test("game context menu is System-owned and shared by theme runtime connections", () => {
  const bridge = read("./runtime/bridge.ts");
  assert.match(bridge, /\[data-game-id\]/);
  assert.match(bridge, /connection\.action\("gameMenu", gameId, \{ x: event\.clientX, y: event\.clientY \}\)/);
  assert.match(bridge, /action: "closeGameMenu"/);

  const frontend = read("./frontend.ts");
  assert.match(frontend, /case "gameMenu"/);
  assert.match(frontend, /actions\.gameMenu\(game, x, y\)/);
  assert.match(frontend, /case "closeGameMenu"/);

  const main = read("../main.ts");
  assert.match(main, /function openSystemGameMenu/);
  for (const label of ["Play", "Properties", "Hide from library", "Download metadata…", "Launch options…", "Edit cover…", "Edit icon…"]) {
    assert.ok(main.includes(`add(t("${label}")`), `System menu is missing ${label}`);
  }
  assert.match(main, /projectThemeGameActions\(infos, language\)/);

  const darkEntry = read("./builtin/playnux-dark/library-entry.ts");
  assert.doesNotMatch(darkEntry, /addEventListener\("contextmenu"/, "Dark must not keep a private context-menu implementation");
  assert.doesNotMatch(darkEntry, /openLibraryRowMenu/);
  const darkScreen = read("./builtin/playnux-dark/library-screen.ts");
  assert.doesNotMatch(darkScreen, /openLibraryRowMenu/);
  assert.match(darkScreen, /HostService\.bridge\(\)\.action\("gameMenu"/);
  const darkHtml = read("./builtin/playnux-dark/entry.html");
  assert.doesNotMatch(darkHtml, /library-row-menu/);
  assert.doesNotMatch(darkEntry + darkScreen, /custom-contextmenu/);
  assert.doesNotMatch(read("./builtin/playnux-dark/game-card.ts") + darkScreen, /custom-contextmenu/);
});
