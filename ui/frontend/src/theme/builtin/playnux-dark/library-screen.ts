/**
 * The library screen: sidebar list, details panel, poster grid, and drawer.
 *
 * Data comes from the Core; only the current query page lives in `app/state.ts`,
 * and commands live in `lifecycle.ts`. This module decides which view is active,
 * which game is selected, and how each region renders the current page.
 */

import * as HostService from "./host";
import type { Game, GamePage, GameQuery } from "../../../../bindings/github.com/playnux/core/game/models.js";
import type { PlaynuxGameCardElement } from "./game-card";
import { byId } from "./ui";
import { t, language } from "./big-picture/i18n";
import {
  canLaunch,
  formatPlaytime,
  formatSize,
  initials,
  launchBlockReason,
  lastPlayedLabel,
  sourceLabel,
} from "./library-format";
import { createArtworkCrossfade, remoteImage, sampleBackdrop, setArtworkImage } from "../../../shared/artwork-images";
import { messageOf, showToast } from "./feedback";
import { gameFromData } from "../../../shared/game-data";
import { actionMessage } from "../../../plugins/action-result";
import { pluginSupports, state, type ViewMode } from "./state";
import { runtime } from "./runtime";
import { renderCompatibility } from "./compatibility";
import { renderGameInformation } from "./game-information";
import {
  detailsBg,
  detailsBody,
  detailsCompatibility,
  detailsCount,
  detailsDescription,
  detailsFacts,
  detailsHero,
  detailsList,
  detailsLogo,
  detailsPlaceholder,
  detailsPlay,
  detailsTitle,
  detailsTrailer,
  detailsView,
  drawer,
  drawerClose,
  drawerCompatibility,
  drawerCover,
  drawerDescription,
  drawerFacts,
  drawerInitial,
  drawerInstalled,
  drawerPlay,
  drawerSource,
  drawerTitle,
  drawerTrailer,
  empty,
  emptyAction,
  emptyText,
  emptyTitle,
  gameCount,
  gameGrid,
  gridView,
  sectionTitle,
  sidebarToggle,
  skeleton,
  sourceFilter,
  viewModeButtons,
} from "./elements";
import { installGame, launchGame } from "./lifecycle";

const detailsBackgroundFade = createArtworkCrossfade(
  detailsBg,
  byId<HTMLImageElement>("details-bg-next"),
  "banner",
  (image) => sampleBackdrop(image, detailsCompatibility),
);

const FILTER_TITLES: Record<string, string> = {
  all: t("All games"),
  installed: t("Ready to play"),
  favorites: t("Favorites"),
  recent: t("Recent"),
};
const detailsRows = new Map<string, HTMLDivElement>();
let detailsIconObserver: IntersectionObserver | null = null;
let detailsSelectionTimer = 0;


// ── Header and empty state ──────────────────────────────────────────────────

export function updateCounts(): void {
  const counts: Record<string, number> = {
    all: state.counts.all,
    installed: state.counts.installed,
    favorites: state.counts.favorites,
    recent: state.counts.recent,
  };
  document.querySelectorAll<HTMLElement>("[data-count]").forEach((item) => {
    const key = item.dataset.count || "";
    item.textContent = String(counts[key] || 0);
  });
}

export function updateSectionTitle(): void {
  const title = state.searchQuery.trim() ? t("Search results") : FILTER_TITLES[state.activeFilter] || t("Library");
  const origin = sourceFilter.value ? sourceFilter.selectedOptions[0]?.label : "";
  sectionTitle.textContent = origin ? `${title} · ${origin}` : title;
}

// The list rail owns the filters: the installed toggle and the favorites icon.
// The store dropdown reads `state.activeFilter` through sourceFilter instead.
export function updateFilterButtons(): void {
  const installed = document.querySelector<HTMLButtonElement>("#details-installed");
  const active = state.activeFilter === "installed";
  installed?.classList.toggle("is-active", active);
  installed?.setAttribute("aria-pressed", String(active));
  document.querySelector<HTMLButtonElement>("#details-favorites")
    ?.setAttribute("aria-pressed", String(state.activeFilter === "favorites"));
}

function updateEmpty(games: Game[]): void {
  const inDetails = state.viewMode === "details";
  const placeholderCopy = byId("details-placeholder-copy");
  const show = !state.libraryLoading && games.length === 0;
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
  if (state.searchQuery.trim()) {
    state.emptyMode = "clear";
    emptyTitle.textContent = t("Nothing found");
    emptyText.textContent = t("No game matches “{0}”. Try another search.", state.searchQuery.trim());
    emptyAction.textContent = t("Clear search");
    return;
  }
  if (state.activeFilter !== "all" || sourceFilter.value) {
    state.emptyMode = "all";
    emptyTitle.textContent = t("No games in this category");
    emptyText.textContent = t("No games match this filter. View the entire library or add a game.");
    emptyAction.textContent = t("View all games");
    return;
  }
  state.emptyMode = "manual";
  emptyTitle.textContent = t("Your library starts here");
  emptyText.textContent = t("Add a game or connect a source to bring your libraries together.");
  emptyAction.textContent = t("Add game");
  byId("empty-start-actions").hidden = false;
}

function setLoading(value: boolean): void {
  state.libraryLoading = value;
  gameGrid.setAttribute("aria-busy", String(value));
  skeleton.style.display = value && state.viewMode === "grid" && state.visibleGames.length === 0 ? "grid" : "none";
  updateEmpty(state.visibleGames);
}

// ── View switch ─────────────────────────────────────────────────────────────

export function releaseLibraryArtwork(): void {
  detailsBackgroundFade.clear();
  setArtworkImage(detailsLogo, "", "logo");
  setArtworkImage(drawerCover, "", "banner");
}

export function renderView(): void {
  const isDetails = state.viewMode === "details";
  sidebarToggle.setAttribute("aria-expanded", String(isDetails && !byId("details-sidebar").hidden));
  sidebarToggle.title = t(!isDetails || byId("details-sidebar").hidden ? "Show game sidebar" : "Hide game sidebar");
  detailsView.hidden = !isDetails;
  gridView.hidden = isDetails;
  for (const button of viewModeButtons) {
    const active = (button.dataset.viewMode || "details") === state.viewMode;
    button.classList.toggle("is-active", active);
    button.setAttribute("aria-pressed", String(active));
  }
  if (!isDetails) {
    detailsTrailer.stop();
    detailsBackgroundFade.clear();
    setArtworkImage(detailsLogo, "", "logo");
  }
  if (!isDetails && state.gridDirty) {
    renderGrid();
  }
  updateEmpty(state.visibleGames);
  if (drawer.classList.contains("is-open") && state.selectedGame) renderDrawer(state.selectedGame);
  if (isDetails) {
    renderDetailsList();
    renderDetails();
  }
}

/** Persists the List/Grid choice so the next launch opens the same view. */
export function setViewMode(mode: ViewMode, persist = true): void {
  state.viewMode = mode;
  renderView();
  if (persist) {
    state.ui = { ...state.ui, view_mode: mode };
    void HostService.AddPreferences({ appearance: { view_mode: mode } }).catch(() => undefined);
  }
}

// ── Poster grid ─────────────────────────────────────────────────────────────

const gridCards = new Map<string, PlaynuxGameCardElement>();

export function renderGrid(): void {
  if (!state.gridDirty) return;
  const sorted = state.visibleGames;
  const next = new Set(sorted.map((game) => game.id));
  for (const [id, card] of gridCards) {
    if (!next.has(id)) {
      card.remove();
      gridCards.delete(id);
    }
  }
  let anchor = gameGrid.firstElementChild;
  for (const game of sorted) {
    let card = gridCards.get(game.id);
    if (!card) {
      card = document.createElement("playnux-game-card") as PlaynuxGameCardElement;
      card.classList.toggle("is-selected", game.id === state.selectedGridId);
      gridCards.set(game.id, card);
    }
    if (card.game !== game) card.game = game;
    if (card !== anchor) gameGrid.insertBefore(card, anchor);
    anchor = card.nextElementSibling;
  }
  gameGrid.hidden = state.visibleGames.length === 0;
  gameCount.textContent = state.visibleGames.length === 1 ? t("1 game") : t("{0} games", state.visibleGames.length);
  state.gridDirty = false;
}

function selectGridCard(id: string): void {
  gridCards.get(state.selectedGridId)?.classList.remove("is-selected");
  state.selectedGridId = id;
  gridCards.get(state.selectedGridId)?.classList.add("is-selected");
}

export async function openLibraryRowMenu(trigger: HTMLElement, game: Game): Promise<void> {
  const menu = byId("library-row-menu");
  function item(label: string, action: () => void): HTMLButtonElement {
    const button = document.createElement("button");
    button.type = "button";
    button.textContent = label;
    button.addEventListener("click", () => {
      menu.hidePopover();
      action();
    });
    return button;
  }
  const items: HTMLButtonElement[] = [
    ...(canLaunch(game) ? [item(t("Play"), () => void launchGame(game))] : []),
    ...(!game.is_installed && pluginSupports(game, "install") ? [item(t("Install"), () => void installGame(game))] : []),
    item(t("Properties"), () => runtime.openProperties(game, "general")),
    item(t("Hide from library"), () => void hideGame(game)),
  ];
  try {
    const actions = await HostService.getGameActions(game.id);
    for (const action of actions) {
      items.push(item(action.label, () => {
        if (action.screenId) void HostService.openPluginPage(action.pluginId, action.screenId, game.id).catch((error) => showToast(messageOf(error), true));
        else if (action.actionId) void HostService.Run(action.actionId, { game_id: game.id, game_name: game.name })
          .then((result) => { const message = actionMessage(result, ""); if (message) showToast(message); })
          .catch((error) => showToast(messageOf(error), true));
      }));
    }

  } catch (error) {
    showToast(messageOf(error), true);
  }
  menu.replaceChildren(...items);
  const anchor = trigger.getBoundingClientRect();
  menu.showPopover();
  menu.style.left = `${Math.max(8, anchor.right - menu.offsetWidth)}px`;
  menu.style.top = `${anchor.bottom + menu.offsetHeight + 8 > innerHeight
    ? Math.max(8, anchor.top - menu.offsetHeight - 4)
    : anchor.bottom + 4}px`;
  menu.querySelector("button")?.focus({ preventScroll: true });
}

export async function hideGame(game: Game): Promise<void> {
  try {
    await HostService.AddGameData(game.id, { game: { hidden: true } });
    if (state.selectedGame?.id === game.id) closeDrawer();
    showToast(t("{0} was hidden. Restore it in Settings → Library.", game.name));
    await reloadAll(false);
  } catch (error) {
    showToast(messageOf(error), true);
  }
}

// ── Sidebar list ────────────────────────────────────────────────────────────

function renderDetailsList(): void {
  if (state.viewMode !== "details") return;
  detailsCount.textContent = state.visibleGames.length === 1 ? "1" : String(state.visibleGames.length);
  if (state.visibleGames.length === 0) {
    for (const row of detailsRows.values()) {
      const image = row.querySelector<HTMLImageElement>(".details-row-thumb img");
      if (image) {
        detailsIconObserver?.unobserve(image);
        setArtworkImage(image, "", "icon");
      }
    }
    detailsRows.clear();
    const message = document.createElement("p");
    message.className = "details-list-empty";
    message.textContent = t("No games to display.");
    detailsList.replaceChildren(message);
    return;
  }

  const nodes: HTMLElement[] = [];
  const visibleIDs = new Set<string>();
  for (const game of state.visibleGames) {
    visibleIDs.add(game.id);
    const row = detailsRows.get(game.id) || createDetailsListRow(game.id);
    updateDetailsListRow(row, game);
    detailsRows.set(game.id, row);
    nodes.push(row);
  }
  for (const [id, row] of detailsRows) {
    if (visibleIDs.has(id)) continue;
    const image = row.querySelector<HTMLImageElement>(".details-row-thumb img");
    if (image) {
      detailsIconObserver?.unobserve(image);
      setArtworkImage(image, "", "icon");
    }
    row.remove();
    detailsRows.delete(id);
  }
  if (nodes.length !== detailsList.children.length
    || nodes.some((node, index) => detailsList.children[index] !== node)) {
    detailsList.replaceChildren(...nodes);
  }
}

function createDetailsListRow(gameID: string): HTMLDivElement {
  const row = document.createElement("div");
  row.className = "details-row-item";
  const button = document.createElement("button");
  button.type = "button";
  button.className = "details-row";
  button.dataset.gameId = gameID;
  button.style.setProperty("--custom-contextmenu-data", gameID);
  button.addEventListener("click", () => {
    const game = state.visibleGames.find((item) => item.id === gameID);
    if (game) void selectDetails(game);
  });

  const thumb = document.createElement("span");
  thumb.className = "details-row-thumb";
  const copy = document.createElement("span");
  copy.className = "details-row-copy";
  copy.append(document.createElement("strong"), document.createElement("span"));
  const favorite = document.createElement("span");
  favorite.className = "details-row-favorite";
  const heart = document.createElementNS("http://www.w3.org/2000/svg", "svg");
  heart.setAttribute("viewBox", "0 0 24 24");
  heart.setAttribute("aria-hidden", "true");
  const heartUse = document.createElementNS("http://www.w3.org/2000/svg", "use");
  heartUse.setAttribute("href", "#toolbar-icon-favorite");
  heart.append(heartUse);
  favorite.title = t("Favorite");
  favorite.setAttribute("role", "img");
  favorite.setAttribute("aria-label", t("Favorite"));
  favorite.setAttribute("role", "img");
  favorite.setAttribute("aria-label", t("Favorite"));
  const pip = document.createElement("span");
  pip.className = "details-row-pip";
  pip.title = t("Installed");
  button.append(thumb, copy, pip, favorite);
  row.append(button);

  const more = document.createElement("button");
  more.className = "details-row-more";
  more.type = "button";
  more.textContent = "⋯";
  more.setAttribute("aria-controls", "library-row-menu");
  more.setAttribute("aria-controls", "library-row-menu");
  more.addEventListener("click", () => {
    const game = state.visibleGames.find((item) => item.id === gameID);
    if (game) openLibraryRowMenu(more, game);
  });
  row.append(more);
  return row;
}

function observeDetailsIcon(image: HTMLImageElement): void {
  if (typeof IntersectionObserver !== "function") {
    setArtworkImage(image, image.dataset.iconSource, "icon");
    return;
  }
  if (!detailsIconObserver) {
    detailsIconObserver = new IntersectionObserver((entries, observer) => {
      for (const entry of entries) {
        const target = entry.target as HTMLImageElement;
        if (!target.isConnected) { observer.unobserve(target); continue; }
        if (entry.isIntersecting && target.dataset.iconSource) {
          if (!target.hasAttribute("src")) setArtworkImage(target, target.dataset.iconSource, "icon");
        } else {
          setArtworkImage(target, "", "icon");
        }
      }
    }, { root: detailsList, rootMargin: "180px 0px" });
  }
  detailsIconObserver.observe(image);
}

function updateDetailsListRow(row: HTMLDivElement, game: Game): void {
  const button = row.querySelector<HTMLButtonElement>(".details-row")!;
  const thumb = row.querySelector<HTMLElement>(".details-row-thumb")!;
  const copy = row.querySelector<HTMLElement>(".details-row-copy")!;
  const favorite = row.querySelector<HTMLElement>(".details-row-favorite")!;
  const pip = row.querySelector<HTMLElement>(".details-row-pip")!;
  const more = row.querySelector<HTMLButtonElement>(".details-row-more")!;
  const selected = state.detailsGame?.id === game.id;
  button.classList.toggle("is-selected", selected);
  button.classList.toggle("is-uninstalled", !game.is_installed);
  button.setAttribute("aria-label", t("View {0}", game.name));
  button.setAttribute("aria-pressed", String(selected));
  button.title = game.name;
  const imageSource = remoteImage(game.icon);
  let image = thumb.querySelector<HTMLImageElement>("img");
  if (!imageSource) {
    if (image) {
      detailsIconObserver?.unobserve(image);
      setArtworkImage(image, "", "icon");
    }
    thumb.dataset.iconFailedSource = "";
    thumb.replaceChildren(document.createTextNode(initials(game.name)));
  } else if (thumb.dataset.iconFailedSource === imageSource) {
    thumb.replaceChildren(document.createTextNode(initials(game.name)));
  } else if (!image || image.dataset.iconSource !== imageSource) {
    if (image) {
      detailsIconObserver?.unobserve(image);
      setArtworkImage(image, "", "icon");
    }
    image = document.createElement("img");
    image.alt = "";
    image.loading = "lazy";
    image.decoding = "async";
    image.dataset.iconSource = imageSource;
    const iconImage = image;
    iconImage.addEventListener("error", () => {
      if (iconImage.dataset.iconSource !== imageSource) return;
      thumb.dataset.iconFailedSource = imageSource;
      thumb.replaceChildren(document.createTextNode(initials(game.name)));
    }, { once: true });
    thumb.dataset.iconFailedSource = "";
    thumb.replaceChildren(image);
    observeDetailsIcon(image);
  }
  const [name, meta] = [...copy.children] as HTMLElement[];
  name.textContent = game.name;
  meta.textContent = [sourceLabel(game), formatPlaytime(game.playtime)].filter(Boolean).join(" · ");
  favorite.hidden = !game.favorite;
  more.setAttribute("aria-label", t("Actions for {0}", game.name));
  pip.hidden = !game.is_installed;
}

function ensureDetailsSelection(): void {
  const updated = state.visibleGames.find((game) => game.id === state.detailsGame?.id);
  if (updated) {
    state.detailsGame = updated;
    renderDetails();
    renderDetailsList();
    return;
  }
  state.detailsGame = state.visibleGames[0] || null;
  if (state.detailsGame) {
    void selectDetails(state.detailsGame);
  } else {
    renderDetails();
    renderDetailsList();
  }
}

// ── Screen render ───────────────────────────────────────────────────────────

export function renderLibrary(): void {
  updateSectionTitle();
  updateCounts();
  runtime.publishTheme();
  state.gridDirty = true;
  if (state.viewMode === "grid") {
    renderGrid();
  }
  ensureDetailsSelection();
  const updatedDrawer = state.visibleGames.find((game) => game.id === state.selectedGame?.id);
  if (updatedDrawer) {
    state.selectedGame = updatedDrawer;
    renderDrawer(updatedDrawer);
  } else if (state.selectedGame) {
    // A search, collection filter, or reload removed the drawer's game from the
    // current result set. Do not leave a stale game open over the new results.
    closeDrawer();
  }
  renderView();
  if (runtime.bigPictureOpen()) {
    runtime.setBigPictureGames(state.visibleGames);
  }
}

// ── Loading ─────────────────────────────────────────────────────────────────

function buildQuery(filter: string, query: string): GameQuery {
  const trimmed = query.trim();
  const filters: NonNullable<GameQuery["filters"]> = {};
  if (filter === "installed") filters.installed = true;
  else if (filter === "favorites") filters.favorite = true;
  else if (filter === "recent") filters.recent = true;
  const origin = sourceFilter.value;
  if (origin) filters.source = [origin];
  const request: GameQuery = {};
  if (trimmed) request.search = trimmed;
  if (Object.keys(filters).length) request.filters = filters;
  const sortValue = byId<HTMLSelectElement>("grid-sort").value;
  if (sortValue === "name") request.sort = { field: "name", order: "asc" };
  else if (sortValue === "playtime") request.sort = { field: "playtime", order: "desc" };
  else if (sortValue === "recent") request.sort = { field: "last_activity", order: "desc" };
  return request;
}

function applyPage(page: GamePage | null): void {
  state.counts = page?.counts ?? { all: 0, installed: 0, favorites: 0, recent: 0 };
  state.sources = page?.sources ?? [];
}

function cleanGames(items: unknown[] | null | undefined): Game[] {
  return (items || []).filter((item): item is Game => Boolean(item) && typeof item === "object");
}

function hasActiveLibraryFilter(request: GameQuery): boolean {
  const filters = request.filters;
  return Boolean(request.search || filters?.installed || filters?.favorite || filters?.recent || filters?.source?.length);
}

function gameIDs(items: unknown[] | null | undefined): string[] {
  return (items ?? []).map((item) => String((item as { id?: unknown } | null)?.id ?? "")).filter(Boolean);
}

export async function loadGames(filter: string, query: string): Promise<void> {
  const sequence = ++state.loadSequence;
  setLoading(true);
  try {
    const request = buildQuery(filter, query);
    const page = await HostService.GetGames(request);
    if (sequence !== state.loadSequence) {
      return;
    }
    const filtered = hasActiveLibraryFilter(request);
    let initialIDs: string[] | null = null;
    if (filtered && !state.knownGameIDsInitialized) {
      try {
        initialIDs = gameIDs((await HostService.GetGames({ fields: ["id"] }))?.items);
      } catch {
        // The ID baseline is optional bookkeeping; keep the successful view query.
      }
      if (sequence !== state.loadSequence) return;
    }
    applyPage(page);
    const games = cleanGames(page?.items);
    state.visibleGames = games;
    if (initialIDs) {
      state.knownGameIDs = initialIDs;
      state.knownGameIDsInitialized = true;
    }
    if (!filtered) {
      state.knownGameIDs = gameIDs(page?.items);
      state.knownGameIDsInitialized = true;
    }
    const originReset = renderOrigins();
    renderLibrary();
    runtime.libraryChanged();
    if (originReset) void loadGames(filter, query);
  } catch (error) {
    if (sequence === state.loadSequence) {
      state.visibleGames = [];
      renderLibrary();
      showToast(messageOf(error), true);
    }
  } finally {
    if (sequence === state.loadSequence) {
      setLoading(false);
    }
  }
}

export async function reloadAll(notify: boolean, discoverNew = false): Promise<void> {
  const sequence = ++state.loadSequence;
  setLoading(true);
  try {
    const baselineReady = state.knownGameIDsInitialized;
    const known = discoverNew && baselineReady ? new Set(state.knownGameIDs) : null;
    const request = buildQuery(state.activeFilter, state.searchQuery);
    const page = await HostService.GetGames(request);
    if (sequence !== state.loadSequence) {
      return;
    }
    const games = cleanGames(page?.items);
    const filtered = hasActiveLibraryFilter(request);
    let currentIDs = filtered ? null : gameIDs(page?.items);
    if (filtered && (discoverNew || !baselineReady)) {
      try {
        currentIDs = gameIDs((await HostService.GetGames({ fields: ["id"] }))?.items);
      } catch {
        // A failed comparison should not discard the already loaded library.
      }
      if (sequence !== state.loadSequence) return;
    }
    state.sources = page?.sources || [];
    runtime.refreshStores();
    applyPage(page);
    state.visibleGames = games;
    if (currentIDs) {
      state.knownGameIDs = currentIDs;
      state.knownGameIDsInitialized = true;
    }
    const originReset = renderOrigins();
    renderLibrary();
    runtime.libraryChanged();
    if (known && currentIDs && sequence === state.loadSequence) {
      runtime.downloadGames(currentIDs.filter((id) => !known.has(id)));
    }
    if (notify) {
      showToast(t("Library updated with {0} games.", state.counts.all));
    }
    if (originReset) void loadGames(state.activeFilter, state.searchQuery);
  } catch (error) {
    if (sequence === state.loadSequence) {
      showToast(messageOf(error), true);
    }
  } finally {
    if (sequence === state.loadSequence) {
      setLoading(false);
    }
  }
}

function renderOrigins(): boolean {
  const selected = sourceFilter.value;
  const entries = state.sources.map((id): [string, string] => {
    const name = state.storeList.find((store) => store.id === id)?.name;
    return [id, name || sourceLabel({ plugin_id: id, source: "" })];
  });
  entries.sort((a, b) => a[1].localeCompare(b[1], language));
  sourceFilter.replaceChildren(new Option(t("All stores"), ""), ...entries.map(([id, label]) => new Option(label, id)));
  const resetMissingSource = Boolean(selected && !state.sources.includes(selected));
  sourceFilter.value = resetMissingSource ? "" : selected;
  return resetMissingSource;
}

// ── Details panel ───────────────────────────────────────────────────────────

export async function selectDetails(game: Game, fetch = true): Promise<void> {
  state.detailsGame = game;
  renderDetailsList();
  if (!fetch || state.viewMode !== "details") {
    window.clearTimeout(detailsSelectionTimer);
    detailsSelectionTimer = 0;
    detailsHero.classList.remove("is-selection-pending");
    renderDetails();
    return;
  }
  window.clearTimeout(detailsSelectionTimer);
  detailsHero.classList.add("is-selection-pending");
  detailsSelectionTimer = window.setTimeout(async () => {
    detailsSelectionTimer = 0;
    if (state.detailsGame?.id !== game.id) return;
    try {
      const data = await HostService.GetGameData(game.id);
      const full = gameFromData(data as never, game);
      if (full && state.detailsGame?.id === game.id) {
        state.detailsGame = full;
      }
    } catch {
      // The summary already has enough for the panel.
    }
    if (state.detailsGame?.id === game.id) {
      detailsHero.classList.remove("is-selection-pending");
      renderDetails();
      renderDetailsList();
    }
  }, 50);
}

/** Keeps the details and drawer trailers in step with the current panel. */
export function refreshBackgroundTrailers(): void {
  const enabled = state.ui.background_trailer && !state.launching && !runtime.bigPictureOpen();
  const drawerOpen = drawer.classList.contains("is-open");
  detailsTrailer.set(state.detailsGame, enabled && state.viewMode === "details" && !drawerOpen);
  drawerTrailer.set(state.selectedGame, enabled && drawerOpen);
}

export function renderDetails(): void {
  if (state.viewMode !== "details") return;
  const game = state.detailsGame;
  if (!game) {
    detailsHero.classList.add("is-empty");
    detailsPlaceholder.hidden = false;
    detailsBody.hidden = true;
    detailsBackgroundFade.clear();
    setArtworkImage(detailsLogo, "", "logo");
    detailsTrailer.stop();
    renderCompatibility(detailsCompatibility, null, detailsDescription);
    return;
  }

  detailsHero.classList.remove("is-empty");
  detailsHero.classList.remove("is-selection-pending");
  detailsPlaceholder.hidden = true;
  detailsBody.hidden = false;

  const backdrop = game.background_image || game.cover_image || "";
  detailsBackgroundFade.set(backdrop);
  detailsTitle.textContent = game.name;

  const previousLogo = detailsLogo.getAttribute("src");
  detailsLogo.onload = () => {
    detailsLogo.hidden = false;
    detailsLogo.classList.remove("is-loading");
    detailsTitle.hidden = true;
  };
  detailsLogo.onerror = () => {
    detailsLogo.classList.remove("is-loading");
    detailsLogo.hidden = true;
    detailsTitle.hidden = false;
  };
  const hasLogo = Boolean(game.logo_image);
  detailsLogo.classList.toggle("is-loading", hasLogo);
  // Keep a declared logo in layout while the shared image loader measures its
  // display size. The loading class hides pixels without collapsing the box.
  detailsLogo.hidden = false;
  detailsTitle.hidden = hasLogo;
  setArtworkImage(detailsLogo, game.logo_image, "logo");
  detailsLogo.alt = game.name;
  if (hasLogo && detailsLogo.getAttribute("src") === previousLogo && detailsLogo.complete && detailsLogo.naturalWidth) {
    detailsLogo.hidden = false;
    detailsLogo.classList.remove("is-loading");
    detailsTitle.hidden = true;
  } else if (!hasLogo) {
    detailsLogo.hidden = true;
    detailsTitle.hidden = false;
  }

  const launchable = canLaunch(game);
  detailsPlay.disabled = state.launching || state.installing;
  if (!game.is_installed) {
    detailsPlay.textContent = state.installing ? t("INSTALLING…") : t("INSTALL");
    detailsPlay.title = pluginSupports(game, "install")
      ? t("Install {0}", game.name)
      : t("Install {0} through its client or add an executable", game.name);
    detailsPlay.classList.add("is-install");
    detailsPlay.classList.toggle("is-disabled", !pluginSupports(game, "install"));
  } else {
    detailsPlay.textContent = state.launching ? t("STARTING…") : launchable ? t("▶ PLAY") : t("UNAVAILABLE");
    detailsPlay.title = launchable ? t("Play {0}", game.name) : launchBlockReason(game);
    detailsPlay.classList.remove("is-install");
    detailsPlay.classList.toggle("is-disabled", !launchable);
  }
  const stats = [
    [t("Install size"), game.install_size ? formatSize(game.install_size) : ""],
    [t("Last played"), game.last_activity ? lastPlayedLabel(game.last_activity) : ""],
    [t("Time played"), formatPlaytime(game.playtime)],
  ];
  byId("details-action-facts").replaceChildren(...stats.filter(([, value]) => value).map(([label, value]) => {
    const stat = document.createElement("div");
    const key = document.createElement("dt");
    const text = document.createElement("dd");
    key.textContent = label;
    text.textContent = value;
    stat.append(key, text);
    return stat;
  }));

  // The heart in the play row is the game's favorite toggle, like the Steam
  // library keeps beside Play.
  const detailsFavorite = byId<HTMLButtonElement>("details-favorite");
  const favoriteLabel = game.favorite ? t("Remove from favorites") : t("Add to favorites");
  detailsFavorite.setAttribute("aria-pressed", String(Boolean(game.favorite)));
  detailsFavorite.title = favoriteLabel;
  detailsFavorite.setAttribute("aria-label", favoriteLabel);

  renderGameInformation(game, detailsDescription, detailsFacts, byId("details-tags"));

  refreshBackgroundTrailers();

  renderCompatibility(detailsCompatibility, game, detailsDescription);

  // Restart the subtle hero fade when switching games without rebuilding the
  // whole panel (keeps scrolling and focus stable).
  detailsBody.classList.remove("is-entering");
  void detailsBody.offsetWidth;
  detailsBody.classList.add("is-entering");
}

// ── Drawer ──────────────────────────────────────────────────────────────────

export function setDrawerPlayButton(game: Game): void {
  const launchable = canLaunch(game);
  drawerPlay.disabled = state.launching || state.installing;
  if (!game.is_installed) {
    drawerPlay.textContent = state.installing ? t("Installing…") : t("Install");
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
  drawerPlay.textContent = state.launching ? t("Launching…") : t("▶ Play");
  drawerPlay.title = t("Play {0}", game.name);
}

export function renderDrawer(game: Game): void {
  drawerSource.textContent = sourceLabel(game);
  drawerTitle.textContent = game.name;
  drawerInitial.textContent = initials(game.name);

  drawerCover.alt = "";
  // Hidden images have a zero layout size, so the size-aware loader would wait
  // forever for a ResizeObserver event. Keep the slot measurable while it loads.
  drawerCover.hidden = false;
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

export async function openDrawer(game: Game): Promise<void> {
  selectGridCard(game.id);
  state.lastFocused = document.activeElement instanceof HTMLElement ? document.activeElement : null;
  state.selectedGame = game;
  drawer.classList.add("is-open");
  drawer.setAttribute("aria-hidden", "false");
  renderDrawer(game);
  try {
    const full = gameFromData(await HostService.GetGameData(game.id) as never, game);
    if (full && state.selectedGame?.id === game.id) {
      state.selectedGame = full;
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

export function closeDrawer(): void {
  if (!drawer.classList.contains("is-open")) {
    return;
  }
  drawer.classList.remove("is-open");
  drawer.setAttribute("aria-hidden", "true");
  state.selectedGame = null;
  setArtworkImage(drawerCover, "", "banner");
  refreshBackgroundTrailers();
  if (state.lastFocused && state.lastFocused.isConnected) {
    state.lastFocused.focus({ preventScroll: true });
  }
  state.lastFocused = null;
}
