import test from "node:test";
import assert from "node:assert/strict";
import { authorizeThemeGamePage, isVisibleThemeGameData, projectThemeGameActions } from "./game-actions.ts";

const activePlugin = {
  id: "achievements",
  kind: "utility",
  installed: true,
  loaded: true,
  enabled: true,
  actions: [{ id: "achievements.refresh", type: "plugin" }],
  screens: [
    { id: "status", page: "status.html", gameScoped: true },
    { id: "global", page: "global.html", gameScoped: false },
  ],
  menuActions: [
    { id: "refresh", label: "Refresh", location: "game", actionId: "achievements.refresh" },
    { id: "view", label: "View achievements", location: "game", screenId: "status" },
    { id: "settings", label: "Settings", location: "app", screenId: "global" },
  ],
  translations: { "pt-BR": { Refresh: "Atualizar" } },
};

test("projects only active game entries and resolves manifest labels", () => {
  const disabled = { ...activePlugin, id: "disabled", enabled: false };
  const theme = { ...activePlugin, id: "theme-example", kind: "theme" };
  const entries = projectThemeGameActions([activePlugin, disabled, theme], "pt-BR");
  assert.deepEqual(entries, [
    { id: "achievements:refresh", label: "Atualizar", pluginId: "achievements", actionId: "achievements.refresh", location: "game" },
    { id: "achievements:view", label: "View achievements", pluginId: "achievements", screenId: "status", location: "game" },
  ]);
});

test("caps the projection and authorizes only declared game-scoped pages", () => {
  const many = {
    ...activePlugin,
    menuActions: Array.from({ length: 80 }, (_, i) => ({
      id: `action-${i}`, label: `Action ${i}`, location: "game", actionId: "achievements.refresh",
    })),
  };
  assert.equal(projectThemeGameActions([many], "en").length, 64);
  assert.equal(authorizeThemeGamePage([activePlugin], "achievements", "status"), activePlugin);
  assert.equal(authorizeThemeGamePage([activePlugin], "achievements", "global"), null);
  assert.equal(authorizeThemeGamePage([activePlugin], "missing", "status"), null);
  assert.equal(authorizeThemeGamePage([{ ...activePlugin, enabled: false }], "achievements", "status"), null);
});

test("game actions require the exact visible library record", () => {
  assert.equal(isVisibleThemeGameData({ game: { id: "game-1", hidden: false } }, "game-1"), true);
  assert.equal(isVisibleThemeGameData({ game: { id: "game-1", hidden: true } }, "game-1"), false);
  assert.equal(isVisibleThemeGameData({ game: { id: "other", hidden: false } }, "game-1"), false);
  assert.equal(isVisibleThemeGameData(null, "game-1"), false);
});
