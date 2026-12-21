/**
 * Host services the screens need but do not own.
 *
 * Big Picture, the theme frame, the Settings dialog, and the Properties dialog
 * are created by `main.ts`, which is also the only place that knows how they fit
 * together. This registry lets a screen ask for one of them without importing
 * the composition root (no import cycle) and without owning a second copy.
 *
 * Defaults are no-ops: a screen imported before startup simply does nothing
 * instead of throwing.
 */

import type { Game } from "../../bindings/github.com/playnux/core/game/models.js";
import type { PropertiesTab } from "../system/game-properties";

export interface AppRuntime {
  /** Sends state (surface, busy, preferences) to an external theme frame. */
  publishTheme: () => void;
  /** Tells an external theme that the visible library changed and must be queried again. */
  libraryChanged: () => void;
  bigPictureOpen: () => boolean;
  /** Pushes a new library snapshot to Big Picture while it is open. */
  setBigPictureGames: (games: Game[]) => void;
  closeBigPicture: () => void;
  /** Reloads the store list inside the Settings dialog. */
  refreshStores: () => void;
  /** Marks freshly discovered games for the Settings download queue. */
  downloadGames: (ids: string[]) => void;
  openProperties: (game: Game, tab: PropertiesTab) => void;
  recordGameError: (game: string, action: string, message: string, at?: number) => void;
}

export const runtime: AppRuntime = {
  publishTheme: () => undefined,
  libraryChanged: () => undefined,
  bigPictureOpen: () => false,
  setBigPictureGames: () => undefined,
  closeBigPicture: () => undefined,
  refreshStores: () => undefined,
  downloadGames: () => undefined,
  openProperties: () => undefined,
  recordGameError: () => undefined,
};

/** Called once by the composition root after every service exists. */
export function configureRuntime(next: Partial<AppRuntime>): void {
  Object.assign(runtime, next);
}
