/** Shared contract between the System plugin page host and the page runtime. */
export const PLUGIN_PAGE_CHANNEL = "playnux-plugin-page-v1";

export type PluginPageRequestMethod =
  | "getGameData"
  | "addGameData"
  | "getGameLaunch"
  | "addGameLaunch"
  | "getPluginSettings"
  | "addPluginSettings"
  | "pickGameExecutable"
  | "pickDirectory";

export interface PluginPageContext {
  pluginID: string;
  screenID: string;
  gameID: string;
  gameName: string;
}
