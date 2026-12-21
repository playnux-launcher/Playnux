import { bridge } from "./host";
import type { Game } from "../../../../bindings/github.com/playnux/core/game/models.js";

export async function launchGame(game: Game): Promise<void> {
  bridge().action("launch", game.id);
}

export async function installGame(game: Game): Promise<void> {
  bridge().action("install", game.id);
}
