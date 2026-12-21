import test from "node:test";
import assert from "node:assert/strict";
import { readFile } from "node:fs/promises";
const index = await readFile(new URL("../../../../index.html", import.meta.url), "utf8");
const globalStyles = await readFile(new URL("../../../styles/index.css", import.meta.url), "utf8");
const entry = await readFile(new URL("./entry.html", import.meta.url), "utf8");
const main = await readFile(new URL("../../../main.ts", import.meta.url), "utf8");

test("the host keeps System dialogs and the theme frame without a duplicate library or Big Picture UI", () => {
  assert.match(index, /id="theme-frontend"/);
  assert.match(index, /id="notifications-dialog"/);
  assert.match(index, /id="theme-recovery"/);
  for (const id of ["game-grid", "details-view", "drawer", "big-picture"]) assert.doesNotMatch(index, new RegExp(`id="${id}"`));
});

test("global styles own System and shared primitives while Dark owns both visual surfaces", () => {
  assert.doesNotMatch(globalStyles, /@import "\.\/theme\//);
  assert.match(globalStyles, /system\/notifications\.css/);
  assert.match(entry, /big-picture\/big-picture\.css/);
  assert.match(entry, /theme\.js/);
});


test("the System host has no native visual renderer and exposes theme recovery", () => {
  for (const modulePath of ["./library/screen", "./library/library-events", "./library/system-menu", "./app/elements"]) {
    assert.doesNotMatch(main, new RegExp(modulePath.replaceAll("/", "\\/")));
  }
  assert.match(main, /theme-recovery/);
  assert.match(main, /theme-recovery-retry/);
  assert.match(main, /theme-recovery-settings/);
  assert.match(main, /selection.status !== "entry"/);
  assert.match(main, /const recovering = active === "theme-playnite-dark"/);
  assert.match(main, /bigPictureTheme === "theme-playnite-dark"/);
});
