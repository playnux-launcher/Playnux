/**
 * Events of the library surface: toolbar (sort, zoom, view mode), collection
 * filters and search, the empty state, the details/drawer actions, card events
 * from the grid, and the Escape/"/" keyboard shortcuts.
 *
 * The module reads the shared screen state and calls the library functions; it
 * owns no state of its own.
 */

import type { Game } from "../../bindings/github.com/playnux/core/models/models.js";
import { byId } from "../components/ui";
import {
  bigPictureButton,
  detailsPlay,
  detailsUninstall,
  drawer,
  drawerPlay,
  drawerHide,
  drawerUninstall,
  emptyAction,
  gameGrid,
  gridZoom,
  searchInput,
  sourceFilter,
  viewModeButtons,
} from "../app/elements";
import { state } from "../app/state";
import type { setupSettings } from "../system/settings";
import type { ManualAddController } from "./manual-add";
import { installGame, launchGame, uninstallGame } from "./lifecycle";
import {
  closeDrawer,
  loadGames,
  openDrawer,
  refreshBackgroundTrailers,
  reloadAll,
  hideGame,
  renderGrid,
  setViewMode,
  updateFilterButtons,
  updateSectionTitle,
} from "./screen";

type SettingsController = ReturnType<typeof setupSettings>;

export interface LibraryEventsOptions {
  /** Deferred because the dialog is created after this setup runs. */
  settings: () => SettingsController;
  manualAdd: ManualAddController;
  openBigPicture: () => void;
  bigPictureOpen: () => boolean;
}

export function setupLibraryEvents(options: LibraryEventsOptions): void {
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
  drawerHide.addEventListener("click", () => {
    if (state.selectedGame) void hideGame(state.selectedGame);
  });
  document.addEventListener("visibilitychange", refreshBackgroundTrailers);
  document.addEventListener("playnux:media-visibility", refreshBackgroundTrailers);

  bigPictureButton.addEventListener("click", options.openBigPicture);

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

  byId("empty-source").addEventListener("click", () => options.settings().open("stores", "linux"));
  byId("empty-plugins").addEventListener("click", () => options.settings().open("catalog"));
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
        options.manualAdd.open();
        break;
      default:
        void reloadAll(true);
    }
  });

  // The list rail owns the collection filters: Ready to play and favorites are
  // toggles, the store dropdown narrows both, and the top bar keeps only the
  // single search field. Clicking an active toggle returns to the full library.
  const detailsInstalledButton = byId<HTMLButtonElement>("details-installed");
  const detailsSortButton = byId<HTMLButtonElement>("details-sort");
  const detailsFavoritesButton = byId<HTMLButtonElement>("details-favorites");
  const applyFilter = (next: "installed" | "favorites"): void => {
    state.activeFilter = state.activeFilter === next ? "all" : next;
    state.searchQuery = "";
    searchInput.value = "";
    window.clearTimeout(state.searchTimer);
    updateFilterButtons();
    updateSectionTitle();
    void loadGames(state.activeFilter, "");
  };
  detailsInstalledButton.addEventListener("click", () => applyFilter("installed"));
  detailsFavoritesButton.addEventListener("click", () => applyFilter("favorites"));
  detailsSortButton.addEventListener("click", () => {
    sort.selectedIndex = (sort.selectedIndex + 1) % sort.options.length;
    sort.dispatchEvent(new Event("change"));
    detailsSortButton.title = `Sort: ${sort.options[sort.selectedIndex].text}`;
  });

  searchInput.addEventListener("input", () => {
    state.searchQuery = searchInput.value;
    updateSectionTitle();
    window.clearTimeout(state.searchTimer);
    state.searchTimer = window.setTimeout(() => {
      void loadGames(state.activeFilter, state.searchQuery);
    }, 180);
  });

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
    if (options.bigPictureOpen()) {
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
