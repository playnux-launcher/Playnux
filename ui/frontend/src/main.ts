import "./styles/index.css";
import { Events } from "@wailsio/runtime";
import * as HostService from "../bindings/github.com/playnux/ui/host/host.js";
import type { Game } from "../bindings/github.com/playnux/core/models/models.js";
import type { LocalApp, StoreInfo } from "../bindings/github.com/playnux/core/app/models.js";
import type { Manifest } from "../bindings/github.com/playnux/core/pluginapi/models.js";
import "./components/game-card";
import type { PlaynuxGameCardElement } from "./components/game-card";
import { byId } from "./components/ui";
import {
  applyThemeStylesheets,
  applyUISettings,
  DEFAULT_UI_SETTINGS,
  setThemes,
  type ThemeInfo,
  type UISettingsLike,
} from "./theme/appearance";
import { createBigPicture } from "./library/big-picture";
import { renderCompatibility } from "./library/compatibility";
import { setupSettings } from "./system/settings";
import { installDeepSleep } from "./system/deep-sleep";
import {
  canLaunch,
  formatPlaytime,
  formatSize,
  initials,
  launchBlockReason,
  sourceLabel,
} from "./shared/format";
import { setupGameProperties } from "./system/game-properties";
import { renderGameInformation } from "./library/game-information";
import { backgroundTrailer } from "./library/media";
import { sampleBackdrop, setArtworkImage } from "./shared/artwork-images";
import { setupNotifications } from "./system/notifications";
import { replayOnboarding, setupOnboarding } from "./system/onboarding";
import { configureDetailsSidebar, configureGridCards } from "./library/library-layout";
import { language, translateStatic, t } from "./i18n";
import { setupUpdates } from "./system/updates";

document.documentElement.lang = language;
translateStatic(document.body);

const FILTER_TITLES: Record<string, string> = {
  all: t("All games"),
  installed: t("Installed"),
  favorites: t("Favorites"),
  recent: t("Recent"),
};

type ViewMode = "details" | "grid";
type EmptyMode = "refresh" | "clear" | "all" | "manual";

const recordGameError = setupNotifications(
  byId<HTMLDialogElement>("notifications-dialog"),
  byId<HTMLButtonElement>("notifications-open"),
  byId("notifications-count"),
  byId("notifications-list"),
  byId<HTMLButtonElement>("notifications-clear"),
  byId<HTMLButtonElement>("notifications-close"),
);

const searchInput = byId<HTMLInputElement>("search");
const bigPictureButton = byId<HTMLButtonElement>("big-picture-open");
const viewModeButtons = Array.from(document.querySelectorAll<HTMLButtonElement>(".view-mode"));

const detailsView = byId<HTMLElement>("details-view");
const sidebarToggle = byId<HTMLButtonElement>("details-sidebar-toggle");
const gridView = byId<HTMLElement>("grid-view");
const detailsList = byId<HTMLElement>("details-list");
const detailsCount = byId<HTMLElement>("details-count");
const detailsHero = byId<HTMLElement>("details-hero");
const detailsPlaceholder = byId<HTMLElement>("details-placeholder");
const detailsBody = byId<HTMLElement>("details-body");
const detailsBg = byId<HTMLImageElement>("details-bg");
const detailsLogo = byId<HTMLImageElement>("details-logo");
const detailsTitle = byId<HTMLElement>("details-title");
const detailsPlay = byId<HTMLButtonElement>("details-play");
const detailsUninstall = byId<HTMLButtonElement>("details-uninstall");
const detailsTrailer = backgroundTrailer(byId("details-hero-video"), byId<HTMLButtonElement>("details-trailer-sound"));
const detailsDescription = byId<HTMLElement>("details-description");
const detailsFacts = byId<HTMLElement>("details-facts");
const detailsCompatibility = byId<HTMLElement>("details-compatibility");

const gameGrid = byId<HTMLElement>("game-grid");
const empty = byId<HTMLElement>("empty");
const emptyTitle = byId<HTMLElement>("empty-title");
const emptyText = byId<HTMLElement>("empty-text");
const emptyAction = byId<HTMLButtonElement>("empty-action");
const skeleton = byId<HTMLElement>("skeleton");
const sourceFilter = byId<HTMLSelectElement>("source-filter");
const sectionTitle = byId<HTMLElement>("section-title");
const gameCount = byId<HTMLElement>("game-count");
const gridZoom = byId<HTMLInputElement>("grid-zoom");

const drawer = byId<HTMLElement>("drawer");
const drawerClose = document.querySelector<HTMLButtonElement>(".drawer-close");
const drawerCover = byId<HTMLImageElement>("drawer-cover");
const drawerInitial = byId<HTMLElement>("drawer-initial");
const drawerSource = byId<HTMLElement>("drawer-source");
const drawerTitle = byId<HTMLElement>("drawer-title");
const drawerPlay = byId<HTMLButtonElement>("drawer-play");
const drawerUninstall = byId<HTMLButtonElement>("drawer-uninstall");
const drawerInstalled = byId<HTMLElement>("drawer-installed");
const drawerDescription = byId<HTMLElement>("drawer-description");
const drawerFacts = byId<HTMLElement>("drawer-facts");
const drawerTrailer = backgroundTrailer(byId("drawer-trailer-background"), byId<HTMLButtonElement>("drawer-trailer-sound"));
const drawerCompatibility = byId<HTMLElement>("drawer-compatibility");


const manualDialog = byId<HTMLDialogElement>("manual-dialog");
const manualForm = byId<HTMLFormElement>("manual-form");
const manualPath = byId<HTMLInputElement>("manual-path");
const manualName = byId<HTMLInputElement>("manual-name");
const manualPick = byId<HTMLButtonElement>("manual-pick");
const manualCancel = byId<HTMLButtonElement>("manual-cancel");
const manualSubmit = byId<HTMLButtonElement>("manual-submit");
const manualScanFolder = byId<HTMLButtonElement>("manual-scan-folder");
const manualError = byId<HTMLElement>("manual-error");

const appsSearch = byId<HTMLInputElement>("apps-search");
const appsRefresh = byId<HTMLButtonElement>("apps-refresh");
const appsList = byId<HTMLElement>("apps-list");
const appsAdd = byId<HTMLButtonElement>("apps-add");

const bigPictureRoot = byId<HTMLElement>("big-picture");
const filterButtons = Array.from(document.querySelectorAll<HTMLButtonElement>(".top-filter-btn"));
const toast = byId<HTMLElement>("toast");

let allGames: Game[] = [];
let visibleGames: Game[] = [];
let stores: StoreInfo[] = [];
let activeFilter = "all";
let searchQuery = "";
let selectedGame: Game | null = null;
let detailsGame: Game | null = null;
let emptyMode: EmptyMode = "refresh";
let libraryLoading = true;
let launching = false;
let installing = false;
let uninstallingGameID = "";
const pluginCapabilities = new Map<string, Set<string>>();

// Capabilities come from the plugin manifest; the UI only shows Install and
// Uninstall when the provider declared that it runs those commands.
function pluginSupports(game: Game, capability: "install" | "uninstall"): boolean {
  return pluginCapabilities.get(game.plugin_id)?.has(capability) ?? false;
}

function setUninstallButton(control: HTMLButtonElement, game: Game | null): void {
  control.hidden = !game || !game.is_installed || !pluginSupports(game, "uninstall");
  control.disabled = launching || installing;
  control.textContent = game && uninstallingGameID === game.id ? t("Uninstalling…") : t("Uninstall");
}
let manualBusy = false;
let localApps: LocalApp[] = [];
let selectedApps = new Set<string>();
let appsLoading = false;
let loadSequence = 0;
let searchTimer = 0;
let toastTimer = 0;
let gridDirty = true;
let lastFocused: HTMLElement | null = null;

function readViewMode(): ViewMode {
  const stored = localStorage.getItem("playnux:view");
  return stored === "grid" ? "grid" : "details";
}

let viewMode: ViewMode = readViewMode();
let uiSettings: UISettingsLike = { ...DEFAULT_UI_SETTINGS, view_mode: viewMode };

const bigPicture = createBigPicture({
  root: bigPictureRoot,
  nativeFullscreen: import.meta.env.MODE !== "dev-view",
  trailersEnabled: () => uiSettings.big_picture_trailer,
  onExit: refreshBackgroundTrailers,
  onError: (error) => showToast(t("Could not restore the window. {0}", messageOf(error)), true),
  onLaunch: (game) => {
    void launchGame(game, "big");
  },
});

function cleanGames(games: (Game | null)[] | null | undefined): Game[] {
  return (games || []).filter((game): game is Game => game !== null && typeof game === "object");
}

function remoteImage(value: string | null | undefined): string {
  const source = (value || "").trim();
  return /^(https?:|data:|blob:|\/artwork\/)/i.test(source) ? source : "";
}

function messageOf(error: unknown): string {
  let message = "";
  if (typeof error === "string") {
    message = error;
  } else if (error instanceof Error) {
    message = error.message;
  } else if (error && typeof error === "object" && "message" in error) {
    message = String((error as { message: unknown }).message);
  }
  const cleaned = message.replace(/^(RuntimeError|Error):\s*/i, "").trim();
  return cleaned || t("Could not complete the operation.");
}

function showToast(message: string, isError = false): void {
  toast.textContent = message;
  toast.classList.toggle("is-error", isError);
  toast.classList.add("is-visible");
  window.clearTimeout(toastTimer);
  toastTimer = window.setTimeout(() => {
    toast.classList.remove("is-visible");
  }, isError ? 7000 : 4200);
}

// ── Biblioteca ──────────────────────────────────────────────────────────────

function updateCounts(): void {
  const counts: Record<string, number> = {
    all: allGames.length,
    installed: 0,
    favorites: 0,
    recent: 0,
  };
  for (const game of allGames) {
    if (game.is_installed) {
      counts.installed++;
    }
    if (game.favorite) {
      counts.favorites++;
    }
    if (game.last_activity) {
      counts.recent++;
    }
  }
  document.querySelectorAll<HTMLElement>("[data-count]").forEach((item) => {
    const key = item.dataset.count || "";
    item.textContent = String(counts[key] || 0);
  });
}

function updateSectionTitle(): void {
  const title = searchQuery.trim() ? t("Search results") : FILTER_TITLES[activeFilter] || t("Library");
  const origin = sourceFilter.value ? sourceFilter.selectedOptions[0]?.label : "";
  sectionTitle.textContent = origin ? `${title} · ${origin}` : title;
}

function updateFilterButtons(): void {
  for (const button of filterButtons) {
    const active = (button.dataset.filter || "all") === activeFilter;
    button.classList.toggle("is-active", active);
    button.setAttribute("aria-pressed", String(active));
  }
}

function updateEmpty(games: Game[]): void {
  const inDetails = viewMode === "details";
  const placeholderCopy = byId("details-placeholder-copy");
  const show = !libraryLoading && games.length === 0;
  if (inDetails) {
    if (empty.parentElement !== detailsPlaceholder) detailsPlaceholder.append(empty);
    placeholderCopy.hidden = show;
  } else if (empty.parentElement !== gridView) {
    gridView.insertBefore(empty, skeleton);
  }
  byId("empty-start-actions").hidden = true;
  if (!show) {
    empty.hidden = true;
    return;
  }
  empty.hidden = false;
  if (searchQuery.trim()) {
    emptyMode = "clear";
    emptyTitle.textContent = t("Nothing found");
    emptyText.textContent = t("No game matches “{0}”. Try another search.", searchQuery.trim());
    emptyAction.textContent = t("Clear search");
    return;
  }
  if (activeFilter !== "all" || sourceFilter.value) {
    emptyMode = "all";
    emptyTitle.textContent = t("No games in this category");
    emptyText.textContent = t("No games match this filter. View the entire library or add a game.");
    emptyAction.textContent = t("View all games");
    return;
  }
  emptyMode = "manual";
  emptyTitle.textContent = t("Your library starts here");
  emptyText.textContent = t("Add a game or connect a source to bring your libraries together.");
  emptyAction.textContent = t("Add game");
  byId("empty-start-actions").hidden = false;
}

function setLoading(value: boolean): void {
  libraryLoading = value;
  gameGrid.setAttribute("aria-busy", String(value));
  skeleton.style.display = value && viewMode === "grid" && visibleGames.length === 0 ? "grid" : "none";
  updateEmpty(visibleGames);
}

function renderView(): void {
  const isDetails = viewMode === "details";
  sidebarToggle.hidden = !isDetails;
  detailsView.hidden = !isDetails;
  gridView.hidden = isDetails;
  for (const button of viewModeButtons) {
    const active = (button.dataset.viewMode || "details") === viewMode;
    button.classList.toggle("is-active", active);
    button.setAttribute("aria-pressed", String(active));
  }
  if (!isDetails) detailsTrailer.stop();
  if (!isDetails && gridDirty) {
    renderGrid();
  }
  updateEmpty(visibleGames);
  if (isDetails) {
    renderDetailsList();
    renderDetails();
  }
}

const gridCards = new Map<string, PlaynuxGameCardElement>();

function renderGrid(): void {
  if (!gridDirty) return;
  const next = new Set(visibleGames.map((game) => game.id));
  for (const [id, card] of gridCards) {
    if (!next.has(id)) {
      card.remove();
      gridCards.delete(id);
    }
  }
  let anchor = gameGrid.firstElementChild;
  for (const game of visibleGames) {
    let card = gridCards.get(game.id);
    if (!card) {
      card = document.createElement("playnux-game-card") as PlaynuxGameCardElement;
      card.classList.toggle("is-selected", game.id === selectedGridId);
      gridCards.set(game.id, card);
    }
    if (card.game !== game) card.game = game;
    if (card !== anchor) gameGrid.insertBefore(card, anchor);
    anchor = card.nextElementSibling;
  }
  gameGrid.hidden = visibleGames.length === 0;
  gameCount.textContent = visibleGames.length === 1 ? t("1 game") : t("{0} games", visibleGames.length);
  gridDirty = false;
}

let selectedGridId = "";
function selectGridCard(id: string): void {
  gridCards.get(selectedGridId)?.classList.remove("is-selected");
  selectedGridId = id;
  gridCards.get(selectedGridId)?.classList.add("is-selected");
}

function renderDetailsList(): void {
  if (viewMode !== "details") return;
  detailsCount.textContent = visibleGames.length === 1 ? "1" : String(visibleGames.length);
  if (visibleGames.length === 0) {
    const message = document.createElement("p");
    message.className = "details-list-empty";
    message.textContent = t("No games to display.");
    detailsList.replaceChildren(message);
    return;
  }

  const nodes: HTMLElement[] = [];
  for (const game of visibleGames) {
    const button = document.createElement("button");
    button.type = "button";
    button.className = "details-row";
    button.dataset.gameId = game.id;
    button.style.setProperty("--custom-contextmenu-data", game.id);
    button.classList.toggle("is-selected", detailsGame?.id === game.id);
    button.classList.toggle("is-uninstalled", !game.is_installed);
    button.setAttribute("aria-label", t("View {0}", game.name));

    const thumb = document.createElement("span");
    thumb.className = "details-row-thumb";
    const imageSource = remoteImage(game.icon);
    if (imageSource) {
      const image = document.createElement("img");
      image.alt = "";
      image.loading = "lazy";
      setArtworkImage(image, imageSource, "icon");
      image.addEventListener("error", () => {
        image.remove();
        thumb.textContent = initials(game.name);
      });
      thumb.append(image);
    } else {
      thumb.textContent = initials(game.name);
    }

    const copy = document.createElement("span");
    copy.className = "details-row-copy";
    const name = document.createElement("strong");
    name.textContent = game.name;
    const meta = document.createElement("span");
    meta.textContent = [sourceLabel(game), formatPlaytime(game.playtime)].filter(Boolean).join(" · ");
    copy.append(name, meta);

    const pip = document.createElement("span");
    pip.className = "details-row-pip";
    pip.hidden = !game.is_installed;
    pip.title = t("Installed");

    button.append(thumb, copy, pip);
    button.addEventListener("click", () => {
      void selectDetails(game);
    });
    nodes.push(button);
  }
  detailsList.replaceChildren(...nodes);
}

function ensureDetailsSelection(): void {
  const updated = visibleGames.find((game) => game.id === detailsGame?.id);
  if (updated) {
    detailsGame = updated;
    renderDetails();
    renderDetailsList();
    return;
  }
  detailsGame = visibleGames[0] || null;
  if (detailsGame) {
    void selectDetails(detailsGame);
  } else {
    renderDetails();
    renderDetailsList();
  }
}

function renderLibrary(): void {
  updateSectionTitle();
  updateCounts();
  gridDirty = true;
  if (viewMode === "grid") {
    renderGrid();
  }
  ensureDetailsSelection();
  const updatedDrawer = allGames.find((game) => game.id === selectedGame?.id);
  if (updatedDrawer) {
    selectedGame = updatedDrawer;
    renderDrawer(updatedDrawer);
  }
  renderView();
  if (bigPicture.isOpen()) {
    bigPicture.setGames(visibleGames);
  }
}

async function loadGames(filter: string, query: string): Promise<void> {
  const sequence = ++loadSequence;
  setLoading(true);
  try {
    const trimmed = query.trim();
    const result = trimmed
      ? await HostService.SearchGames(trimmed)
      : await HostService.GetGames(filter);
    if (sequence !== loadSequence) {
      return;
    }
    const games = cleanGames(result);
    if (!trimmed && filter === "all") {
      allGames = games;
      renderOrigins();
    }
    visibleGames = filterByOrigin(trimmed ? filterSearchResults(games, filter) : games);
    renderLibrary();
  } catch (error) {
    if (sequence === loadSequence) {
      visibleGames = [];
      renderLibrary();
      showToast(messageOf(error), true);
    }
  } finally {
    if (sequence === loadSequence) {
      setLoading(false);
    }
  }
}

async function reloadAll(notify: boolean, discoverNew = false): Promise<void> {
  const known = discoverNew ? new Set(allGames.map((game) => game.id)) : null;
  const sequence = ++loadSequence;
  setLoading(true);
  try {
    const [all, storeState] = await Promise.all([
      HostService.GetGames("all"),
      HostService.GetStores(),
    ]);
    if (sequence !== loadSequence) {
      return;
    }
    allGames = cleanGames(all);
    stores = storeState || [];
    settingsDialog.refreshStores();
    renderOrigins();

    const query = searchQuery.trim();
    const result = query ? filterSearchResults(cleanGames(await HostService.SearchGames(query)), activeFilter)
      : activeFilter !== "all" ? cleanGames(await HostService.GetGames(activeFilter)) : allGames;
    if (sequence !== loadSequence) {
      return;
    }
    visibleGames = filterByOrigin(result);
    renderLibrary();
    if (known) {
      settingsDialog.downloadNew(allGames.filter((game) => !known.has(game.id)).map((game) => game.id));
    }
    if (notify) {
      showToast(t("Library updated with {0} games.", allGames.length));
    }
  } catch (error) {
    if (sequence === loadSequence) {
      showToast(messageOf(error), true);
    }
  } finally {
    if (sequence === loadSequence) {
      setLoading(false);
    }
  }
}

function renderOrigins(): void {
  const selected = sourceFilter.value;
  const origins = new Map<string, string>();
  for (const game of allGames) {
    const id = game.plugin_id;
    if (id && !origins.has(id)) {
      origins.set(id, stores.find((store) => store.id === id)?.name || sourceLabel(game));
    }
  }
  const entries = Array.from(origins).sort((a, b) => a[1].localeCompare(b[1], language));
  sourceFilter.replaceChildren(new Option(t("All sources"), ""), ...entries.map(([id, label]) => new Option(label, id)));
  sourceFilter.value = origins.has(selected) ? selected : "";
}

function filterByOrigin(games: Game[]): Game[] {
  const id = sourceFilter.value;
  return id ? games.filter((game) => game.plugin_id === id) : games;
}

function filterSearchResults(games: Game[], filter: string): Game[] {
  switch (filter) {
    case "installed": return games.filter((game) => game.is_installed);
    case "favorites": return games.filter((game) => game.favorite);
    case "recent": return games.filter((game) => game.last_activity);
    default: return games;
  }
}

// ── Detalhes estilo Steam ────────────────────────────────────────────────────

async function selectDetails(game: Game, fetch = true): Promise<void> {
  detailsGame = game;
  renderDetails();
  renderDetailsList();
  if (!fetch || viewMode !== "details") {
    return;
  }
  try {
    const full = await HostService.GetGame(game.id);
    if (full && detailsGame?.id === game.id) {
      detailsGame = full;
      renderDetails();
      renderDetailsList();
    }
  } catch {
    // The summary already has enough for the panel.
  }
}

function refreshBackgroundTrailers(): void {
  const enabled = uiSettings.background_trailer && !launching && !bigPicture.isOpen();
  const drawerOpen = drawer.classList.contains("is-open");
  detailsTrailer.set(detailsGame, enabled && viewMode === "details" && !drawerOpen);
  drawerTrailer.set(selectedGame, enabled && drawerOpen);
}

function renderDetails(): void {
  if (viewMode !== "details") return;
  const game = detailsGame;
  if (!game) {
    detailsHero.classList.add("is-empty");
    detailsPlaceholder.hidden = false;
    detailsBody.hidden = true;
    detailsBg.removeAttribute("src");
    detailsTrailer.stop();
    renderCompatibility(detailsCompatibility, null, detailsDescription);
    return;
  }

  detailsHero.classList.remove("is-empty");
  detailsPlaceholder.hidden = true;
  detailsBody.hidden = false;

  const backdrop = game.background_image || game.cover_image || "";
  if (!backdrop) delete detailsCompatibility.dataset.backdrop;
  detailsBg.onload = () => sampleBackdrop(detailsBg, detailsCompatibility);
  setArtworkImage(detailsBg, backdrop, "banner");
  detailsBg.alt = "";
  detailsTitle.textContent = game.name;
  detailsLogo.onerror = () => {
    detailsLogo.hidden = true;
    detailsTitle.hidden = false;
  };
  if (game.logo_image) {
    setArtworkImage(detailsLogo, game.logo_image, "logo");
    detailsLogo.alt = game.name;
    detailsLogo.hidden = false;
    detailsTitle.hidden = true;
  } else {
    detailsLogo.removeAttribute("src");
    detailsLogo.hidden = true;
    detailsTitle.hidden = false;
  }

  const launchable = canLaunch(game);
  detailsPlay.disabled = launching || installing;
  if (!game.is_installed) {
    detailsPlay.textContent = installing ? t("INSTALLING…") : t("INSTALL");
    detailsPlay.title = pluginSupports(game, "install")
      ? t("Install {0}", game.name)
      : t("Install {0} through its client or add an executable", game.name);
    detailsPlay.classList.add("is-install");
    detailsPlay.classList.toggle("is-disabled", !pluginSupports(game, "install"));
  } else {
    detailsPlay.textContent = launching ? t("STARTING…") : launchable ? t("▶ PLAY") : t("UNAVAILABLE");
    detailsPlay.title = launchable ? t("Play {0}", game.name) : launchBlockReason(game);
    detailsPlay.classList.remove("is-install");
    detailsPlay.classList.toggle("is-disabled", !launchable);
  }
  setUninstallButton(detailsUninstall, game);

  renderGameInformation(game, detailsDescription, detailsFacts, byId("details-tags"));

  refreshBackgroundTrailers();

  renderCompatibility(detailsCompatibility, game, detailsDescription);

  // Restart the subtle hero fade when switching games without rebuilding the
  // whole panel (keeps scrolling and focus stable).
  detailsBody.classList.remove("is-entering");
  void detailsBody.offsetWidth;
  detailsBody.classList.add("is-entering");
}





// ── Drawer (grade) ───────────────────────────────────────────────────────────

function setDrawerPlayButton(game: Game): void {
  const launchable = canLaunch(game);
  drawerPlay.disabled = launching || installing;
  setUninstallButton(drawerUninstall, game);
  if (!game.is_installed) {
    drawerPlay.textContent = installing ? t("Installing…") : t("Install");
    drawerPlay.title = pluginSupports(game, "install")
      ? t("Install {0}", game.name)
      : t("Install {0} through its client or add an executable", game.name);
    drawerPlay.classList.add("secondary");
    return;
  }
  drawerPlay.classList.toggle("secondary", !launchable);
  if (!launchable) {
    drawerPlay.textContent = t("Unavailable");
    drawerPlay.title = launchBlockReason(game);
    return;
  }
  drawerPlay.textContent = launching ? t("Launching…") : t("▶ Play");
  drawerPlay.title = t("Play {0}", game.name);
}

function renderDrawer(game: Game): void {
  drawerSource.textContent = sourceLabel(game);
  drawerTitle.textContent = game.name;
  drawerInitial.textContent = initials(game.name);

  drawerCover.alt = "";
  drawerCover.hidden = true;
  drawerCover.onload = () => {
    drawerCover.hidden = false;
    sampleBackdrop(drawerCover, drawerCompatibility);
  };
  drawerCover.onerror = () => {
    drawerCover.hidden = true;
  };
  const backdrop = game.background_image || game.cover_image;
  if (!backdrop) delete drawerCompatibility.dataset.backdrop;
  setArtworkImage(drawerCover, backdrop, "banner");
  if (drawerCover.complete && drawerCover.naturalWidth) drawerCover.hidden = false;

  const size = formatSize(game.install_size);

  if (!canLaunch(game)) {
    drawerInstalled.textContent = game.plugin_id === "xbox" ? t("Library only (Xbox)") : t("Emulator not found");
  } else if (game.is_installed) {
    drawerInstalled.textContent = size ? t("Installed · {0}", size) : t("Installed");
  } else {
    drawerInstalled.textContent = t("Not installed");
  }

  renderGameInformation(game, drawerDescription, drawerFacts, byId("drawer-tags"));

  refreshBackgroundTrailers();
  setDrawerPlayButton(game);
  renderCompatibility(drawerCompatibility, game, drawerDescription);
}

async function openDrawer(game: Game): Promise<void> {
  selectGridCard(game.id);
  lastFocused = document.activeElement instanceof HTMLElement ? document.activeElement : null;
  selectedGame = game;
  drawer.classList.add("is-open");
  drawer.setAttribute("aria-hidden", "false");
  renderDrawer(game);
  try {
    const full = await HostService.GetGame(game.id);
    if (full && selectedGame?.id === game.id) {
      selectedGame = full;
      renderDrawer(full);
    }
  } catch {
    // The summary already has enough to open the drawer.
  }
  if (!drawer.classList.contains("is-open")) {
    return;
  }
  if (drawerPlay.disabled && drawerClose) {
    drawerClose.focus({ preventScroll: true });
  } else {
    drawerPlay.focus({ preventScroll: true });
  }
}

function closeDrawer(): void {
  if (!drawer.classList.contains("is-open")) {
    return;
  }
  drawer.classList.remove("is-open");
  drawer.setAttribute("aria-hidden", "true");
  selectedGame = null;
  refreshBackgroundTrailers();
  if (lastFocused && lastFocused.isConnected) {
    lastFocused.focus({ preventScroll: true });
  }
  lastFocused = null;
}

async function installGame(game: Game): Promise<void> {
  if (installing || launching) return;
  if (!pluginSupports(game, "install")) {
    showToast(t("Install {0} through its client or add an executable", game.name), true);
    return;
  }
  installing = true;
  if (detailsGame?.id === game.id) renderDetails();
  if (selectedGame?.id === game.id) setDrawerPlayButton(game);
  try {
    await HostService.InstallGame(game.id);
    showToast(t("Installer for {0} finished. Sync the store to refresh the library.", game.name));
  } catch (error) {
    const message = messageOf(error);
    recordGameError(game.name, t("Install"), message);
    showToast(message, true);
  } finally {
    installing = false;
    if (detailsGame?.id === game.id) renderDetails();
    if (selectedGame?.id === game.id) setDrawerPlayButton(selectedGame);
  }
}

async function uninstallGame(game: Game): Promise<void> {
  if (installing || launching || uninstallingGameID) return;
  if (!window.confirm(t("Uninstall {0}? This runs the store's uninstall command.", game.name))) {
    return;
  }
  uninstallingGameID = game.id;
  if (detailsGame?.id === game.id) renderDetails();
  if (selectedGame?.id === game.id) setDrawerPlayButton(game);
  try {
    await HostService.UninstallGame(game.id);
    showToast(t("{0} uninstall command finished. Sync the store to refresh the library.", game.name));
  } catch (error) {
    const message = messageOf(error);
    recordGameError(game.name, t("Uninstall"), message);
    showToast(message, true);
  } finally {
    uninstallingGameID = "";
    if (detailsGame?.id === game.id) renderDetails();
    if (selectedGame?.id === game.id) setDrawerPlayButton(selectedGame);
  }
}

async function launchGame(game: Game, origin: "details" | "drawer" | "big" = "details"): Promise<void> {
  if (launching) {
    return;
  }
  if (!canLaunch(game)) {
    const message = launchBlockReason(game);
    recordGameError(game.name, t("Launch"), message);
    showToast(message, true);
    return;
  }

  launching = true;
  refreshBackgroundTrailers();
  if (detailsGame?.id === game.id) {
    renderDetails();
  }
  if (selectedGame?.id === game.id) {
    setDrawerPlayButton(game);
  }
  try {
    await HostService.LaunchGame(game.id);
    showToast(t("Launching {0}… Deep Sleep begins once the game opens.", game.name));
    if (origin === "drawer") {
      closeDrawer();
    }
    if (origin === "big") {
      bigPicture.close();
    }
  } catch (error) {
    const message = messageOf(error);
    recordGameError(game.name, t("Launch"), message);
    showToast(message, true);
  } finally {
    launching = false;
    refreshBackgroundTrailers();
    if (detailsGame?.id === game.id) {
      renderDetails();
    }
    if (selectedGame?.id === game.id) {
      setDrawerPlayButton(selectedGame);
    }
  }
}

// ── Manual / folders ────────────────────────────────────────────────────────

function setManualBusy(value: boolean): void {
  manualBusy = value;
  manualSubmit.disabled = value;
  manualPick.disabled = value;
  manualPath.disabled = value;
  manualName.disabled = value;
}

function manualErrorText(message: string): void {
  manualError.textContent = message;
  manualError.hidden = !message;
}

function suggestName(path: string): string {
  const base = path.split("/").filter(Boolean).pop() || path;
  return base.replace(/\.(sh|x86_64|x86|AppImage|exe)$/i, "").replace(/[_.]+/g, " ").trim();
}

function renderApps(): void {
  const query = appsSearch.value.trim().toLowerCase();
  const visible = localApps.filter((app) => !query || app.name.toLowerCase().includes(query));
  if (!visible.length) {
    const empty = document.createElement("p");
    empty.className = "apps-empty";
    empty.textContent = appsLoading ? t("Finding apps…") : t("No game apps found.");
    appsList.replaceChildren(empty);
    appsAdd.disabled = true;
    return;
  }
  const rows: HTMLElement[] = [];
  for (const app of visible) {
    const row = document.createElement("label");
    row.className = "app-row";
    const checkbox = document.createElement("input");
    checkbox.type = "checkbox";
    checkbox.checked = selectedApps.has(app.id);
    checkbox.disabled = app.added;
    checkbox.addEventListener("change", () => {
      if (checkbox.checked) selectedApps.add(app.id);
      else selectedApps.delete(app.id);
      appsAdd.disabled = selectedApps.size === 0;
    });
    const icon = document.createElement("span");
    icon.className = "app-icon";
    if (remoteImage(app.icon)) {
      const image = document.createElement("img");
      image.src = app.icon;
      image.alt = "";
      image.loading = "lazy";
      image.addEventListener("error", () => image.remove());
      icon.append(image);
    } else {
      icon.textContent = initials(app.name);
    }
    const copy = document.createElement("span");
    copy.className = "app-copy";
    const name = document.createElement("strong");
    name.textContent = app.name;
    const meta = document.createElement("span");
    meta.textContent = app.added ? t("{0} · Already in the library", app.source) : app.source;
    copy.append(name, meta);
    row.append(checkbox, icon, copy);
    rows.push(row);
  }
  appsList.replaceChildren(...rows);
  appsAdd.disabled = selectedApps.size === 0;
}

async function loadLocalApps(): Promise<void> {
  if (appsLoading) return;
  appsLoading = true;
  appsAdd.disabled = true;
  renderApps();
  try {
    localApps = (await HostService.LocalApps()) ?? [];
    for (const app of localApps) {
      if (app.added) selectedApps.delete(app.id);
    }
    appsRefresh.disabled = false;
  } catch (error) {
    localApps = [];
    manualErrorText(messageOf(error));
  } finally {
    appsLoading = false;
    renderApps();
  }
}

async function addSelectedApps(): Promise<void> {
  const ids = [...selectedApps];
  if (!ids.length || manualBusy) return;
  manualBusy = true;
  appsAdd.disabled = true;
  manualErrorText("");
  try {
    await HostService.AddLocalApps(ids);
    selectedApps.clear();
    await reloadAll(false, true);
    await loadLocalApps();
    manualDialog.close();
    if (settingsDialog.isOpen()) settingsDialog.close();
    showToast(t("{0} apps added to the library.", ids.length));
  } catch (error) {
    manualErrorText(messageOf(error));
  } finally {
    manualBusy = false;
    appsAdd.disabled = selectedApps.size === 0;
  }
}

function openManualDialog(): void {
  manualForm.reset();
  manualErrorText("");
  selectedApps = new Set();
  appsSearch.value = "";
  renderApps();
  if (!manualDialog.open) {
    manualDialog.showModal();
  }
  void loadLocalApps();
  manualPath.focus();
}

async function pickManualExecutable(): Promise<void> {
  try {
    const path = await HostService.PickGameExecutable();
    if (path) {
      manualPath.value = path;
      if (!manualName.value.trim()) {
        manualName.value = suggestName(path);
      }
    }
  } catch (error) {
    const message = messageOf(error);
    if (!/cancel/i.test(message)) {
      manualErrorText(message);
    }
  }
}

async function addManualGame(): Promise<void> {
  if (manualBusy) {
    return;
  }
  const path = manualPath.value.trim();
  if (!path) {
    manualErrorText(t("Choose or enter an executable path."));
    manualPath.focus();
    return;
  }
  setManualBusy(true);
  manualErrorText("");
  try {
    const game = await HostService.AddManualGame(path, manualName.value.trim());
    if (game) {
      manualDialog.close();
      await reloadAll(false, true);
      await selectDetails(game);
      showToast(t("{0} added to the library.", game.name));
    }
  } catch (error) {
    manualErrorText(messageOf(error));
  } finally {
    setManualBusy(false);
  }
}

// ── Eventos ─────────────────────────────────────────────────────────────────

function setViewMode(mode: ViewMode, persist = true): void {
  viewMode = mode;
  localStorage.setItem("playnux:view", mode);
  renderView();
  if (persist) {
    uiSettings = { ...uiSettings, view_mode: mode, language: uiSettings.language ?? language };
    void HostService.SaveUISettings(uiSettings).catch(() => undefined);
  }
}

function openBigPicture(): void {
  if (visibleGames.length === 0) {
    showToast(t("There are no games in this view to open in Big Picture."), true);
    return;
  }
  void bigPicture.open(visibleGames, detailsGame?.id || "").then(refreshBackgroundTrailers).catch((error) => {
    showToast(t("Could not enter full screen. {0}", messageOf(error)), true);
  });
}

function setupEventListeners(): void {
  configureDetailsSidebar(detailsView, sidebarToggle);
  configureGridCards(gameGrid);
  document.querySelectorAll<HTMLElement>("[data-close-drawer]").forEach((control) => {
    control.addEventListener("click", closeDrawer);
  });

  detailsPlay.addEventListener("click", () => {
    if (!detailsGame) return;
    if (detailsGame.is_installed) void launchGame(detailsGame, "details");
    else void installGame(detailsGame);
  });
  detailsUninstall.addEventListener("click", () => {
    if (detailsGame) void uninstallGame(detailsGame);
  });

  drawerPlay.addEventListener("click", () => {
    if (!selectedGame) return;
    if (selectedGame.is_installed) void launchGame(selectedGame, "drawer");
    else void installGame(selectedGame);
  });
  drawerUninstall.addEventListener("click", () => {
    if (selectedGame) void uninstallGame(selectedGame);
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
    openManualDialog();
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
  manualCancel.addEventListener("click", () => manualDialog.close());
  manualPick.addEventListener("click", () => void pickManualExecutable());
  appsRefresh.addEventListener("click", () => {
    appsRefresh.disabled = true;
    void loadLocalApps();
  });
  appsSearch.addEventListener("input", renderApps);
  appsAdd.addEventListener("click", () => void addSelectedApps());
  document.getElementById("apps-cancel")?.addEventListener("click", () => manualDialog.close());
  for (const tab of document.querySelectorAll<HTMLButtonElement>("[data-manual-tab]")) {
    tab.addEventListener("click", () => {
      const target = tab.dataset.manualTab;
      for (const btn of document.querySelectorAll<HTMLButtonElement>("[data-manual-tab]")) {
        const active = btn.dataset.manualTab === target;
        btn.classList.toggle("is-active", active);
        btn.setAttribute("aria-selected", String(active));
      }
      for (const panel of document.querySelectorAll<HTMLElement>("[data-manual-panel]")) {
        panel.hidden = panel.dataset.manualPanel !== target;
      }
    });
  }
  manualForm.addEventListener("submit", (event) => {
    event.preventDefault();
    void addManualGame();
  });
  manualScanFolder.addEventListener("click", () => {
    manualDialog.close();
    settingsDialog.open("stores", "linux");
  });
  manualDialog.addEventListener("close", () => {
    setManualBusy(false);
    manualErrorText("");
  });


  byId("empty-source").addEventListener("click", () => settingsDialog.open("stores", "linux"));
  byId("empty-plugins").addEventListener("click", () => settingsDialog.open("catalog"));
  emptyAction.addEventListener("click", () => {
    switch (emptyMode) {
      case "clear":
        searchInput.value = "";
        searchQuery = "";
        updateSectionTitle();
        void loadGames(activeFilter, "");
        break;
      case "all":
        activeFilter = "all";
        sourceFilter.value = "";
        updateFilterButtons();
        updateSectionTitle();
        void loadGames("all", "");
        break;
      case "manual":
        openManualDialog();
        break;
      default:
        void reloadAll(true);
    }
  });

  searchInput.addEventListener("input", () => {
    searchQuery = searchInput.value;
    updateSectionTitle();
    window.clearTimeout(searchTimer);
    searchTimer = window.setTimeout(() => {
      void loadGames(activeFilter, searchQuery);
    }, 180);
  });

  for (const button of filterButtons) {
    button.addEventListener("click", () => {
      activeFilter = button.dataset.filter || "all";
      searchQuery = "";
      searchInput.value = "";
      window.clearTimeout(searchTimer);
      updateFilterButtons();
      updateSectionTitle();
      void loadGames(activeFilter, "");
    });
  }

  sourceFilter.addEventListener("change", () => {
    window.clearTimeout(searchTimer);
    void loadGames(activeFilter, searchQuery);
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
      if (searchQuery) {
        searchInput.value = "";
        searchQuery = "";
        updateSectionTitle();
        void loadGames(activeFilter, "");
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
  allGames = allGames.map((game) => byID.get(game.id) ?? game);
  visibleGames = visibleGames.map((game) => byID.get(game.id) ?? game);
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
  applyThemeStylesheets(uiSettings);
}

const settingsDialog = setupSettings({
  stores: () => stores,
  games: () => allGames,
  filteredGames: () => visibleGames,
  selected: () => selectedGame || detailsGame,
  addGame: openManualDialog,
  reload: (discoverNew = false) => reloadAll(false, discoverNew),
  applyDownloads: applyDownloadedGames,
  recordGameError,
  error: messageOf,
  report: showToast,
  applyAppearance: (settings) => {
    uiSettings = applyUISettings(settings);
    void refreshThemes();
    refreshBackgroundTrailers();
  },
});

function applyUpdatedGame(updated: Game): void {
  allGames = allGames.map((item) => item.id === updated.id ? updated : item);
  visibleGames = visibleGames.map((item) => item.id === updated.id ? updated : item);
  if (detailsGame?.id === updated.id) {
    detailsGame = updated;
    renderDetails();
  }
  if (selectedGame?.id === updated.id) {
    selectedGame = updated;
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

byId("details-launch-options").addEventListener("click", () => {
  if (detailsGame) properties.open(detailsGame, "general");
});
byId("drawer-launch-options").addEventListener("click", () => {
  if (selectedGame) properties.open(selectedGame, "general");
});

Events.On("gameplay:launch-error", (event) => {
  const result = event.data as { game?: string; message?: string } | null;
  if (!result?.game || !result.message) return;
  recordGameError(result.game, t("Game process"), result.message);
  showToast(t("{0} failed. See Notifications.", result.game), true);
});

Events.On("library:game-menu", (event) => {
  const data = event.data as { id?: string; action?: string } | undefined;
  const game = visibleGames.find((item) => item.id === data?.id);
  if (!game) return;
  switch (data?.action) {
    case "play": void launchGame(game); break;
    case "details":
      if (viewMode === "details") void selectDetails(game);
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
    uiSettings = applyUISettings(await HostService.GetUISettings());
    applyThemeStylesheets(uiSettings);
    const storedLanguage = uiSettings.language ?? "";
    if (storedLanguage && storedLanguage !== language) {
      if (sessionStorage.getItem("playnux:language-synced") !== storedLanguage) {
        localStorage.setItem("playnux:language", storedLanguage);
        sessionStorage.setItem("playnux:language-synced", storedLanguage);
        location.reload();
        return;
      }
    }
    if (storedLanguage) void HostService.SetInterfaceLanguage(storedLanguage).catch(() => undefined);
    if (uiSettings.view_mode === "grid" || uiSettings.view_mode === "details") {
      setViewMode(uiSettings.view_mode, false);
    }
  } catch {
    applyUISettings(uiSettings);
    applyThemeStylesheets(uiSettings);
  }
  await reloadAll(false);
  if (import.meta.env.MODE === "dev-view") {
    const screen = new URLSearchParams(location.search).get("screen");
    switch (screen) {
      case "plugins": settingsDialog.open("catalog"); break;
      case "settings": settingsDialog.open("appearance"); break;
      case "installed": settingsDialog.open("installed"); break;
      case "downloads": settingsDialog.open("downloads"); break;
      case "library": settingsDialog.open("library"); break;
      case "properties": if (visibleGames[0]) properties.open(visibleGames[0], "general"); break;
      case "grid": setViewMode("grid", false); break;
      case "big-picture": await bigPicture.open(visibleGames); break;
      case "notifications": {
        const trigger = byId("notifications-open");
        if (byId("notifications-count").hidden && visibleGames[0]) {
          recordGameError(visibleGames[0].name, t("Launch"), t("Example notification from the browser preview."));
          if (visibleGames[1]) recordGameError(visibleGames[1].name, t("Metadata"), t("The source is temporarily unavailable."));
          if (visibleGames[2]) recordGameError(visibleGames[2].name, t("Install"), t("The download was interrupted."));
        }
        trigger.click();
        break;
      }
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
