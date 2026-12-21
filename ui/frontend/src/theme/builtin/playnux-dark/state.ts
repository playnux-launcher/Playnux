/**
 * Mutable state of the built-in interface.
 *
 * The library snapshot, the selection, the view mode, and the operation flags
 * live in one object so a screen can be read on its own: whatever a module needs
 * is a property here, not a variable hidden in another file. Writes go through
 * the object too, which keeps a reload, a command, and a theme message from
 * disagreeing about the current selection.
 */

import type { Game, GameCounts } from "../../../../bindings/github.com/playnux/core/game/models.js";
import type { StoreInfo } from "../../../../bindings/github.com/playnux/core/api/system/models.js";
type UISettingsLike = { view_mode: ViewMode; background_trailer: boolean; };
const DEFAULT_UI_SETTINGS: UISettingsLike = { view_mode: "details", background_trailer: false };
import { canLaunch, launchBlockReason } from "./library-format";

export type ViewMode = "details" | "grid";
export type EmptyMode = "refresh" | "clear" | "all" | "manual";

/** Reads the persisted List/Grid choice; anything else means the details view. */
function readViewMode(): ViewMode { return "details"; }

export const state = {
  /** What the current view shows. */
  visibleGames: [] as Game[],
  /** Minimal ID projection used only to detect newly imported games after sync. */
  knownGameIDs: [] as string[],
  knownGameIDsInitialized: false,
  /** Visible-library totals returned by the Core with every query. */
  counts: { all: 0, installed: 0, favorites: 0, recent: 0 } as GameCounts,
  /** Source IDs present in the visible library. */
  sources: [] as string[],
  storeList: [] as StoreInfo[],
  activeFilter: "all",
  searchQuery: "",
  /** The game open in the grid drawer. */
  selectedGame: null as Game | null,
  /** The game shown by the details panel. */
  detailsGame: null as Game | null,
  emptyMode: "refresh" as EmptyMode,
  libraryLoading: true,
  launching: false,
  installing: false,
  launchingGameID: "",
  installingGameID: "",
  uninstallingGameID: "",
  viewMode: readViewMode(),
  ui: { ...DEFAULT_UI_SETTINGS, view_mode: readViewMode() } as UISettingsLike,
  gridDirty: true,
  /** Element to return focus to when the drawer closes. */
  lastFocused: null as HTMLElement | null,
  selectedGridId: "",
  loadSequence: 0,
  searchTimer: 0,
};

/** Capabilities each loaded plugin declared, keyed by plugin ID. */
export const pluginCapabilities = new Map<string, Set<string>>();

/** Capabilities come from the manifest; buttons appear only for declared ones. */
export function pluginSupports(game: Game, capability: "install" | "uninstall"): boolean {
  return Boolean((game as Game & { capabilities?: Record<string, boolean> }).capabilities?.[capability]) || (pluginCapabilities.get(game.plugin_id)?.has(capability) ?? false);
}

/**
 * The same availability rules the details panel uses. They travel to an
 * external theme as booleans; the host still validates every action before
 * running a command.
 */
export function themeCapabilities(game: Game) {
  return {
    launch: canLaunch(game),
    install: !game.is_installed && pluginSupports(game, "install"),
    uninstall: game.is_installed && pluginSupports(game, "uninstall"),
    launchReason: launchBlockReason(game),
  };
}

/** Which command, if any, is running for one game. Themes show it as a label. */
export function themeOperation(gameID: string): "" | "launching" | "installing" | "uninstalling" {
  if (state.launchingGameID === gameID) return "launching";
  if (state.installingGameID === gameID) return "installing";
  if (state.uninstallingGameID === gameID) return "uninstalling";
  return "";
}
