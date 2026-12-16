/** Converts the host launch contract into the theme bridge shape. */
import type { GameLaunch, GameLaunchUpdate } from "../../bindings/github.com/playnux/core/plugins/api/models";
import type { ThemeGameLaunch, ThemeGameLaunchUpdate } from "./runtime/bridge";

export function toThemeGameLaunch(data: GameLaunch | null | undefined): ThemeGameLaunch {
  return {
    command: data?.command ?? "",
    game: data?.game ?? {},
  };
}

export function toGameLaunchUpdate(update: ThemeGameLaunchUpdate): GameLaunchUpdate {
  const payload: GameLaunchUpdate = {};
  if (update.command !== undefined) payload.command = update.command;
  if (update.game && typeof update.game === "object") payload.game = update.game;
  return payload;
}
