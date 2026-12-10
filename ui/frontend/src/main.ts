import "./styles/index.css";
import { Events } from "@wailsio/runtime";
import * as HostService from "../bindings/github.com/playnux/ui/host/host.js";
import type { Game } from "../bindings/github.com/playnux/core/models/models.js";
import type { Manifest } from "../bindings/github.com/playnux/core/pluginapi/models.js";
import "./components/game-card";
import { byId } from "./components/ui";
import {
  applyThemeStylesheets,
  applyUISettings,
  setThemes,
  themeFrontendURL,
  type ThemeInfo,
} from "./theme/appearance";
import { createThemeFrontend } from "./theme/frontend";
import { createBigPicture } from "./library/big-picture";
import { setupSettings } from "./system/settings";
import { installDeepSleep } from "./system/deep-sleep";
import { setupGameProperties } from "./system/game-properties";
import { setupNotifications } from "./system/notifications";
import { replayOnboarding, setupOnboarding } from "./system/onboarding";
import { configureDetailsSidebar, configureGridCards } from "./library/library-layout";
import { createManualAdd } from "./library/manual-add";
import { messageOf, showToast } from "./shared/feedback";
import { language, translateStatic, t } from "./i18n";
import { setupUpdates } from "./system/updates";
import { configureRuntime } from "./app/runtime";
import { pluginCapabilities, pluginSupports, state, themeCapabilities, themeOperation } from "./app/state";
import {
  bigPictureButton,
  bigPictureRoot,
  bigPictureTransition,
  detailsPlay,
  detailsUninstall,
  detailsView,
  drawer,
  drawerPlay,
  drawerUninstall,
  empty,
  emptyAction,
  filterButtons,
  gameGrid,
  gridZoom,
  searchInput,
  sidebarToggle,
  skeleton,
  sourceFilter,
  viewModeButtons,
} from "./app/elements";
import {
  closeDrawer,
  loadGames,
  openDrawer,
  refreshBackgroundTrailers,
  reloadAll,
  renderDetails,
  renderDrawer,
  renderGrid,
  renderLibrary,
  renderView,
  selectDetails,
  setViewMode,
  updateCounts,
  updateFilterButtons,
  updateSectionTitle,
} from "./library/screen";
import { installGame, launchGame, uninstallGame } from "./library/lifecycle";

document.documentElement.lang = language;
translateStatic(document.body);

// Notifications own their own dialog and list; the library only records errors.
const recordGameError = setupNotifications(
  byId<HTMLDialogElement>("notifications-dialog"),
  byId<HTMLButtonElement>("notifications-open"),
  byId("notifications-count"),
  byId("notifications-list"),
  byId<HTMLButtonElement>("notifications-clear"),
  byId<HTMLButtonElement>("notifications-close"),
);

let bigPictureCoverUsers = 0;
let openingBigPicture = false;

function bigPictureMotionEnabled(): boolean {
  return state.ui.transitions && !window.matchMedia("(prefers-reduced-motion: reduce)").matches;
}

// showBigPictureCover resolves after the fade-in, not when the class changes.
// The fullscreen call and the theme swap then happen behind an opaque layer.
function showBigPictureCover(): Promise<void> {
  bigPictureCoverUsers++;
  if (!bigPictureMotionEnabled()) return Promise.resolve();
  bigPictureTransition.classList.add("is-visible");
  return new Promise((resolve) => {
    window.setTimeout(resolve, 180);
  });
}

function hideBigPictureCover(): void {
  bigPictureCoverUsers = Math.max(0, bigPictureCoverUsers - 1);
  if (bigPictureCoverUsers === 0) bigPictureTransition.classList.remove("is-visible");
}

const bigPicture = createBigPicture({
  root: bigPictureRoot,
  nativeFullscreen: import.meta.env.MODE !== "dev-view",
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
  launch: (game) => launchGame(game, bigPicture.isOpen() ? "big" : "details"),
  install: installGame,
  uninstall: uninstallGame,
  favorite: async (game, favorite) => {
    const updated = await HostService.SetGameFavorite(game.id, favorite);
    if (updated) applyUpdatedGame(updated);
  },
  properties: (game) => properties.open(game, "general"),
  plugins: (gameID) => HostService.GetGameCompatibility(gameID),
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
});

function syncThemeFrontend(): void {
  const big = bigPicture.isOpen();
  document.documentElement.style.setProperty("--ui-app-scale", big ? "1" : "1.2");
  const entry = themeFrontendURL(state.ui, big);
  themeFrontend.show(entry, big ? "big-picture" : "library");
  const nativeShell = document.querySelector<HTMLElement>(".shell");
  if (nativeShell) nativeShell.inert = Boolean(entry);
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
    await showBigPictureCover();
    await bigPicture.open(state.visibleGames, state.detailsGame?.id || "");
    await themeFrontend.whenReady();
    await new Promise<void>((resolve) => requestAnimationFrame(() => requestAnimationFrame(() => resolve())));
    refreshBackgroundTrailers();
  } catch (error) {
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
  const sort = byId<HTMLSelectElement>("grid-sort");
  const storedSort = localStorage.getItem("playnux:grid-sort");
  if (storedSort && Array.from(sort.options).some((option) => option.value === storedSort)) sort.value = storedSort;
  sort.addEventListener("change", () => {
    localStorage.setItem("playnux:grid-sort", sort.value);
    state.gridDirty = true;
    renderGrid();
  });
  document.querySelectorAll<HTMLElement>("[data-close-drawer]").forEach((control) => {
    control.addEventListener("click", closeDrawer);
  });

  detailsPlay.addEventListener("click", () => {
    if (!state.detailsGame) return;
    if (state.detailsGame.is_installed) void launchGame(state.detailsGame, "details");
    else void installGame(state.detailsGame);
  });
  detailsUninstall.addEventListener("click", () => {
    if (state.detailsGame) void uninstallGame(state.detailsGame);
  });

  drawerPlay.addEventListener("click", () => {
    if (!state.selectedGame) return;
    if (state.selectedGame.is_installed) void launchGame(state.selectedGame, "drawer");
    else void installGame(state.selectedGame);
  });
  drawerUninstall.addEventListener("click", () => {
    if (state.selectedGame) void uninstallGame(state.selectedGame);
  });
  document.addEventListener("visibilitychange", refreshBackgroundTrailers);
  document.addEventListener("playnux:media-visibility", refreshBackgroundTrailers);

  bigPictureButton.addEventListener("click", openBigPicture);

  for (const button of viewModeButtons) {
    button.addEventListener("click", () => {
      setViewMode(button.dataset.viewMode === "grid" ? "grid" : "details");
    });
  }

  const applyZoom = (): void => {
    document.documentElement.style.setProperty("--card-min", `${gridZoom.value}px`);
    localStorage.setItem("playnux:zoom", gridZoom.value);
  };
  const storedZoom = localStorage.getItem("playnux:zoom");
  if (storedZoom) {
    gridZoom.value = storedZoom;
  }
  applyZoom();
  gridZoom.addEventListener("input", applyZoom);

  // System Menu Dropdown
  const systemMenuTrigger = byId<HTMLButtonElement>("system-menu-trigger");
  const systemMenuPopover = byId<HTMLElement>("system-menu-popover");

  const toggleSystemMenu = (open?: boolean) => {
    const isExpanded = systemMenuTrigger.getAttribute("aria-expanded") === "true";
    const next = typeof open === "boolean" ? open : !isExpanded;
    systemMenuTrigger.setAttribute("aria-expanded", String(next));
    systemMenuPopover.hidden = !next;
  };

  systemMenuTrigger.addEventListener("click", (e) => {
    e.stopPropagation();
    toggleSystemMenu();
  });

  document.addEventListener("click", (e) => {
    if (!systemMenuTrigger.contains(e.target as Node) && !systemMenuPopover.contains(e.target as Node)) {
      toggleSystemMenu(false);
    }
  });

  byId("menu-add-game").addEventListener("click", () => {
    toggleSystemMenu(false);
    manualAdd.open();
  });
  byId("menu-scan-local").addEventListener("click", () => {
    toggleSystemMenu(false);
    settingsDialog.open("stores", "linux");
  });
  byId("menu-scan-roms").addEventListener("click", () => {
    toggleSystemMenu(false);
    settingsDialog.open("stores", "emulation");
  });
  byId("menu-metadata").addEventListener("click", () => {
    toggleSystemMenu(false);
    settingsDialog.openMetadata();
  });
  byId("menu-plugins").addEventListener("click", () => {
    toggleSystemMenu(false);
    // Stores and metadata are plugins too, so one tab holds them all.
    settingsDialog.open("plugins");
  });
  byId("menu-settings").addEventListener("click", () => {
    toggleSystemMenu(false);
    settingsDialog.open("appearance");
  });
  byId("menu-big-picture").addEventListener("click", () => {
    toggleSystemMenu(false);
    openBigPicture();
  });

  manualAdd.setup();

  byId("empty-source").addEventListener("click", () => settingsDialog.open("stores", "linux"));
  byId("empty-plugins").addEventListener("click", () => settingsDialog.open("catalog"));
  emptyAction.addEventListener("click", () => {
    switch (state.emptyMode) {
      case "clear":
        searchInput.value = "";
        state.searchQuery = "";
        updateSectionTitle();
        void loadGames(state.activeFilter, "");
        break;
      case "all":
        state.activeFilter = "all";
        sourceFilter.value = "";
        updateFilterButtons();
        updateSectionTitle();
        void loadGames("all", "");
        break;
      case "manual":
        manualAdd.open();
        break;
      default:
        void reloadAll(true);
    }
  });

  searchInput.addEventListener("input", () => {
    state.searchQuery = searchInput.value;
    updateSectionTitle();
    window.clearTimeout(state.searchTimer);
    state.searchTimer = window.setTimeout(() => {
      void loadGames(state.activeFilter, state.searchQuery);
    }, 180);
  });

  for (const button of filterButtons) {
    button.addEventListener("click", () => {
      state.activeFilter = button.dataset.filter || "all";
      state.searchQuery = "";
      searchInput.value = "";
      window.clearTimeout(state.searchTimer);
      updateFilterButtons();
      updateSectionTitle();
      void loadGames(state.activeFilter, "");
    });
  }

  sourceFilter.addEventListener("change", () => {
    window.clearTimeout(state.searchTimer);
    void loadGames(state.activeFilter, state.searchQuery);
  });

  gameGrid.addEventListener("playnux:open", (event) => {
    const game = (event as CustomEvent<Game>).detail;
    if (game) {
      void openDrawer(game);
    }
  });

  gameGrid.addEventListener("playnux:play", (event) => {
    const game = (event as CustomEvent<Game>).detail;
    if (game) {
      void launchGame(game, "drawer");
    }
  });

  document.addEventListener("keydown", (event) => {
    if (bigPicture.isOpen()) {
      return;
    }
    if (event.key === "Escape") {
      if (drawer.classList.contains("is-open")) {
        closeDrawer();
        return;
      }
      if (state.searchQuery) {
        searchInput.value = "";
        state.searchQuery = "";
        updateSectionTitle();
        void loadGames(state.activeFilter, "");
      }
      return;
    }

    if (event.key === "/") {
      const target = event.target;
      const typing =
        target instanceof HTMLElement &&
        (target.tagName === "INPUT" || target.tagName === "TEXTAREA" || target.isContentEditable);
      if (!typing) {
        event.preventDefault();
        searchInput.focus();
      }
    }
  });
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
byId("drawer-launch-options").addEventListener("click", () => {
  if (state.selectedGame) properties.open(state.selectedGame, "general");
});

Events.On("gameplay:launch-error", (event) => {
  const result = event.data as { game?: string; message?: string } | null;
  if (!result?.game || !result.message) return;
  recordGameError(result.game, t("Game process"), result.message);
  showToast(t("{0} failed. See Notifications.", result.game), true);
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
    case "metadata": properties.open(game, "general"); break;
    case "cover": properties.open(game, "artwork"); break;
    case "icon": properties.open(game, "artwork"); break;
    case "launch": properties.open(game, "launch"); break;
  }
});

async function start(): Promise<void> {
  // Capabilities of loaded plugins decide whether Install/Uninstall appears.
  try {
    const manifests: Manifest[] = (await HostService.GetPlugins()) ?? [];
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
