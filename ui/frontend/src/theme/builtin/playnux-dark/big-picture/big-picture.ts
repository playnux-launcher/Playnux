import { bridge } from "../host";
import { t } from "./i18n";
import type { Game, GameQuery } from "../../../../../bindings/github.com/playnux/core/game/models";
import { canLaunch } from "./format";
import { unobserveArtworkWindow, setArtworkImage } from "../../../../shared/artwork-images";
import { backgroundTrailer } from "./media";
import { createBigPictureDetails } from "./big-picture-details";
import { createBigPictureItems, type BigPictureFilter } from "./big-picture-list";
import { createBigPictureMenu } from "./big-picture-menu";
// Input, the search keyboard, and controller glyphs use the public runtime so
// the screen shares one action stream, key layout, and glyph family.
import { createInput, type InputAction } from "../../../runtime/input";
import { createKeyboard } from "../../../runtime/keyboard";
import { padIcon, setScheme, shoulderIcon } from "../../../runtime/glyphs";
import { gridColumns, moveFocus, stepGrid, type Direction } from "../../../runtime/nav";

export interface BigPictureOptions {
  root: HTMLElement;
  nativeFullscreen?: boolean;
  trailersEnabled: () => boolean;
  onLaunch: (game: Game) => void;
  onProperties: (game: Game) => void;
  onInstall?: (game: Game) => void;
  onUninstall?: (game: Game) => void;
  canInstall?: (game: Game) => boolean;
  canUninstall?: (game: Game) => boolean;
  onSettings: () => void;
  onNotifications?: () => void;
  onExit?: () => void;
  onEnter?: () => void;
  /** True when the user or OS has disabled interface motion. */
  motionEnabled?: () => boolean;
  /** The host fades its own cover in before the screen disappears. */
  beforeClose?: () => Promise<void>;
  /** The host removes the cover after the library is visible again. */
  afterClose?: () => void;
  useExternalView?: () => boolean;
  /** Runs Big Picture's tabs, search and recent shelf through the Core query. */
  loadGames: (query: GameQuery) => Promise<Game[]>;
  onError: (error: unknown) => void;
}

export interface BigPictureController {
  prepareOpen(): Promise<void>;
  cancelPreparedOpen(): Promise<void>;
  open(games: Game[], selectedID?: string): Promise<void>;
  close(): void;
  isOpen(): boolean;
  setGames(games: Game[]): void;
}

function element<T extends HTMLElement>(root: ParentNode, selector: string): T {
  const found = root.querySelector<T>(selector);
  if (!found) {
    throw new Error(t("Big Picture element {0} is missing", selector));
  }
  return found;
}

export function createBigPicture(options: BigPictureOptions): BigPictureController {
  const { root, onLaunch, onExit, trailersEnabled } = options;
  const play = element<HTMLButtonElement>(root, "#big-play");
  const notifications = element<HTMLButtonElement>(root, "#big-notifications");
  const sound = element<HTMLButtonElement>(root, "#big-trailer-sound");
  const video = backgroundTrailer(element(root, "#big-video"), sound, true);
  const carousel = element<HTMLElement>(root, "#big-carousel");
  const gridPanel = element<HTMLElement>(root, "#big-grid");
  const gridCards = element<HTMLElement>(root, "#big-grid-cards");
  const viewRecent = element<HTMLButtonElement>(root, "#big-view-recent");
  const viewGrid = element<HTMLButtonElement>(root, "#big-view-grid");
  const viewInstalled = element<HTMLButtonElement>(root, "#big-view-installed");
  const viewFavorites = element<HTMLButtonElement>(root, "#big-view-favorites");
  const searchInput = element<HTMLInputElement>(root, "#big-search");
  const searchToggle = element<HTMLButtonElement>(root, "#big-search-toggle");
  const searchOverlay = element<HTMLElement>(root, "#big-search-overlay");
  const keyboardToggle = element<HTMLButtonElement>(root, "#big-keyboard-toggle");
  const keyboardRoot = element<HTMLElement>(root, "#big-keyboard");
  const position = element<HTMLElement>(root, "#big-position");
  const hintKeys = element<HTMLElement>(root, "#big-hint-keys");
  const menu = element<HTMLElement>(root, "#big-menu");
  // The top-bar gear is the side panel's button: the panel holds the game's
  // actions, the screen settings, and the exit.
  const menuButton = element<HTMLButtonElement>(root, "#big-settings");
  const menuActions = element<HTMLElement>(root, "#big-menu-actions");
  const shoulderLeft = element<HTMLElement>(root, "#big-shoulder-left");
  const shoulderRight = element<HTMLElement>(root, "#big-shoulder-right");


  let active = false;
  let viewMode: "recent" | "grid" = "recent";
  // The tab row narrows the shelf and the grid the same way the Steam client
  // does: all games, installed only, or favorites only. Search narrows further.
  let filter: "all" | "installed" | "favorites" = "all";
  let query = "";
  let loadSequence = 0;
  let searchOpen = false;
  // Picking starts on Enter: the overlay keeps its query and results, and the
  // pad moves through the result cards instead of the field.
  let searchPicking = false;
  // Search runs over the library grid and hands the previous view back when it
  // closes, so typing never strands the shelf on an empty result.
  let searchReturn: { mode: "recent" | "grid"; filter: "all" | "installed" | "favorites" } | null = null;
  let games: Game[] = [];
  let index = 0;
  let selectionRenderTimer = 0;
  let clockTimer = 0;
  // Each implementation picks its own palette, but the controller scheme is a
  // user choice shared by the glyphs on this screen.
  let trailersShown = trailersEnabled();
  const clock = element<HTMLTimeElement>(root, "#big-clock");

  function updateClock(): void {
    const now = new Date();
    clock.dateTime = now.toISOString();
    clock.textContent = now.toLocaleTimeString(document.documentElement.lang || undefined, { hour: "numeric", minute: "2-digit" });
  }
  let highlighted: HTMLElement | null = null;
  let restoreFocus: HTMLElement | null = null;
  let closing = false;
  let scrollFrame = 0;
  let scrollMotion: { target: HTMLElement; axis: "x" | "y"; end: number; lastFrame: number } | null = null;

  function selected(): Game | null {
    return games[index] || null;
  }

  function updateTrailer(): void {
    video.set(selected(), active && trailersShown);
  }

  document.addEventListener("visibilitychange", updateTrailer);
  document.addEventListener("playnux:media-visibility", updateTrailer);

  function clearArtworkItems(container: HTMLElement): void {
    for (const cover of container.querySelectorAll(".big-grid-cover, .big-item-cover")) {
      unobserveArtworkWindow(cover);
      const image = cover.querySelector("img");
      if (image) setArtworkImage(image, "", "carousel");
    }
    container.replaceChildren();
  }

  function renderCarousel(): void {
    clearArtworkItems(gridCards);
    clearArtworkItems(carousel);
    carousel.replaceChildren(...createBigPictureItems(games, "carousel"));
    highlighted = null;
  }

  // The Library view shows every game as a poster grid instead of the shelf.
  function renderGrid(): void {
    clearArtworkItems(carousel);
    clearArtworkItems(gridCards);
    gridCards.replaceChildren(...createBigPictureItems(games, "grid"));
    highlighted = null;
  }

  function currentItems(): HTMLElement[] {
    return viewMode === "grid"
      ? [...gridCards.children] as HTMLElement[]
      : [...carousel.children] as HTMLElement[];
  }

  function queryForView(): GameQuery {
    const request: GameQuery = {};
    const trimmed = query.trim();
    if (trimmed) request.search = trimmed;
    if (viewMode === "recent") {
      request.filters = { recent: true };
      request.sort = { field: "last_activity", order: "desc" };
      request.limit = 10;
    } else if (filter === "installed") {
      request.filters = { installed: true };
    } else if (filter === "favorites") {
      request.filters = { favorite: true };
    }
    return request;
  }

  function renderLoadedList(keepID: string): void {
    const found = keepID ? games.findIndex((game) => game.id === keepID) : -1;
    index = found >= 0 ? found : 0;
    if (!active) return;
    if (options.useExternalView?.()) return;
    if (viewMode === "recent") renderCarousel();
    else renderGrid();
    render();
    // A new result set starts at the top while searching, so the first matches
    // stay in view instead of the grid holding the old scroll position.
    if (searchOpen) {
      if (scrollFrame) cancelAnimationFrame(scrollFrame);
      scrollFrame = 0;
      gridPanel.scrollTop = 0;
    }
  }

  /** refreshList rebuilds the shelf and the grid from the Core query, keeping
   *  the selected game when it is still visible. */
  async function refreshList(keepID = ""): Promise<void> {
    const sequence = ++loadSequence;
    const keepGame = keepID ? games.find((game) => game.id === keepID) : undefined;
    try {
      let nextGames = await options.loadGames(queryForView());
      if (sequence !== loadSequence) return;
      // Returning from Installed/Favorites to the home shelf must keep the
      // game the player chose, even when it is outside the ten most recent.
      // Keep the shelf at ten items by pinning that game and retaining the
      // newest nine recent entries for this selection.
      if (viewMode === "recent" && keepID && !nextGames.some((game) => game.id === keepID)) {
        if (keepGame) nextGames = [keepGame, ...nextGames.filter((game) => game.id !== keepID)].slice(0, 10);
      }
      games = nextGames;
      renderLoadedList(keepID);
    } catch (error) {
      if (sequence !== loadSequence) return;
      options.onError(error);
    }
  }

  function syncTabs(): void {
    const tabs: [HTMLButtonElement, boolean][] = [
      [viewRecent, viewMode === "recent"],
      [viewGrid, viewMode === "grid" && filter === "all"],
      [viewInstalled, viewMode === "grid" && filter === "installed"],
      [viewFavorites, viewMode === "grid" && filter === "favorites"],
    ];
    for (const [tab, on] of tabs) {
      tab.classList.toggle("is-active", on);
      tab.setAttribute("aria-selected", String(on));
    }
  }

  function hintItem(icon: Node | null, label: string): HTMLElement {
    const item = document.createElement("span");
    item.className = "big-hint-item";
    if (icon) item.append(icon);
    if (label) item.append(document.createTextNode(` ${label}`));
    return item;
  }

  // The footer reads like the Steam one: the button glyph first, then what it
  // does. The runtime owns the drawn glyph, so both surfaces stay in step.
  // The tabs stay out of it: the shoulder symbols in the top bar own them.
  function setHints(): void {
    // The tabs are bracketed by the shoulder glyphs that change them.
    shoulderLeft.replaceChildren(shoulderIcon("left"));
    shoulderRight.replaceChildren(shoulderIcon("right"));
    const hints: [Node, string][] = viewMode === "grid"
      ? [[padIcon("accept"), t("Select")], [padIcon("options"), t("Menu")], [padIcon("back"), t("Back")]]
      : [[padIcon("accept"), t("Select")], [padIcon("view"), t("View")],
        [padIcon("options"), t("Menu")], [padIcon("back"), t("Back")]];
    hintKeys.replaceChildren(...hints.map(([icon, label]) => hintItem(icon, label)));
  }

  const menuController = createBigPictureMenu({
    panel: menu,
    actions: menuActions,
    button: menuButton,
    isScreenActive: () => active,
    trailersEnabled: () => trailersShown,
    onTrailerToggle() {
      trailersShown = !trailersShown;
      updateTrailer();
    },
    onHintsChanged: setHints,
    onSettings: options.onSettings,
    onExit() { void close(); },
  });
  const details = createBigPictureDetails({
    root,
    play,
    video,
    isActive: () => active,
    isCurrentGame: (id) => selected()?.id === id,
    updateTrailer,
    highlight,
  });

  /** stepTab walks the four tabs for L1/R1, the way the Steam client does. */
  function stepTab(delta: number): void {
    const order = [viewRecent, viewGrid, viewInstalled, viewFavorites];
    const views: ["recent" | "grid", BigPictureFilter][] = [["recent", "all"], ["grid", "all"], ["grid", "installed"], ["grid", "favorites"]];
    const current = order.indexOf(activeTab());
    const next = (current + delta + order.length) % order.length;
    setView(views[next][0], views[next][1]);
  }

  function setView(next: "recent" | "grid", nextFilter: BigPictureFilter = "all", focusPlay = false): void {
    viewMode = next;
    filter = nextFilter;
    // Changing tabs starts a clean list; the search text belongs to the
    // overlay, so it never outlives it.
    if (!searchOpen && query) {
      query = "";
      searchInput.value = "";
    }
    root.classList.toggle("is-grid", next === "grid");
    gridPanel.hidden = next !== "grid";
    syncTabs();
    setHints();
    highlighted = null;
    const keepID = selected()?.id ?? "";
    void refreshList(keepID).then(() => {
      if (!active || options.useExternalView?.()) return;
      if (focusPlay && next === "recent" && focusActions()) return;
      if (next === "grid") (currentItems()[index] ?? gridCards).focus({ preventScroll: true });
      else currentItems()[index]?.focus({ preventScroll: true });
    });
  }

  // The on-screen keyboard is the runtime component in its default skin; this
  // theme colours it through its own stylesheet.
  const keyboard = createKeyboard({
    root: keyboardRoot,
    input: searchInput,
    toggle: keyboardToggle,
    onChange(value) {
      query = value;
      highlighted = null;
      refreshList(selected()?.id ?? "");
    },
    onSubmit() {
      submitSearch();
    },
    // The explicit close path (B on the keyboard, or the toggle) ends the
    // search: a filtered library behind a closed overlay is a query the user
    // can no longer see or clear. Enter does not go through here; it hides the
    // keys silently.
    onClose() {
      if (searchOpen) closeSearch();
    },
  });

  function openSearch(): void {
    if (searchOpen) return;
    searchPicking = false;
    // The keyboard only covers the lower part of the window if the results are
    // in the grid; the shelf would sit behind it.
    if (viewMode !== "grid") {
      searchReturn = { mode: viewMode, filter };
      setView("grid", filter);
    }
    searchOpen = true;
    searchOverlay.hidden = false;
    root.classList.add("is-search");
    searchToggle.classList.add("is-active");
    searchInput.value = "";
    query = "";
    keyboard.show();
    searchInput.focus({ preventScroll: true });
    searchInput.select();
  }

  function closeSearch(): void {
    if (!searchOpen) return;
    searchOpen = false;
    searchPicking = false;
    keyboard.hide();
    searchOverlay.hidden = true;
    root.classList.remove("is-search");
    searchToggle.classList.remove("is-active");
    searchInput.value = "";
    query = "";
    const back = searchReturn;
    searchReturn = null;
    if (back) setView(back.mode, back.filter);
    else refreshList(selected()?.id ?? "");
    highlighted?.focus({ preventScroll: true });
  }

  /**
   * submitSearch is Enter: it folds the on-screen keyboard away, keeps the
   * search open with its text and results, and hands the pad to the results so
   * the user can pick a game. Closing stays an explicit gesture.
   */
  function submitSearch(): void {
    keyboard.hide(true);
    if (!games.length) {
      searchPicking = false;
      searchInput.focus({ preventScroll: true });
      return;
    }
    searchPicking = true;
    index = Math.min(index, games.length - 1);
    render();
    (currentItems()[index] ?? gridCards).focus({ preventScroll: true });
  }

  /** pickSearchResult ends the search on the chosen game: the filter must not
   *  outlive the overlay, and the game page is what the user picked. */
  function pickSearchResult(): void {
    const game = games[index];
    if (!game || !searchPicking) return;
    searchOpen = false;
    searchPicking = false;
    keyboard.hide(true);
    searchOverlay.hidden = true;
    root.classList.remove("is-search");
    searchToggle.classList.remove("is-active");
    searchInput.value = "";
    query = "";
    // The chosen card is still the selected one, so the view swap keeps it.
    setView("recent", "all", true);
  }

  function moveCaret(step: number): void {
    const current = searchInput.selectionStart ?? searchInput.value.length;
    const next = Math.max(0, Math.min(searchInput.value.length, current + step));
    searchInput.setSelectionRange(next, next);
  }

  function highlight(): void {
    const item = currentItems()[index];
    if (!item || item === highlighted) return;
    const moveFocus = document.activeElement === highlighted;
    highlighted?.classList.remove("is-selected");
    highlighted?.removeAttribute("aria-current");
    if (highlighted) highlighted.tabIndex = -1;
    item.classList.add("is-selected");
    item.setAttribute("aria-current", "true");
    item.tabIndex = 0;
    highlighted = item;
    position.textContent = `${index + 1} / ${games.length}`;
    revealSelected(item);
    if (moveFocus) item.focus({ preventScroll: true });
  }

  function animateScroll(target: HTMLElement, axis: "x" | "y", end: number): void {
    if (!options.motionEnabled?.()) {
      if (scrollFrame) cancelAnimationFrame(scrollFrame);
      scrollFrame = 0;
      scrollMotion = null;
      const property = axis === "x" ? "scrollLeft" : "scrollTop";
      target[property] = end;
      return;
    }
    if (scrollMotion?.target === target && scrollMotion.axis === axis) {
      scrollMotion.end = end;
    } else {
      if (scrollFrame) cancelAnimationFrame(scrollFrame);
      scrollMotion = { target, axis, end, lastFrame: performance.now() };
    }
    if (scrollFrame) return;
    const tick = (now: number) => {
      const motion = scrollMotion;
      if (!motion) { scrollFrame = 0; return; }
      const property = motion.axis === "x" ? "scrollLeft" : "scrollTop";
      const elapsed = Math.max(1, now - motion.lastFrame);
      motion.lastFrame = now;
      const progress = 1 - Math.exp(-elapsed / 60);
      const current = motion.target[property];
      const remaining = motion.end - current;
      if (Math.abs(remaining) < .7) {
        motion.target[property] = motion.end;
        scrollFrame = 0;
        scrollMotion = null;
        return;
      }
      motion.target[property] = current + remaining * progress;
      scrollFrame = requestAnimationFrame(tick);
    };
    scrollFrame = requestAnimationFrame(tick);
  }

  function revealSelected(item: HTMLElement): void {
    if (viewMode === "recent") {
      const end = carousel.scrollLeft + item.getBoundingClientRect().left - carousel.getBoundingClientRect().left
        + item.offsetWidth / 2 - carousel.clientWidth / 2;
      animateScroll(carousel, "x", Math.max(0, Math.min(end, carousel.scrollWidth - carousel.clientWidth)));
      return;
    }
    const top = gridPanel.scrollTop + item.getBoundingClientRect().top - gridPanel.getBoundingClientRect().top;
    const bottom = top + item.offsetHeight;
    const visibleTop = gridPanel.scrollTop;
    const visibleBottom = visibleTop + gridPanel.clientHeight;
    if (top < visibleTop || bottom > visibleBottom) {
      const end = top - (gridPanel.clientHeight - item.offsetHeight) / 2;
      animateScroll(gridPanel, "y", Math.max(0, Math.min(end, gridPanel.scrollHeight - gridPanel.clientHeight)));
    } else if (scrollFrame) {
      cancelAnimationFrame(scrollFrame);
      scrollFrame = 0;
      scrollMotion = null;
    }
  }

  function render(): void {
    if (menuController.isOpen()) menuController.render();
    details.render(selected(), games.length === 0);
  }

  function scheduleSelectionRender(): void {
    window.clearTimeout(selectionRenderTimer);
    const id = selected()?.id || "";
    selectionRenderTimer = window.setTimeout(() => {
      selectionRenderTimer = 0;
      if ((selected()?.id || "") === id) render();
    }, 50);
  }

  function flushSelectionRender(): void {
    window.clearTimeout(selectionRenderTimer);
    selectionRenderTimer = 0;
    render();
  }

  function move(delta: number): void {
    if (games.length === 0) {
      return;
    }
    index = (index + delta + games.length) % games.length;
    highlight();
    scheduleSelectionRender();
  }

  function movePage(direction: number): void {
    const itemWidth = (highlighted?.offsetWidth ?? 105) + 12;
    const step = viewMode === "grid"
      ? gridColumns(gridCards) * 2
      : Math.max(1, Math.floor(carousel.clientWidth / itemWidth) - 1);
    index = Math.max(0, Math.min(games.length - 1, index + direction * step));
    highlight();
    scheduleSelectionRender();
  }

  function launch(): void {
    menuController.close(false);
    const game = selected();
    if (game && canLaunch(game)) {
      onLaunch(game);
    }
  }

  function actionButtons(): HTMLButtonElement[] {
    // Only Play sits beside the game; every other action lives in the drawer.
    return [play].filter((button) => !button.disabled);
  }

  function focusActions(): boolean {
    const [first] = actionButtons();
    first?.focus({ preventScroll: true });
    return Boolean(first);
  }

  function moveHorizontally(offset: number): void {
    const buttons = actionButtons();
    const current = buttons.findIndex((button) => button === document.activeElement);
    if (current < 0) {
      move(offset);
      return;
    }
    buttons[(current + offset + buttons.length) % buttons.length]?.focus({ preventScroll: true });
  }

  /** handleSearchAction owns the search overlay: the field keeps the caret, the
   *  runtime keyboard owns its own walk, and B steps out one level at a time. */
  function handleSearchAction(action: InputAction): boolean {
    if (!searchOpen) return false;
    const focused = document.activeElement as HTMLElement | null;
    // Picking runs the grid, not the overlay: Enter hid the keys and put the
    // pad on the results, so a press chooses a game and B steps back to the
    // field before it ends the search.
    if (searchPicking && focused && gridCards.contains(focused)) {
      if (action === "left" || action === "right" || action === "up" || action === "down") {
        moveGrid(action);
        return true;
      }
      if (action === "accept") {
        pickSearchResult();
        return true;
      }
      if (action === "back" || action === "cancel") {
        searchPicking = false;
        searchInput.focus({ preventScroll: true });
        return true;
      }
      if (action === "menu") {
        searchPicking = false;
        menuController.open();
        return true;
      }
    }
    const inKeys = keyboard.visible() && focused !== searchInput && focused !== keyboardToggle;
    if (inKeys && keyboard.handleAction(action)) return true;

    if (action === "back" || action === "cancel") {
      if (keyboard.visible()) keyboard.hide();
      else closeSearch();
      return true;
    }
    if (action === "accept") {
      if (focused === searchInput) {
        if (keyboard.visible()) keyboard.focusFirst();
        else keyboard.show();
        return true;
      }
      focused?.click();
      return true;
    }
    if (focused === searchInput) {
      if (action === "left") moveCaret(-1);
      else if (action === "right") moveCaret(1);
      else if (action === "down") {
        if (keyboard.visible()) keyboard.focusFirst();
        else keyboardToggle.focus({ preventScroll: true });
      }
      return true;
    }
    if (focused === keyboardToggle) {
      if (action === "up") searchInput.focus({ preventScroll: true });
      else if (action === "down") keyboard.focusFirst();
    }
    return true;
  }

  /** The tabs stay out of the directional walk: L1/R1 own them. Up from the
   *  page lands on the action icons at the right of the bar. */
  function topControls(): HTMLButtonElement[] {
    return [searchToggle, notifications, menuButton];
  }

  function activeTab(): HTMLButtonElement {
    if (viewMode !== "grid") return viewRecent;
    if (filter === "installed") return viewInstalled;
    if (filter === "favorites") return viewFavorites;
    return viewGrid;
  }

  function focusTopEntry(): void {
    topControls()[0]?.focus({ preventScroll: true });
  }

  function focusBelowTop(): void {
    if (viewMode === "grid") {
      (currentItems()[index] ?? gridCards).focus({ preventScroll: true });
      return;
    }
    // A game that cannot launch has no Play row to land on, so down goes to
    // the shelf itself.
    if (!focusActions()) highlighted?.focus({ preventScroll: true });
  }

  function moveGrid(direction: Direction): void {
    const total = games.length;
    if (!total) return;
    let next: number;
    if (direction === "left" || direction === "right") {
      // Left and right walk the row and continue onto the neighbour row, the
      // way the Steam library does.
      next = index + (direction === "left" ? -1 : 1);
      if (next < 0 || next >= total) return;
    } else {
      next = stepGrid(index, total, gridColumns(gridCards), direction);
      if (next < 0) return;
    }
    index = next;
    highlight();
    scheduleSelectionRender();
    highlighted?.focus({ preventScroll: true });
  }

  // One action stream for the pad and the keyboard, from the shared runtime.
  // Every zone of the screen is reachable: top bar, page actions, shelf, grid,
  // the search overlay, and the side panel. B steps out one layer at a time.
  function handleAction(action: InputAction): void {
    if (!active) return;
    // A dialog on top keeps the pad: B closes it instead of leaving it open.
    const dialog = document.querySelector<HTMLDialogElement>("dialog[open]");
    if (dialog) {
      if (action === "back" || action === "cancel") dialog.close();
      return;
    }
    if (handleSearchAction(action)) return;
    if (menuController.isOpen()) {
      const list = menuController.items();
      const at = list.indexOf(document.activeElement as HTMLButtonElement);
      const step = action === "up" || action === "left" ? -1
        : action === "down" || action === "right" ? 1 : 0;
      if (step) list[(Math.max(0, at) + step + list.length) % list.length]?.focus({ preventScroll: true });
      if (action === "accept") (list[at] ?? list[0])?.click();
      if (action === "back" || action === "cancel" || action === "menu") menuController.close();
      return;
    }
    if (action === "menu") {
      flushSelectionRender();
      menuController.open();
      return;
    }
    if (action === "view") {
      setView(viewMode === "grid" ? "recent" : "grid");
      return;
    }
    if (action === "leftShoulder") {
      stepTab(-1);
      return;
    }
    if (action === "rightShoulder") {
      stepTab(1);
      return;
    }

    const focused = document.activeElement as HTMLElement | null;
    if (focused?.closest(".big-top")) {
      if (action === "left") moveFocus(topControls(), -1, { current: focused });
      else if (action === "right") moveFocus(topControls(), 1, { current: focused });
      else if (action === "down") focusBelowTop();
      else if (action === "back" || action === "cancel") focusBelowTop();
      else if (action === "accept") (focused as HTMLButtonElement).click();
      return;
    }

    if (viewMode === "grid") {
      if (action === "accept") {
        // A card opens the game page, the way the Steam client does; the Play
        // button on that page is what starts the game.
        setView("recent", "all", true);
        return;
      }
      if (action === "up" && (index < gridColumns(gridCards) || focused === gridCards)) {
        focusTopEntry();
        return;
      }
      if (action === "left") moveGrid("left");
      else if (action === "right") moveGrid("right");
      else if (action === "up") moveGrid("up");
      else if (action === "down") moveGrid("down");
      else if (action === "back" || action === "cancel") {
        setView("recent");
        highlighted?.focus({ preventScroll: true });
      }
      return;
    }

    const inShelf = Boolean(focused && carousel.contains(focused));
    const inActions = actionButtons().includes(focused as HTMLButtonElement);
    if (action === "left" || action === "right") {
      moveHorizontally(action === "left" ? -1 : 1);
    } else if (action === "up") {
      // An unavailable game leaves the Play button disabled, so up from the
      // shelf goes straight to the action icons instead of stopping nowhere.
      if (inShelf) {
        if (!focusActions()) focusTopEntry();
      } else if (inActions) focusTopEntry();
    } else if (action === "down") {
      if (inShelf) return;
      highlighted?.focus({ preventScroll: true });
    } else if (action === "accept") {
      if (inShelf) focusActions();
      else if (inActions) {
        flushSelectionRender();
        (focused as HTMLButtonElement).click();
      }
      else launch();
    } else if (action === "back" || action === "cancel") {
      void close();
      return;
    }
    if (action === "options" && !sound.hidden) sound.click();
  }

  function onKeyDown(event: KeyboardEvent): void {
    if (!active || document.querySelector("dialog[open]")) return;
    // Typing in the search field must not move the shelf or open a game.
    if (event.target === searchInput) {
      if (event.key === "Escape") {
        event.preventDefault();
        closeSearch();
      }
      return;
    }
    // Escape is not read here: the shared poller turns it into `cancel`, and
    // handling it twice would close the search and the screen in one press.
    // Only the text field, which the poller ignores while typing, needs it.
    if (searchOpen) return;
    if (menuController.isOpen()) {
      if (event.key === "Tab") {
        const list = menuController.items();
        const at = list.indexOf(document.activeElement as HTMLButtonElement);
        event.preventDefault();
        if (list.length) list[(at + (event.shiftKey ? -1 : 1) + list.length) % list.length]?.focus({ preventScroll: true });
      }
      return;
    }
    switch (event.key) {
      case "Tab": {
        const controls = [viewRecent, viewGrid, viewInstalled, viewFavorites, searchToggle, notifications, sound, menuButton, ...actionButtons(), highlighted].filter((control): control is HTMLElement =>
          Boolean(control && !control.hidden && !(control instanceof HTMLButtonElement && control.disabled)));
        const current = controls.indexOf(document.activeElement as HTMLElement);
        const offset = event.shiftKey ? -1 : 1;
        const next = current < 0 ? (event.shiftKey ? controls.length - 1 : 0) : (current + offset + controls.length) % controls.length;
        event.preventDefault();
        controls[next]?.focus({ preventScroll: true });
        break;
      }
      case "Home":
        event.preventDefault();
        index = 0;
        render();
        break;
      case "End":
        event.preventDefault();
        index = Math.max(0, games.length - 1);
        render();
        break;
      case "PageUp":
      case "PageDown":
        event.preventDefault();
        movePage(event.key === "PageUp" ? -1 : 1);
        break;
      case "Enter":
      case " ":
        // The accept action clicks a focused control, so block the browser's
        // own click to keep one press from firing twice.
        if (event.target instanceof HTMLButtonElement && root.contains(event.target)) event.preventDefault();
        break;
    }
  }

  function onItemClick(event: MouseEvent): void {
    const target = (event.target as HTMLElement).closest<HTMLElement>("[data-index]");
    if (!target) return;
    const next = Number(target.dataset.index);
    if (Number.isInteger(next) && next >= 0 && next < games.length) {
      index = next;
      // In the library, picking a game goes back to its page with that game
      // selected; the shelf keeps the plain selection walk.
      if (viewMode === "grid") {
        setView("recent");
        highlighted?.focus({ preventScroll: true });
        return;
      }
      render();
    }
  }

  function onItemDoubleClick(event: MouseEvent): void {
    if ((event.target as HTMLElement).closest<HTMLElement>("[data-index]")) launch();
  }

  async function close(): Promise<void> {
    if (!active || closing) {
      return;
    }
    window.clearTimeout(selectionRenderTimer);
    selectionRenderTimer = 0;
    closing = true;
    if (scrollFrame) cancelAnimationFrame(scrollFrame);
    scrollFrame = 0;
    scrollMotion = null;
    // Cover the window first. The same sequence is used by Escape, the gamepad
    // B button, the Playnux exit control, and an action from a theme, so no path
    // exposes the library for one frame before the screen is gone.
    await options.beforeClose?.().catch(() => undefined);
    menuController.close(false);
    active = false;
    details.clear();
    clearArtworkItems(carousel);
    clearArtworkItems(gridCards);
    highlighted = null;
    root.classList.remove("is-open");
    root.classList.remove("is-grid");
    gridPanel.hidden = true;
    root.setAttribute("aria-hidden", "true");
    video.stop();
    searchOpen = false;
    searchReturn = null;
    searchOverlay.hidden = true;
    root.classList.remove("is-search");
    searchToggle.classList.remove("is-active");
    keyboard.hide();
    window.clearInterval(clockTimer);
    clockTimer = 0;
    document.removeEventListener("keydown", onKeyDown);
    await cancelPreparedOpen();
    document.title = "Playnux";
    onExit?.();
    restoreFocus?.focus({ preventScroll: true });
    restoreFocus = null;
    options.afterClose?.();
    closing = false;
  }

  async function open(nextGames: Game[], selectedID = ""): Promise<void> {
    if (active || closing) {
      return;
    }
    restoreFocus = document.activeElement instanceof HTMLElement ? document.activeElement : null;
    await prepareOpen();
    menuController.close(false);
    games = [...nextGames];
    query = "";
    searchInput.value = "";
    active = true;
    if (!options.useExternalView?.()) {
      root.classList.add("is-open");
      root.setAttribute("aria-hidden", "false");
      document.addEventListener("keydown", onKeyDown);
      updateClock();
      clockTimer = window.setInterval(updateClock, 1000);
      root.classList.toggle("is-grid", viewMode === "grid");
      gridPanel.hidden = viewMode !== "grid";
      syncTabs();
      setHints();
      await refreshList(selectedID);
      (highlighted ?? menuButton).focus({ preventScroll: true });
    }
    options.onEnter?.();
  }

  async function prepareOpen(): Promise<void> {
    // The public theme runtime owns presentation only. Native fullscreen is
    // handled by the host when it opens the built-in Big Picture surface.
  }

  async function cancelPreparedOpen(): Promise<void> {

  }

  function setGames(nextGames: Game[]): void {
    const currentID = selected()?.id || "";
    const focusedGame = active && (
      carousel.contains(document.activeElement) || gridCards.contains(document.activeElement)
    );
    void refreshList(currentID).then(() => {
      if (active && !options.useExternalView?.()) {
        // The clock interval already runs while Big Picture is open; refreshing
        // the list must not start a second one.
        updateClock();
        if (focusedGame) {
          // Replacing the cards clears the old node and the highlighted reference.
          // Restore the visible selection as both the focus target and the visual focus state.
          highlight();
          (currentItems()[index] ?? menuButton).focus({ preventScroll: true });
        }
      }
    });
  }

  menuButton.addEventListener("click", () => {
    if (menuController.isOpen()) menuController.close();
    else menuController.open();
  });
  menu.addEventListener("click", (event) => {
    if (event.target === menu) menuController.close();
  });
  play.addEventListener("click", launch);
  notifications.addEventListener("click", () => options.onNotifications?.());
  shoulderLeft.addEventListener("click", () => stepTab(-1));
  shoulderRight.addEventListener("click", () => stepTab(1));
  carousel.addEventListener("click", onItemClick);
  carousel.addEventListener("dblclick", onItemDoubleClick);
  gridCards.addEventListener("click", onItemClick);
  viewRecent.addEventListener("click", () => setView("recent"));
  viewGrid.addEventListener("click", () => setView("grid", "all"));
  viewInstalled.addEventListener("click", () => setView("grid", "installed"));
  viewFavorites.addEventListener("click", () => setView("grid", "favorites"));
  searchToggle.addEventListener("click", openSearch);
  keyboardToggle.addEventListener("click", () => keyboard.show());
  // The X is gone from the entry: the search closes from B/Escape, the
  // keyboard toggle, or a click outside the panel.
  searchOverlay.addEventListener("click", (event) => {
    if (event.target === searchOverlay) closeSearch();
  });
  searchInput.addEventListener("input", () => {
    query = searchInput.value;
    searchPicking = false;
    highlighted = null;
    refreshList(selected()?.id ?? "");
  });
  searchInput.addEventListener("keydown", (event) => {
    if (event.key === "Enter") {
      event.preventDefault();
      submitSearch();
    }
  });

  // The gamepad and the arrow keys share one poller. It stays alive for the
  // whole session and only emits while the screen is up.
  createInput({
    isActive: () => active && !options.useExternalView?.(),
    onAction: handleAction,
    onRepeat: handleAction,
  });

  setScheme(bridge().preferences.get("bp_controller", ""));

  return {
    prepareOpen,
    cancelPreparedOpen,
    open,
    close,
    isOpen: () => active,
    setGames,
  };
}
