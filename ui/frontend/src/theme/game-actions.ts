import type { PluginInfo } from "../../bindings/github.com/playnux/core/api/system/models.js";

export interface ThemeGameActionProjection {
  id: string;
  label: string;
  pluginId: string;
  actionId?: string;
  screenId?: string;
  location: "game";
}

const MAX_GAME_ACTIONS = 64;

/** Fail closed unless the requested library record is visible and matches. */
export function isVisibleThemeGameData(data: { game?: Record<string, unknown> | null } | null | undefined, gameId: string): boolean {
  const game = data?.game;
  return Boolean(game && gameId && String(game.id ?? "") === gameId && game.hidden !== true && game.hidden !== "true");
}

/** Project only installed, active game-menu entries; never return manifests. */
export function projectThemeGameActions(infos: PluginInfo[], language: string): ThemeGameActionProjection[] {
  const result: ThemeGameActionProjection[] = [];
  for (const info of infos) {
    if (!activeNonThemePlugin(info)) continue;
    const declaredActions = new Set((info.actions ?? []).map((action) => action.id));
    const gameScopedScreens = new Set((info.screens ?? []).filter((screen) => screen.gameScoped).map((screen) => screen.id));
    for (const item of info.menuActions ?? []) {
      if (item.location !== "game") continue;
      const hasAction = Boolean(item.actionId);
      const hasScreen = Boolean(item.screenId);
      // Manifest validation also enforces XOR; repeat it at this boundary.
      if (hasAction === hasScreen) continue;
      const executable = hasAction && declaredActions.has(item.actionId!);
      const systemPage = hasScreen && gameScopedScreens.has(item.screenId!);
      if (!executable && !systemPage) continue;
      const label = resolveLabel(info, language, item.label);
      result.push({
        id: `${info.id}:${item.id}`,
        label,
        pluginId: info.id,
        ...(executable ? { actionId: item.actionId! } : { screenId: item.screenId! }),
        location: "game",
      });
      if (result.length === MAX_GAME_ACTIONS) return result;
    }
  }
  return result;
}

/** Resolve a System page only when the plugin declared it as a game menu entry. */
export function authorizeThemeGamePage(infos: PluginInfo[], pluginId: string, screenId: string): PluginInfo | null {
  const info = infos.find((item) => item.id === pluginId && activeNonThemePlugin(item));
  if (!info) return null;
  const screen = info.screens?.find((item) => item.id === screenId && item.gameScoped && item.page);
  const menuEntry = info.menuActions?.some((item) => item.location === "game" && item.screenId === screenId && !item.actionId);
  return screen && menuEntry ? info : null;
}

function activeNonThemePlugin(info: PluginInfo): boolean {
  return info.installed && info.enabled && info.loaded && info.kind !== "theme";
}

function resolveLabel(info: PluginInfo, language: string, source: string): string {
  const translated = info.translations?.[language]?.[source]
    || info.translations?.[language.split("-")[0]]?.[source]
    || info.translations?.en?.[source];
  return translated?.trim() || source;
}
