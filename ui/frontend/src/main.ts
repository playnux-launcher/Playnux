import "./styles/index.css";
import { Events, Window } from "@wailsio/runtime";
import * as HostService from "../bindings/github.com/playnux/ui/host/host.js";
import type { Game } from "../bindings/github.com/playnux/core/game/models.js";
import type { Manifest } from "../bindings/github.com/playnux/core/plugins/api/models.js";
import type { PluginInfo, Preferences } from "../bindings/github.com/playnux/core/api/system/models.js";
import { byId } from "./components/ui";
import { hideBrowserContextMenu } from "./shared/browser-context-menu";
import { pickOne, type PickMode, type PickOption } from "./components/pick-one";
import {
  applyThemeStylesheets,
  applyUISettings,
  setThemes,
  themeFrontendURL,
  themeFrontendSelection,
  type ThemeInfo,
} from "./theme/appearance";
import { createThemeFrontend } from "./theme/frontend";
import { toGameDataUpdate, toThemeGameData } from "./theme/game-data";
import { toGameLaunchUpdate, toThemeGameLaunch } from "./theme/game-launch";
import { playQuasar, type QuasarTransition } from "./library/quasar-transition";
import { setupSettings } from "./system/settings";
import type { DownloadProgress } from "./system/background-downloads";
import { installDeepSleep } from "./system/deep-sleep";
import { setupGameProperties } from "./system/game-properties";
import { setupNotifications } from "./system/notifications";
import { replayOnboarding, setupOnboarding } from "./system/onboarding";
import { createManualAdd } from "./library/manual-add";
import { setupPluginFailures } from "./system/plugin-failures";
import { openPluginPage } from "./plugins/plugin-page";
import { setupDebugHUD } from "./system/debug-hud";
import { messageOf, showToast } from "./shared/feedback";
import { gameFromData } from "./shared/game-data";
import { uiFromPreferences } from "./shared/preferences";
import { authorizeThemeGamePage, isVisibleThemeGameData, projectThemeGameActions } from "./theme/game-actions";
import { language, translateStatic, t } from "./i18n";
import { setupUpdates } from "./system/updates";
import { configureRuntime } from "./app/runtime";
import { pluginCapabilities, state, themeCapabilities, themeOperation } from "./app/state";

hideBrowserContextMenu();

import { installGame, launchGame, uninstallGame } from "./library/lifecycle";


// A failed built-in iframe is removed and replaced with the System-owned
// recovery pane until the user retries or chooses another theme in Settings.
let builtinThemeRecoveryActive = false;
let builtinEntryProblemReported = false;
const bigPictureTransition = byId<HTMLElement>("big-picture-transition");

document.documentElement.lang = language;
translateStatic(document.body);
setupDebugHUD();

// Notifications own their own dialog and list; the library only records errors.
let themeNotificationCount = 0;
let themeDownloadProgress: DownloadProgress = { active: false, label: "", item: "", total: 0, finished: 0, failures: 0 };
let themeFrontendRef: ReturnType<typeof createThemeFrontend> | undefined;
const recordGameError = setupNotifications(
  byId<HTMLDialogElement>("notifications-dialog"),
  byId<HTMLButtonElement>("notifications-open"),
  byId("notifications-count"),
  byId("notifications-list"),
  byId<HTMLButtonElement>("notifications-clear"),
  byId<HTMLButtonElement>("notifications-close"),
  (count) => {
    themeNotificationCount = count;
    themeFrontendRef?.publish();
  },
);

const pluginFailures = setupPluginFailures({
  reportPlugin: (pluginID) => settingsDialog.reportPlugin(pluginID),
  openLogs: () => byId<HTMLButtonElement>("notifications-open").click(),
  notify: (name, message) => {
    recordGameError(name, t("Plugin disabled"), message);
    void settingsDialog.refreshPluginStatus();
  },
});

let bigPictureCoverUsers = 0;
let openingBigPicture = false;
let activeQuasar: QuasarTransition | null = null;

function bigPictureMotionEnabled(): boolean {
  return state.ui.transitions && !window.matchMedia("(prefers-reduced-motion: reduce)").matches;
}

function activeThemeEntry(bigPicture: boolean): string | undefined {
  const active = bigPicture
    ? state.ui.big_picture_theme || state.ui.theme
    : state.ui.theme;
  if (builtinThemeRecoveryActive && active === "theme-playnite-dark") return undefined;
  return themeFrontendURL(state.ui, bigPicture);
}

// showBigPictureCover resolves after the fade-in, not when the class changes.
// The fullscreen call and the theme swap then happen behind an opaque layer.
function showBigPictureCover(intro = false): Promise<void> {
  bigPictureCoverUsers++;
  if (!bigPictureMotionEnabled()) return Promise.resolve();
  bigPictureTransition.classList.add("is-visible");
  // The Dark package uses the Quasar intro when entering its Big Picture view.
  // Keep this keyed to that package id; a theme load failure uses System recovery.
  const bigPictureTheme = state.ui.big_picture_theme || state.ui.theme;
  if (intro && bigPictureTheme === "theme-playnite-dark" && !builtinThemeRecoveryActive
    && themeFrontendSelection(state.ui, true).status === "entry") {
    activeQuasar?.dispose();
    activeQuasar = playQuasar(bigPictureTransition);
    bigPictureTransition.classList.add("is-quasar");
    return activeQuasar.peak;
  }
  return new Promise((resolve) => {
    window.setTimeout(resolve, 180);
  });
}

function hideBigPictureCover(): void {
  bigPictureCoverUsers = Math.max(0, bigPictureCoverUsers - 1);
  if (bigPictureCoverUsers > 0) return;
  const quasar = activeQuasar;
  activeQuasar = null;
  if (!quasar) {
    bigPictureTransition.classList.remove("is-visible");
    return;
  }
  void quasar.done.then(() => {
    quasar.dispose();
    bigPictureTransition.classList.remove("is-quasar");
    bigPictureTransition.classList.remove("is-visible");
  });
}

let bigPictureActive = false;
let previousWindowState: "fullscreen" | "maximized" | "windowed" | null = null;
let fullscreenChanging = false;
const bigPicture = {
  isOpen: () => bigPictureActive,
  setGames: (_games: Game[]) => undefined,
  async prepareOpen(): Promise<void> {
    if (import.meta.env.MODE === "dev-view" || previousWindowState || fullscreenChanging) return;
    fullscreenChanging = true;
    try {
      if (await Window.IsFullscreen()) previousWindowState = "fullscreen";
      else if (await Window.IsMaximised()) { previousWindowState = "maximized"; await Window.Fullscreen(); }
      else { previousWindowState = "windowed"; await Window.Fullscreen(); }
    } finally { fullscreenChanging = false; }
  },
  async cancelPreparedOpen(): Promise<void> {
    const previous = previousWindowState;
    if (!previous || import.meta.env.MODE === "dev-view") return;
    previousWindowState = null;
    fullscreenChanging = true;
    try { if (previous !== "fullscreen") await Window.UnFullscreen(); }
    finally { fullscreenChanging = false; }
  },
  async open(_games: Game[], _selectedID = ""): Promise<void> {
    bigPictureActive = true;
    syncThemeFrontend();
  },
  close(): void {
    if (!bigPictureActive) return;
    void (async () => {
      await showBigPictureCover();
      bigPictureActive = false;
      syncThemeFrontend();
      await bigPicture.cancelPreparedOpen();
      hideBigPictureCover();
    })();
  },
};

// The Add game dialog owns its own state; the library only hears about the
// result and reloads.
const manualAdd = createManualAdd({
  reloadLibrary: (discoverNew) => refreshLibrarySnapshot(discoverNew),
  selectGame: async (game) => { state.detailsGame = game; themeFrontend.libraryChanged(); },
  openStores: () => settingsDialog.open("stores", "linux"),
  closeSettings: () => {
    if (settingsDialog.isOpen()) settingsDialog.close();
  },
});

let systemGameMenuSequence = 0;

function closeSystemGameMenu(): void {
  systemGameMenuSequence++;
  const menu = byId<HTMLElement>("system-game-menu");
  if (menu.matches(":popover-open")) menu.hidePopover();
}

/** Opens the single System-owned game menu; themes send only the game and point. */
async function openSystemGameMenu(game: Game, x: number, y: number): Promise<void> {
  const menu = byId<HTMLElement>("system-game-menu");
  const sequence = ++systemGameMenuSequence;
  const existing = menu.matches(":popover-open");
  if (existing) menu.hidePopover();
  let infos: PluginInfo[] = [];
  try {
    infos = (await HostService.GetPlugins("")) ?? [];
  } catch {
    infos = [];
  }
  if (sequence !== systemGameMenuSequence) return;
  menu.replaceChildren();
  const add = (label: string, action: () => void | Promise<void>): HTMLButtonElement => {
    const button = document.createElement("button");
    button.type = "button";
    button.setAttribute("role", "menuitem");
    button.textContent = label;
    button.addEventListener("click", () => {
      closeSystemGameMenu();
      void Promise.resolve(action()).catch((error) => showToast(messageOf(error), true));
    });
    menu.append(button);
    return button;
  };
  const separator = (): void => {
    const line = document.createElement("div");
    line.className = "menu-separator";
    line.setAttribute("role", "separator");
    menu.append(line);
  };
  menu.setAttribute("aria-label", t("Game actions"));
  const caps = themeCapabilities(game);
  if (caps.launch) add(t("Play"), () => launchGame(game, bigPicture.isOpen() ? "big" : "details"));
  else if (!game.is_installed && caps.install) add(t("Install"), () => installGame(game));
  add(t("Properties"), () => properties.open(game, "general"));
  add(t("Launch options…"), () => properties.open(game, "launch"));
  add(t("Edit cover…"), () => properties.open(game, "artwork"));
  add(t("Edit icon…"), () => properties.open(game, "artwork"));
  add(t("Download metadata…"), () => settingsDialog.openMetadata(game));
  add(t("Hide from library"), async () => {
    await HostService.AddGameData(game.id, { game: { hidden: true } });
    await refreshLibrarySnapshot();
  });
  const items = projectThemeGameActions(infos, language);
  if (items.length) separator();
  for (const item of items) {
    add(item.label, async () => {
      if (item.screenId) {
        const manifest = authorizeThemeGamePage(infos, item.pluginId, item.screenId);
        if (!manifest) throw new Error(t("This plugin action is unavailable."));
        await openPluginPage(manifest as unknown as Manifest, item.screenId, game);
        return;
      }
      if (item.actionId) {
        await HostService.Run(item.actionId, { game_id: game.id, game_name: game.name });
      }
    });
  }
  const frame = document.querySelector<HTMLIFrameElement>("#theme-frontend iframe");
  const frameRect = frame?.getBoundingClientRect();
  menu.style.left = "0px";
  menu.style.top = "0px";
  menu.showPopover();
  const left = Math.max(8, Math.min(x + (frameRect?.left ?? 0), window.innerWidth - menu.offsetWidth - 8));
  const top = Math.max(8, Math.min(y + (frameRect?.top ?? 0), window.innerHeight - menu.offsetHeight - 8));
  menu.style.left = `${left}px`;
  menu.style.top = `${top}px`;
  menu.querySelector<HTMLButtonElement>("button")?.focus({ preventScroll: true });
}

const themeFrontend = createThemeFrontend(byId("theme-frontend"), {
  capabilities: themeCapabilities,
  operation: themeOperation,
  busy: () => state.launching || state.installing || Boolean(state.uninstallingGameID),
  reducedEffects: () => !state.ui.transitions
    || window.matchMedia("(prefers-reduced-motion: reduce)").matches,
  notificationCount: () => themeNotificationCount,
  downloadProgress: () => themeDownloadProgress,
  launch: (game) => launchGame(game, bigPicture.isOpen() ? "big" : "details"),
  install: installGame,
  uninstall: uninstallGame,
  favorite: async (game, favorite) => {
    const data = await HostService.AddGameData(game.id, { game: { favorite } });
    const updated = gameFromData(data, game);
    if (updated) applyUpdatedGame(updated);
  },
  properties: (game) => properties.open(game, "general"),
  gameMenu: (game, x, y) => void openSystemGameMenu(game, x, y),
  closeGameMenu: closeSystemGameMenu,
  gameData: async (gameID) => toThemeGameData(await HostService.GetGameData(gameID)),
  addGameData: async (gameID, update) =>
    toThemeGameData(await HostService.AddGameData(gameID, toGameDataUpdate(update))),
  gameLaunch: async (gameID) => toThemeGameLaunch(await HostService.GetGameLaunch(gameID)),
  addGameLaunch: async (gameID, update) =>
    toThemeGameLaunch(await HostService.AddGameLaunch(gameID, toGameLaunchUpdate(update))),
  run: (actionID, args) => HostService.Run(actionID, args),
  openPluginPage: async (pluginID, screenID, gameID) => {
    const data = await HostService.GetGameData(gameID);
    if (!isVisibleThemeGameData(data as { game?: Record<string, unknown> | null }, gameID)) {
      throw new Error(t("Game is unavailable."));
    }
    const infos = await HostService.GetPlugins("");
    const manifest = authorizeThemeGamePage(infos ?? [], pluginID, screenID);
    if (!manifest) throw new Error(t("This plugin page is not available for this game."));
    const resolvedGame = gameFromData(data);
    if (!resolvedGame) throw new Error(t("Game is unavailable."));
    await openPluginPage(manifest, screenID, resolvedGame);
  },
  gameActions: async (gameID) => {
    if (!gameID) return [];
    // Resolve visibility and existence before inspecting manifests. The theme
    // never receives actions for a hidden game, even if it asks directly.
    const data = await HostService.GetGameData(gameID);
    if (!isVisibleThemeGameData(data as { game?: Record<string, unknown> | null }, gameID)) return [];

    return projectThemeGameActions((await HostService.GetPlugins("")) ?? [], language);
  },
  appMenuActions: async () => {
    const infos = (await HostService.GetPlugins("")) ?? [];
    const result: { pluginId: string; screenId: string; label: string }[] = [];
    for (const info of infos) {
      if (!info.installed || !info.enabled || !info.loaded || info.kind === "theme") continue;
      const declaredScreens = new Set((info.screens ?? []).filter((screen) => screen.page && screen.id).map((screen) => screen.id));
      for (const item of info.menuActions ?? []) {
        if (item.location !== "app" || !item.screenId || item.actionId) continue;
        if (!declaredScreens.has(item.screenId)) continue;
        const label = info.translations?.[language]?.[item.label ?? ""]
          ?? info.translations?.[language.split("-")[0]]?.[item.label ?? ""]
          ?? info.translations?.en?.[item.label ?? ""]
          ?? item.label
          ?? item.screenId;
        result.push({ pluginId: info.id, screenId: item.screenId, label: String(label).trim() || item.screenId });
        if (result.length >= 64) return result;
      }
    }
    return result;
  },
  openAppPluginPage: async (pluginID, screenID) => {
    const info = ((await HostService.GetPlugins("")) ?? []).find((item) => item.id === pluginID);
    if (!info?.installed || !info.enabled || !info.loaded || info.kind === "theme") {
      throw new Error(t("This plugin page is not available."));
    }
    const screen = (info.screens ?? []).find((item) => item.id === screenID && item.page);
    const declaredInAppMenu = (info.menuActions ?? []).some((item) =>
      item.location === "app" && item.screenId === screenID && !item.actionId);
    if (!screen || !declaredInAppMenu) throw new Error(t("This plugin page is not available."));
    await openPluginPage(info as unknown as Parameters<typeof openPluginPage>[0], screenID);
  },
  gamesQuery: async (query) => {
    const page = await HostService.GetGames(query);
    return {
      items: (page?.items ?? []) as Record<string, unknown>[],
      total: page?.total ?? 0,
      limit: page?.limit ?? 0,
      offset: page?.offset ?? 0,
      counts: page?.counts ?? { all: 0, installed: 0, favorites: 0, recent: 0 },
      sources: page?.sources ?? [],
    };
  },
  addGame: manualAdd.open,
  settings: () => settingsDialog.open("appearance"),
  syncAll: () => settingsDialog.syncAll(),
  metadata: () => settingsDialog.openMetadata(),
  plugins: () => settingsDialog.open("plugins"),
  updates: () => openUpdates(),
  store: () => settingsDialog.open("catalog"),
  installed: () => settingsDialog.open("installed"),
  notifications: () => byId("notifications-open").click(),
  closeNotifications: () => {
    const dialog = byId<HTMLDialogElement>("notifications-dialog");
    if (dialog.open) dialog.close();
  },
  bigPicture: (open) => open ? openBigPicture() : bigPicture.close(),
  themeFailed: (themeID, surface, detail) => {
    recordGameError(themeID, t("Theme load error"), detail);
    const failureMessage = t("Theme failed to load. Retry the theme or open Settings to choose another one.");
    if (themeID === "theme-playnite-dark") {
      builtinThemeRecoveryActive = true;
      themeFrontend.show(undefined, surface);
      byId<HTMLElement>("theme-recovery-details").textContent = detail;
      byId<HTMLElement>("theme-recovery").hidden = false;
      showToast(failureMessage, true);
      return;
    }
    pluginFailures.show(themeID, themeID, `${failureMessage}\n\n${detail}`);
    void HostService.AddPreferences({ appearance: surface === "big-picture"
      ? { big_picture_theme: "theme-playnite-dark" }
      : { theme: "theme-playnite-dark" } })
      .catch((error) => showToast(messageOf(error), true));
  },
  themeRuntimeError: (themeID, surface, detail) => {
    recordGameError(themeID, t("Theme runtime error"), `${detail}\nSurface: ${surface}`);
    showToast(t("A theme script error was recorded. Open logs for details."), true);
  },
});
themeFrontendRef = themeFrontend;

// Accessibility preferences can change while Playnux is open. Update the
// native surface policy and republish the state so active theme frames switch
// effects without waiting for a library refresh.
if (typeof window.matchMedia === "function") {
  window.matchMedia("(prefers-reduced-motion: reduce)").addEventListener("change", () => {
    applyUISettings(state.ui);
    themeFrontend.publish();
  });
}

function syncThemeFrontend(): void {
  const big = bigPicture.isOpen();
  document.documentElement.style.setProperty("--ui-app-scale", big ? "1" : "1.2");
  const active = big ? state.ui.big_picture_theme || state.ui.theme : state.ui.theme;
  const selection = themeFrontendSelection(state.ui, big);
  const entry = activeThemeEntry(big);
  const missingBuiltinEntry = active === "theme-playnite-dark" && selection.status !== "entry";
  if (missingBuiltinEntry && !builtinEntryProblemReported) {
    builtinEntryProblemReported = true;
    const message = t("The built-in theme package is missing a valid entry. Retry the theme or open Settings to choose another one.");
    recordGameError("Playnux Dark", "Theme", message);
    showToast(message, true);
  } else if (!missingBuiltinEntry) {
    builtinEntryProblemReported = false;
  }
  const recovering = active === "theme-playnite-dark" && (builtinThemeRecoveryActive || missingBuiltinEntry);
  byId<HTMLElement>("theme-recovery").hidden = !recovering;
  themeFrontend.show(recovering ? undefined : entry, big ? "big-picture" : "library");
}

// ── Big Picture entry ───────────────────────────────────────────────────────

async function openBigPicture(): Promise<void> {
  if (openingBigPicture || bigPicture.isOpen()) return;
  if (state.counts.all === 0) {
    showToast(t("There are no games in this view to open in Big Picture."), true);
    return;
  }

  openingBigPicture = true;
  try {
    // Enter fullscreen and create the theme frame behind the host cover. Wait
    // for the theme's ready message before revealing it, so a slow package does
    // not show an empty frame before the active theme is ready.
    await bigPicture.prepareOpen();
    await showBigPictureCover(true);
    // Enter on the game the user picked in the library, whichever pane holds
    // the selection: the details page or the grid drawer.
    await bigPicture.open(state.visibleGames, state.detailsGame?.id || state.selectedGame?.id || "");
    await themeFrontend.whenReady();
    await new Promise<void>((resolve) => requestAnimationFrame(() => requestAnimationFrame(() => resolve())));
  } catch (error) {
    if (!bigPicture.isOpen()) await bigPicture.cancelPreparedOpen();
    showToast(t("Could not enter full screen. {0}", messageOf(error)), true);
  } finally {
    hideBigPictureCover();
    openingBigPicture = false;
  }
}

// ── Events ──────────────────────────────────────────────────────────────────

function setupEventListeners(): void { manualAdd.setup(); }

async function refreshLibrarySnapshot(_discoverNew = false): Promise<void> {
  try {
    const page = await HostService.GetGames({ limit: 0 });
    state.visibleGames = (page?.items ?? []).filter((game): game is Game => Boolean(game));
    state.counts = page?.counts ?? state.counts;
    state.sources = page?.sources ?? [];
    themeFrontend.libraryChanged();
  } catch (error) {
    showToast(messageOf(error), true);
  }
}

// ── Startup ─────────────────────────────────────────────────────────────────

installDeepSleep();
setupEventListeners();

function applyDownloadedGames(games: Game[]): void {
  const byID = new Map(games.map((game) => [game.id, game]));
  const queryChanged = games.some((updated) => {
    const previous = state.visibleGames.find((item) => item.id === updated.id)
      ?? (state.detailsGame?.id === updated.id ? state.detailsGame : null)
      ?? (state.selectedGame?.id === updated.id ? state.selectedGame : null);
    return previous ? gameAffectsLibraryQuery(previous, updated) : Boolean(state.searchQuery.trim());
  });
  state.visibleGames = state.visibleGames.map((game) => byID.get(game.id) ?? game);
  if (state.detailsGame) state.detailsGame = byID.get(state.detailsGame.id) ?? state.detailsGame;
  if (state.selectedGame) state.selectedGame = byID.get(state.selectedGame.id) ?? state.selectedGame;
  themeFrontend.updateGames(games);
  if (queryChanged) themeFrontend.libraryChanged();
}

function gameAffectsLibraryQuery(previous: Game, updated: Game): boolean {
  return previous.name !== updated.name
    || previous.is_installed !== updated.is_installed
    || previous.favorite !== updated.favorite
    || previous.hidden !== updated.hidden
    || previous.source !== updated.source
    || previous.plugin_id !== updated.plugin_id
    || previous.playtime !== updated.playtime
    || previous.last_activity !== updated.last_activity;
}

// refreshThemes reloads the theme packages and applies the current one, so a
// theme installed while the app is open works without a restart.
async function refreshThemes(): Promise<void> {
  try {
    const infos = (await HostService.GetPlugins("theme")) ?? [];
    setThemes(infos.map((info) => info.theme).filter(Boolean) as ThemeInfo[]);
  } catch {
    setThemes([]);
  }
  applyThemeStylesheets(state.ui);
  syncThemeFrontend();
}

// applyPreferences is the single path that applies language and appearance
// changes pushed by the Host after AddPreferences.
function applyPreferences(preferences: Preferences): void {
  const next = uiFromPreferences(preferences);
  const savedLanguage = preferences.general?.language ?? "";
  if (savedLanguage && savedLanguage !== language) {
    localStorage.setItem("playnux:language", savedLanguage);
    location.reload();
    return;
  }
  const previous = state.ui;
  const themeChanged = next.theme !== previous.theme || next.big_picture_theme !== previous.big_picture_theme;
  const appearanceChanged = themeChanged
    || next.view_mode !== previous.view_mode
    || next.font_scale !== previous.font_scale
    || next.gpu_acceleration !== previous.gpu_acceleration
    || next.transitions !== previous.transitions
    || next.background_trailer !== previous.background_trailer
    || next.big_picture_trailer !== previous.big_picture_trailer;
  if (!appearanceChanged) return;
  if (bigPicture.isOpen() && themeChanged) bigPicture.close();
  state.ui = applyUISettings(next);
  if (next.view_mode !== previous.view_mode) {
    state.ui.view_mode = next.view_mode;
  }
  if (themeChanged) void refreshThemes();
  else {
    applyThemeStylesheets(state.ui);
    syncThemeFrontend();
  }
}

const settingsDialog = setupSettings({
  stores: () => state.storeList,
  setStores: (stores) => { state.storeList = stores; },
  listGames: async () => {
    const page = await HostService.GetGames({ fields: ["id", "name"] });
    return (page?.items ?? []) as Game[];
  },
  filteredGames: () => state.visibleGames,
  selected: () => state.selectedGame || state.detailsGame,
  addGame: manualAdd.open,
  reload: (discoverNew = false) => refreshLibrarySnapshot(discoverNew),
  applyDownloads: applyDownloadedGames,
  recordGameError,
  error: messageOf,
  report: showToast,
  downloadProgress: (progress) => {
    themeDownloadProgress = progress;
    themeFrontend.publish();
  },
});

void pluginFailures.refresh();
window.setInterval(() => void pluginFailures.refresh(), 3000);

function applyUpdatedGame(updated: Game): void {
  const previous = state.visibleGames.find((item) => item.id === updated.id)
    ?? (state.detailsGame?.id === updated.id ? state.detailsGame : null)
    ?? (state.selectedGame?.id === updated.id ? state.selectedGame : null);
  const queryChanged = !previous || gameAffectsLibraryQuery(previous, updated);
  themeFrontend.updateGames([updated]);
  state.visibleGames = state.visibleGames.map((item) => item.id === updated.id ? updated : item);
  if (state.detailsGame?.id === updated.id) { state.detailsGame = updated; }
  if (state.selectedGame?.id === updated.id) { state.selectedGame = updated; }
  if (queryChanged) themeFrontend.libraryChanged();
}

byId("appearance-replay-tutorial").addEventListener("click", () => {
  settingsDialog.close();
  replayOnboarding();
});

const properties = setupGameProperties({
  error: messageOf,
  recordGameError,
  toast: showToast,
  onGameUpdated: applyUpdatedGame,
});

// Screens ask for Big Picture, Settings, the theme frame, and the Properties
// dialog through this registry instead of importing this file.
configureRuntime({
  publishTheme: () => themeFrontend.publish(),
  libraryChanged: () => themeFrontend.libraryChanged(),
  bigPictureOpen: () => bigPicture.isOpen(),
  setBigPictureGames: (games) => bigPicture.setGames(games),
  closeBigPicture: () => bigPicture.close(),
  refreshStores: () => settingsDialog.refreshStores(),
  downloadGames: (ids) => settingsDialog.downloadNew(ids),
  openProperties: (game, tab) => properties.open(game, tab),
  recordGameError,
});

Events.On("gameplay:launch-error", (event) => {
  const result = event.data as { game?: string; message?: string } | null;
  if (!result?.game || !result.message) return;
  recordGameError(result.game, t("Game process"), result.message);
  showToast(t("{0} failed. See Notifications.", result.game), true);
});

// GTK's native game context menu sends these events back through Wails. Keep
// the menu actions routed through the same System APIs as the visible UI.
Events.On("library:game-menu", (event) => {
  const data = event.data as { id?: string; action?: string } | null;
  const game = state.visibleGames.find((item) => item.id === data?.id);
  if (!game) return;
  switch (data?.action) {
    case "play": void launchGame(game); break;
    case "details": properties.open(game, "general"); break;
    case "hide":
      void HostService.AddGameData(game.id, { game: { hidden: true } })
        .then(() => refreshLibrarySnapshot())
        .catch((error) => showToast(messageOf(error), true));
      break;
    case "metadata": settingsDialog.openMetadata(game); break;
    case "cover":
    case "icon": properties.open(game, "artwork"); break;
    case "launch": properties.open(game, "launch"); break;
  }
});

Events.On("library:plugin-menu", (event) => {
  const data = event.data as { id?: string; plugin_id?: string; action_id?: string; screen_id?: string } | null;
  if (!data?.id || !data.plugin_id) return;
  const game = state.visibleGames.find((item) => item.id === data.id);
  if (!game) return;
  void HostService.GetPlugins("").then(async (infos) => {
    const info = (infos ?? []).find((item) => item.id === data.plugin_id);
    if (!info?.enabled || !info.loaded || info.kind === "theme") throw new Error(t("This plugin is unavailable."));
    const manifest = info as Manifest;
    if (data.screen_id) {
      const declared = manifest.menuActions?.some((item) => item.location === "game" && item.screenId === data.screen_id);
      if (!declared) throw new Error(t("This plugin action is unavailable."));
      await openPluginPage(manifest, data.screen_id, game);
      return;
    }
    if (data.action_id) {
      const declared = manifest.menuActions?.some((item) => item.location === "game" && item.actionId === data.action_id);
      if (!declared) throw new Error(t("This plugin action is unavailable."));
      await HostService.Run(data.action_id, { game_id: game.id, game_name: game.name });
    }
  }).catch((error) => showToast(messageOf(error), true));
});

Events.On("playnux:pick-one-request", (event) => {
  const request = event.data as { requestId?: string; mode?: PickMode; options?: PickOption[] } | null;
  if (!request?.requestId || !request.options?.length || (request.mode !== "img" && request.mode !== "details")) return;
  void pickOne(request.mode, request.options)
    .then((selected) => HostService.ResolvePickOne(request.requestId!, selected?.id ?? ""))
    .catch((error: unknown) => {
      void HostService.ResolvePickOne(request.requestId!, "");
      showToast(messageOf(error), true);
    });
});

Events.On("preferences:changed", (event) => {
  const preferences = event.data as Preferences | null;
  if (preferences) applyPreferences(preferences);
});

Events.On("gameplay:session-updated", (event) => {
  const data = event.data as { game_id?: string; playtime?: number; play_count?: number; last_activity?: string } | null;
  if (!data?.game_id) return;
  const update = (game: Game): Game => ({
    ...game,
    playtime: data.playtime ?? game.playtime,
    play_count: data.play_count ?? game.play_count,
    last_activity: data.last_activity ?? game.last_activity,
  });
  const currentGame = state.visibleGames.find((game) => game.id === data.game_id)
    ?? (state.detailsGame?.id === data.game_id ? state.detailsGame : null)
    ?? (state.selectedGame?.id === data.game_id ? state.selectedGame : null);
  if (currentGame) applyUpdatedGame(update(currentGame));
  else themeFrontend.libraryChanged();
});

Events.On("gameplay:session-stopped", (event) => {
  const data = event.data as { game_id?: string } | null;
  if (!data?.game_id) return;
  // Local playtime is finalized by the Core before this event.
  void refreshLibrarySnapshot();
});

async function start(): Promise<void> {
  // Capabilities of loaded plugins decide whether Install/Uninstall appears.
  try {
    const infos = (await HostService.GetPlugins("")) ?? [];
    const manifests = infos.filter((info) => info.kind !== "theme") as Manifest[];
    pluginCapabilities.clear();
    for (const manifest of manifests) {
      pluginCapabilities.set(manifest.id, new Set(manifest.capabilities ?? []));
    }
  } catch {
    // Without manifests, lifecycle buttons stay hidden.
  }
  // Local scanning is manual; startup only restores saved appearance and the
  // already imported library. The theme list decides which stylesheet loads.
  await refreshThemes();
  try {
    const preferences = await HostService.GetPreferences("");
    state.ui = applyUISettings(uiFromPreferences(preferences));
    applyThemeStylesheets(state.ui);
    syncThemeFrontend();
    const storedLanguage = preferences?.general?.language ?? "";
    if (storedLanguage && storedLanguage !== language) {
      localStorage.setItem("playnux:language", storedLanguage);
      location.reload();
      return;
    }
    if (storedLanguage) void HostService.SetInterfaceLanguage(storedLanguage).catch(() => undefined);
  } catch {
    applyUISettings(state.ui);
    applyThemeStylesheets(state.ui);
    syncThemeFrontend();
  }
  await refreshLibrarySnapshot();
  if (import.meta.env.MODE === "dev-view") {
    const screen = new URLSearchParams(location.search).get("screen");
    if (!sessionStorage.getItem("playnux:preview-notifications-v2")) {
      sessionStorage.setItem("playnux:preview-notifications-v2", "true");
      const now = Date.now();
      const samples = [
        ["Game process", "The game closed unexpectedly. Check its launch options."],
        ["Uninstall", "The store client is not running."],
        ["Install", "The download was interrupted."],
        ["Metadata", "The source is temporarily unavailable."],
        ["Launch", "The selected runner is no longer installed."],
      ];
      for (const [index, [action, message]] of samples.entries()) {
        const game = state.visibleGames[index]?.name ?? t("Library game");
        recordGameError(game, t(action), t(message), now - (samples.length - index) * 3_600_000);
      }
    }
    switch (screen) {
      case "plugins": settingsDialog.open("catalog"); break;
      case "settings": settingsDialog.open("appearance"); break;
      case "installed": settingsDialog.open("installed"); break;
      case "downloads": settingsDialog.open("downloads"); break;
      case "library": settingsDialog.open("library"); break;
      case "properties": if (state.visibleGames[0]) properties.open(state.visibleGames[0], "general"); break;
      case "grid": break;
      case "big-picture": await openBigPicture(); break;
      case "notifications": byId("notifications-open").click(); break;
    }
  }
  // The spotlight only finds real targets after the library loads.
  void setupOnboarding();
}

void start();
byId("theme-recovery-settings").addEventListener("click", () => settingsDialog.open("appearance"));
byId("theme-recovery-logs").addEventListener("click", () => byId<HTMLButtonElement>("notifications-open").click());
byId("theme-recovery-retry").addEventListener("click", () => {
  builtinThemeRecoveryActive = false;
  builtinEntryProblemReported = false;
  byId<HTMLElement>("theme-recovery").hidden = true;
  void refreshThemes();
});
const openUpdates = setupUpdates(showToast);
