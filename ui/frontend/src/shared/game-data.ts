/** Converts the Core game-data snapshot into the Game shape used by the UI. */
import type { Game } from "../../bindings/github.com/playnux/core/game/models.js";
import type { GameData } from "../../bindings/github.com/playnux/core/plugins/api/models.js";

export function gameFromData(data: GameData | null | undefined, previous?: Game | null): Game | null {
  if (!data?.game) return null;
  const game = data.game as unknown as Game;
  if (!game.variants && previous?.variants) return { ...game, variants: previous.variants };
  return game;
}
