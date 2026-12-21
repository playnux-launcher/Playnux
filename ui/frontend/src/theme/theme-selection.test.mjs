import assert from "node:assert/strict";
import test from "node:test";
import { resolveSelectedTheme, selectedThemeEntry } from "./theme-selection.js";

const darkEntry = "/theme-view/theme-playnite-dark/entry.html";

test("resolves a valid builtin iframe entry", () => {
  const themes = [{ id: "theme-playnite-dark", builtin: true, entry: darkEntry }];
  assert.equal(selectedThemeEntry(themes, "theme-playnite-dark", "", false), darkEntry);
  assert.deepEqual(resolveSelectedTheme(themes, "theme-playnite-dark", "", false), {
    id: "theme-playnite-dark", status: "entry", entry: darkEntry,
  });
});

test("marks a selected builtin with a missing entry as unavailable", () => {
  const themes = [{ id: "theme-playnite-dark", builtin: true }];
  assert.deepEqual(resolveSelectedTheme(themes, "theme-playnite-dark", "", false), {
    id: "theme-playnite-dark", status: "invalid-entry", entry: undefined,
  });
  assert.equal(selectedThemeEntry(themes, "theme-playnite-dark", "", false), undefined);
});

test("rejects a builtin entry that points outside its package route", () => {
  const themes = [{ id: "theme-playnite-dark", builtin: true, entry: "/library.html" }];
  assert.equal(resolveSelectedTheme(themes, "theme-playnite-dark", "", false).status, "invalid-entry");
});

test("keeps stylesheet-only external themes and resolves Big Picture fallback independently", () => {
  const themes = [
    { id: "theme-playnite-dark", builtin: true, entry: darkEntry },
    { id: "theme-steam-theme", builtin: false, stylesheet: "/theme-view/steam-theme/theme.css" },
  ];
  assert.equal(resolveSelectedTheme(themes, "theme-steam-theme", "", true).status, "stylesheet-only");
  assert.equal(selectedThemeEntry(themes, "theme-steam-theme", "theme-playnite-dark", true), darkEntry);
});
