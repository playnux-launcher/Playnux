/** Versioned messages exchanged between the System UI and an isolated theme. */
export const CHANNEL = "playnux:theme";
export const VERSION = 3;
export const THEME_FRAME_PREFIX = "/theme-view/";
export const THEME_RUNTIME_PREFIX = "/theme-runtime/v3/";

export type ThemeMessageType =
  | "ready"
  | "runtimeError"
  | "state"
  | "gamesUpdated"
  | "libraryChanged"
  | "action"
  | "actionResult"
  | "preferences"
  | "request"
  | "gameDataResult"
  | "gameLaunchResult"
  | "trailerSources"
  | "gamesResult"
  | "gameActionsResult"
  | "appMenuActionsResult"
  | "openPluginPageResult"
  | "pluginsResult"
  | "run"
  | "runResult"
  | "optimizedArtworkResult";

export type ThemeRequest =
  | "gameData"
  | "addGameData"
  | "gameLaunch"
  | "addGameLaunch"
  | "trailerSources"
  | "games"
  | "optimizedArtwork"
  | "gameActions"
  | "appMenuActions"
  | "openPluginPage"
  | "plugins";

export interface ThemeEnvelope {
  channel: typeof CHANNEL;
  version: typeof VERSION;
  type: ThemeMessageType;
  [key: string]: unknown;
}
