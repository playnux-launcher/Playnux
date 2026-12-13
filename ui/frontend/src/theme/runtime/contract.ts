/** Versioned messages exchanged between the System UI and an isolated theme. */
export const CHANNEL = "playnux:theme";
export const VERSION = 2;
export const THEME_FRAME_PREFIX = "/theme-view/";
export const THEME_RUNTIME_PREFIX = "/theme-runtime/v2/";

export type ThemeMessageType =
  | "ready"
  | "state"
  | "action"
  | "actionResult"
  | "preferences"
  | "request"
  | "gameDataResult"
  | "trailerSources";

export type ThemeRequest = "gameData" | "trailerSources";

export interface ThemeEnvelope {
  channel: typeof CHANNEL;
  version: typeof VERSION;
  type: ThemeMessageType;
  [key: string]: unknown;
}
