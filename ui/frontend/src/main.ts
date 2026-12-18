import "./styles/index.css";
import { Events } from "@wailsio/runtime";
import * as HostService from "../bindings/github.com/playnux/ui/host/host.js";
import type { Game } from "../bindings/github.com/playnux/core/game/models.js";
import type { Manifest } from "../bindings/github.com/playnux/core/plugins/api/models.js";
import "./components/game-card";
import { byId } from "./components/ui";
import { pickOne, type PickMode, type PickOption } from "./components/pick-one";
import {
  applyThemeStylesheets,
  applyUISettings,
  setThemes,
  themeFrontendURL,
  type ThemeInfo,
} from "./theme/appearance";
import { createThemeFrontend } from "./theme/frontend";
import { toGameDataUpdate, toThemeGameData } from "./theme/game-data";
import { toGameLaunchUpdate, toThemeGameLaunch } from "./theme/game-launch";
import { createBigPicture } from "./library/big-picture";
import { playQuasar, type QuasarTransition } from "./library/quasar-transition";
import { setupSettings } from "./system/settings";
import { installDeepSleep } from "./system/deep-sleep";
import { setupGameProperties } from "./system/game-properties";
import { setupNotifications } from "./system/notifications";
import { replayOnboarding, setupOnboarding } from "./system/onboarding";
import { configureDetailsSidebar, configureGridCards } from "./library/library-layout";
import { createManualAdd } from "./library/manual-add";
import { setupLibraryEvents } from "./library/library-events";
import { setupSystemMenu } from "./library/system-menu";
import { setupPluginFailures } from "./system/plugin-failures";
import { openPluginPage } from "./plugins/plugin-page";
import { actionMessage } from "./plugins/action-result";
import { setupDebugHUD } from "./system/debug-hud";
import { messageOf, showToast } from "./shared/feedback";
import { language, translateStatic, t } from "./i18n";
import { setupUpdates } from "./system/updates";
import { configureRuntime } from "./app/runtime";
import { pluginCapabilities, pluginSupports, state, themeCapabilities, themeOperation } from "./app/state";
import {
  bigPictureRoot,
  bigPictureTransition,
  detailsView,
  empty,
  gameGrid,
  sidebarToggle,
  skeleton,
} from "./app/elements";
import {
  openDrawer,
  refreshBackgroundTrailers,
  reloadAll,
  renderDetails,
  renderDrawer,
  renderLibrary,
  renderView,
  releaseLibraryArtwork,
  selectDetails,
  setViewMode,
  hideGame,
  updateCounts,
  updateFilterButtons,
  updateSectionTitle,
} from "./library/screen";
import { installGame, launchGame, uninstallGame } from "./library/lifecycle";

let pluginManifests: Manifest[] = [];

document.documentElement.lang = language;
translateStatic(document.body);
setupDebugHUD();

// Notifications own their own dialog and list; the library only records errors.
const recordGameError = setupNotifications(
  byId<HTMLDialogElement>("notifications-dialog"),
  byId<HTMLButtonElement>("notifications-open"),
  byId("notifications-count"),
  byId("notifications-list"),
  byId<HTMLButtonElement>("notifications-clear"),
  byId<HTMLButtonElement>("notifications-close"),
);

const pluginFailures = setupPluginFailures({
  reportPlugin: (pluginID) => settingsDialog.reportPlugin(pluginID),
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

// showBigPictureCover resolves after the fade-in, not when the class changes.
// The fullscreen call and the theme swap then happen behind an opaque layer.
function showBigPictureCover(intro = false): Promise<void> {
  bigPictureCoverUsers++;
  if (!bigPictureMotionEnabled()) return Promise.resolve();
  bigPictureTransition.classList.add("is-visible");
  // Entering the native screen plays the quasar intro from the design: the
  // camera dives while the library is still visible, and the white flash is the
  // cut. The swap happens at the flash peak, so no screen shows half-applied.
  const bigPictureTheme = state.ui.big_picture_theme || state.ui.theme;
  if (intro && bigPictureTheme === "theme-playnite-dark" && !themeFrontendURL(state.ui, true)) {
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

const bigPicture = createBigPicture({
  root: bigPictureRoot,
  nativeFullscreen: import.meta.env.MODE !== "dev-view",
  motionEnabled: bigPictureMotionEnabled,
  trailersEnabled: () => state.ui.big_picture_trailer,
  onEnter: syncThemeFrontend,
  useExternalView: () => Boolean(themeFrontendURL(state.ui, true)),
  beforeClose: showBigPictureCover,
  afterClose: hideBigPictureCover,
  onExit: () => {
    syncThemeFrontend();
    refreshBackgroundTrailers();
  },
  onError: (error) => showToast(t("Could not restore the window. {0}", messageOf(error)), true),
  onProperties: (game) => properties.open(game, "general"),
  onSettings: () => settingsDialog.open("appearance"),
  // The library notifications live in the host dialog; the controller still
  // closes it with B through the Big Picture action stream.
  onNotifications: () => byId("notifications-open").click(),
  onInstall: (game) => {
    void installGame(game);
  },
  onUninstall: (game) => {
    void uninstallGame(game);
  },
  canInstall: (game) => pluginSupports(game, "install"),
  canUninstall: (game) => pluginSupports(game, "uninstall"),
  onLaunch: (game) => {
    void launchGame(game, "big");
  },
});

// The Add game dialog owns its own state; the library only hears about the
// result and reloads.
const manualAdd = createManualAdd({
  reloadLibrary: (discoverNew) => reloadAll(false, discoverNew),
  selectGame: selectDetails,
  openStores: () => settingsDialog.open("stores", "linux"),
  closeSettings: () => {
    if (settingsDialog.isOpen()) settingsDialog.close();
  },
});

const themeFrontend = createThemeFrontend(byId("theme-frontend"), {
  games: () => state.allGames,
  capabilities: themeCapabilities,
  operation: themeOperation,
  busy: () => state.launching || state.installing || Boolean(state.uninstallingGameID),
  reducedMotion: () => !state.ui.transitions
    || window.matchMedia("(prefers-reduced-motion: reduce)").matches,
  launch: (game) => launchGame(game, bigPicture.isOpen() ? "big" : "details"),
  install: installGame,
  uninstall: uninstallGame,
  favorite: async (game, favorite) => {
    const updated = await HostService.SetGameFavorite(game.id, favorite);
    if (updated) applyUpdatedGame(updated);
  },
  properties: (game) => properties.open(game, "general"),
  gameData: async (gameID) => toThemeGameData(await HostService.GetGameData(gameID)),
  addGameData: async (gameID, update) =>
    toThemeGameData(await HostService.AddGameData(gameID, toGameDataUpdate(update))),
  gameLaunch: async (gameID) => toThemeGameLaunch(await HostService.GetGameLaunch(gameID)),
  addGameLaunch: async (gameID, update) =>
    toThemeGameLaunch(await HostService.AddGameLaunch(gameID, toGameLaunchUpdate(update))),
  runPluginAction: (actionID, args) => HostService.RunPluginAction(actionID, args),
  addGame: manualAdd.open,
  settings: () => settingsDialog.open("appearance"),
  store: () => settingsDialog.open("catalog"),
  installed: () => settingsDialog.open("installed"),
  notifications: () => byId("notifications-open").click(),
  closeNotifications: () => {
    const dialog = byId<HTMLDialogElement>("notifications-dialog");
    if (dialog.open) dialog.close();
  },
  bigPicture: (open) => open ? openBigPicture() : bigPicture.close(),
  themeFailed: (themeID, surface) => {
    recordGameError(themeID, "Theme", "The theme did not initialize; Playnux reverted to the default interface.");
    pluginFailures.show(themeID, themeID, t("Theme failed to load. Playnux restored the default interface."));
    void HostService.GetUISettings().then(async (current) => {
      const updated = { ...current };
      if (surface === "big-picture") updated.big_picture_theme = "theme-playnite-dark";
      else updated.theme = "theme-playnite-dark";
      await HostService.SaveUISettings(updated);
      state.ui = applyUISettings(updated);
      syncThemeFrontend();
    }).catch((error) => showToast(messageOf(error), true));
  },
});

function syncThemeFrontend(): void {
  const big = bigPicture.isOpen();
  document.documentElement.style.setProperty("--ui-app-scale", big ? "1" : "1.2");
  const entry = themeFrontendURL(state.ui, big);
  themeFrontend.show(entry, big ? "big-picture" : "library");
  const nativeShell = document.querySelector<HTMLElement>(".shell");
  const wasHidden = nativeShell?.style.display === "none";
  if (nativeShell) {
    nativeShell.inert = Boolean(entry) || big;
    nativeShell.style.visibility = entry || big ? "hidden" : "";
    nativeShell.style.display = entry || big ? "none" : "";
  }
  if (entry || big) releaseLibraryArtwork();
  else if (wasHidden) renderView();
  bigPictureRoot.inert = Boolean(entry);
}

// ── Big Picture entry ───────────────────────────────────────────────────────

async function openBigPicture(): Promise<void> {
  if (openingBigPicture || bigPicture.isOpen()) return;
  if (state.visibleGames.length === 0 && !themeFrontendURL(state.ui, true)) {
    showToast(t("There are no games in this view to open in Big Picture."), true);
    return;
  }

  openingBigPicture = true;
  try {
    // Enter fullscreen and create the theme frame behind the host cover. Wait
    // for the theme's ready message before revealing it, so a slow package does
    // not show an empty frame. The native Big Picture resolves immediately.
    await bigPicture.prepareOpen();
    await showBigPictureCover(true);
    // Enter on the game the user picked in the library, whichever pane holds
    // the selection: the details page or the grid drawer.
    await bigPicture.open(state.visibleGames, state.detailsGame?.id || state.selectedGame?.id || "");
    await themeFrontend.whenReady();
    await new Promise<void>((resolve) => requestAnimationFrame(() => requestAnimationFrame(() => resolve())));
    refreshBackgroundTrailers();
  } catch (error) {
    if (!bigPicture.isOpen()) await bigPicture.cancelPreparedOpen();
    showToast(t("Could not enter full screen. {0}", messageOf(error)), true);
  } finally {
    hideBigPictureCover();
    openingBigPicture = false;
  }
}

// ── Events ──────────────────────────────────────────────────────────────────

function setupEventListeners(): void {
  configureDetailsSidebar(detailsView, sidebarToggle, () => setViewMode("details"));
  configureGridCards(gameGrid);
  // Both setups run before the Settings dialog exists, so they receive a getter
  // instead of the controller itself.
  setupSystemMenu({
    settings: () => settingsDialog,
    manualAdd,
    openBigPicture,
  });
  setupLibraryEvents({
    settings: () => settingsDialog,
    manualAdd,
    openBigPicture,
    bigPictureOpen: () => bigPicture.isOpen(),
  });
  manualAdd.setup();
}

function setupSkeleton(): void {
  const cards: HTMLElement[] = [];
  for (let index = 0; index < 12; index++) {
    const card = document.createElement("div");
    card.className = "skeleton-card";
    cards.push(card);
  }
  skeleton.replaceChildren(...cards);
}

// ── Startup ─────────────────────────────────────────────────────────────────

installDeepSleep();
setupSkeleton();
setupEventListeners();
updateFilterButtons();
updateSectionTitle();
updateCounts();
empty.hidden = true;
renderView();

function applyDownloadedGames(games: Game[]): void {
  const byID = new Map(games.map((game) => [game.id, game]));
  state.allGames = state.allGames.map((game) => byID.get(game.id) ?? game);
  themeFrontend.publish();
  state.visibleGames = state.visibleGames.map((game) => byID.get(game.id) ?? game);
  renderLibrary();
}

// refreshThemes reloads the theme packages and applies the current one, so a
// theme installed while the app is open works without a restart.
async function refreshThemes(): Promise<void> {
  try {
    setThemes(((await HostService.GetThemes()) ?? []) as ThemeInfo[]);
  } catch {
    setThemes([]);
  }
  applyThemeStylesheets(state.ui);
  syncThemeFrontend();
}

const settingsDialog = setupSettings({
  stores: () => state.storeList,
  games: () => state.allGames,
  filteredGames: () => state.visibleGames,
  selected: () => state.selectedGame || state.detailsGame,
  addGame: manualAdd.open,
  reload: (discoverNew = false) => reloadAll(false, discoverNew),
  applyDownloads: applyDownloadedGames,
  recordGameError,
  error: messageOf,
  report: showToast,
  applyAppearance: (settings) => {
    if (bigPicture.isOpen() && (settings.theme !== state.ui.theme ||
        settings.big_picture_theme !== state.ui.big_picture_theme)) {
      bigPicture.close();
    }
    state.ui = applyUISettings(settings);
    void refreshThemes();
    refreshBackgroundTrailers();
  },
});

void pluginFailures.refresh();
window.setInterval(() => void pluginFailures.refresh(), 3000);

function applyUpdatedGame(updated: Game): void {
  state.allGames = state.allGames.map((item) => item.id === updated.id ? updated : item);
  themeFrontend.publish();
  state.visibleGames = state.visibleGames.map((item) => item.id === updated.id ? updated : item);
  if (state.detailsGame?.id === updated.id) {
    state.detailsGame = updated;
    renderDetails();
  }
  if (state.selectedGame?.id === updated.id) {
    state.selectedGame = updated;
    renderDrawer(updated);
  }
  renderLibrary();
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
  bigPictureOpen: () => bigPicture.isOpen(),
  setBigPictureGames: (games) => bigPicture.setGames(games),
  closeBigPicture: () => bigPicture.close(),
  refreshStores: () => settingsDialog.refreshStores(),
  downloadGames: (ids) => settingsDialog.downloadNew(ids),
  openProperties: (game, tab) => properties.open(game, tab),
  recordGameError,
});

byId("details-launch-options").addEventListener("click", () => {
  if (state.detailsGame) properties.open(state.detailsGame, "general");
});
byId("details-favorite").addEventListener("click", () => {
  const game = state.detailsGame;
  if (!game) return;
  const button = byId<HTMLButtonElement>("details-favorite");
  button.disabled = true;
  void HostService.SetGameFavorite(game.id, !game.favorite)
    .then((updated) => {
      if (updated) applyUpdatedGame(updated);
    })
    .catch((error: unknown) => showToast(messageOf(error), true))
    .finally(() => {
      button.disabled = false;
    });
});
byId("drawer-launch-options").addEventListener("click", () => {
  if (state.selectedGame) properties.open(state.selectedGame, "general");
});

Events.On("gameplay:launch-error", (event) => {
  const result = event.data as { game?: string; message?: string } | null;
  if (!result?.game || !result.message) return;
  recordGameError(result.game, t("Game process"), result.message);
  showToast(t("{0} failed. See Notifications.", result.game), true);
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

Events.On("gameplay:wake", () => {
  // Local playtime is finalized by the process monitor before this event.
  void reloadAll(false);
});

Events.On("library:game-menu", (event) => {
  const data = event.data as { id?: string; action?: string } | undefined;
  const game = state.visibleGames.find((item) => item.id === data?.id);
  if (!game) return;
  switch (data?.action) {
    case "play": void launchGame(game); break;
    case "details":
      if (state.viewMode === "details") void selectDetails(game);
      else void openDrawer(game);
      break;
    case "hide": void hideGame(game); break;
    case "metadata": properties.open(game, "general"); break;
    case "cover": properties.open(game, "artwork"); break;
    case "icon": properties.open(game, "artwork"); break;
    case "launch": properties.open(game, "launch"); break;
  }
});

Events.On("library:plugin-menu", (event) => {
  const data = event.data as { id?: string; plugin_id?: string; action_id?: string; screen_id?: string } | undefined;
  if (!data) return;
  const game = state.visibleGames.find((item) => item.id === data?.id);
  const manifest = pluginManifests.find((item) => item.id === data?.plugin_id);
  if (!game || !manifest) return;
  if (data.screen_id) {
    void openPluginPage(manifest, data.screen_id, game).catch((error) => showToast(messageOf(error), true));
  } else if (data.action_id) {
    void HostService.RunPluginAction(data.action_id, { game_id: game.id, game_name: game.name })
      .then((result) => { const message = actionMessage(result, ""); if (message) showToast(message); })
      .catch((error) => showToast(messageOf(error), true));
  }
});

async function start(): Promise<void> {
  // Capabilities of loaded plugins decide whether Install/Uninstall appears.
  try {
    const manifests: Manifest[] = (await HostService.GetPlugins()) ?? [];
    pluginManifests = manifests;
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
    state.ui = applyUISettings(await HostService.GetUISettings());
    applyThemeStylesheets(state.ui);
    syncThemeFrontend();
    const storedLanguage = state.ui.language ?? "";
    if (storedLanguage && storedLanguage !== language) {
      if (sessionStorage.getItem("playnux:language-synced") !== storedLanguage) {
        localStorage.setItem("playnux:language", storedLanguage);
        sessionStorage.setItem("playnux:language-synced", storedLanguage);
        location.reload();
        return;
      }
    }
    if (storedLanguage) void HostService.SetInterfaceLanguage(storedLanguage).catch(() => undefined);
    if (state.ui.view_mode === "grid" || state.ui.view_mode === "details") {
      setViewMode(state.ui.view_mode, false);
    }
  } catch {
    applyUISettings(state.ui);
    applyThemeStylesheets(state.ui);
    syncThemeFrontend();
  }
  await reloadAll(false);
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
    const community = byId("details-community");
    const previewPanels = [
      ["Activity", "Last session · Yesterday", "Played for 48 minutes"],
      ["Achievements", "8 / 26 unlocked", "Latest unlock · First steps"],
      ["News", "Community update", "Sample news item for the preview"],
      ["HowLongToBeat", "Main story · 12 h", "Main + extras · 18 h"],
    ];
    for (const [heading, summary, description] of previewPanels) {
      const panel = document.createElement("section");
      const title = document.createElement("h2");
      const primary = document.createElement("strong");
      const secondary = document.createElement("p");
      title.textContent = t(heading);
      primary.textContent = t(summary);
      secondary.textContent = t(description);
      panel.append(title, primary, secondary);
      community.append(panel);
    }
    community.hidden = false;
    switch (screen) {
      case "plugins": settingsDialog.open("catalog"); break;
      case "settings": settingsDialog.open("appearance"); break;
      case "installed": settingsDialog.open("installed"); break;
      case "downloads": settingsDialog.open("downloads"); break;
      case "library": settingsDialog.open("library"); break;
      case "properties": if (state.visibleGames[0]) properties.open(state.visibleGames[0], "general"); break;
      case "grid": setViewMode("grid", false); break;
      case "big-picture": await openBigPicture(); break;
      case "notifications": byId("notifications-open").click(); break;
    }
  }
  // The spotlight only finds real targets after the library loads.
  void setupOnboarding();
}

void start();
const openUpdates = setupUpdates(showToast);
byId("menu-updates").addEventListener("click", () => {
  const trigger = byId("system-menu-trigger");
  if (trigger.getAttribute("aria-expanded") === "true") trigger.click();
  openUpdates();
});
