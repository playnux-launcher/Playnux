import { bridge } from "./host";
import type { Game } from "../../../../bindings/github.com/playnux/core/game/models.js";

export const runtime = {
  openProperties(game: Game, tab = "general") { bridge().action("properties", game.id, { tab }); },
  publishTheme() {},
  bigPictureOpen() { return false; },
  setBigPictureGames(_games: Game[]) {},
  libraryChanged() {},
  refreshStores() {},
  downloadGames(_ids: string[]) {},
};
