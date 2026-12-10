import { fetchCompatibility } from "./compatibility";
import { protonFromCompatibility } from "../plugins/protondb";
import { t } from "../i18n";
import { Window } from "@wailsio/runtime";
import type { Game } from "../../bindings/github.com/playnux/core/models/models";
import {
  canLaunch,
  formatPlaytime,
  formatSize,
  initials,
  launchBlockReason,
  lastPlayedLabel,
  plainText,
  releaseYear,
  sourceLabel,
} from "../shared/format";
import { backgroundTrailer } from "./media";
import { setArtworkImage } from "../shared/artwork-images";
import { EMPTY_PAD, readPad, type PadState } from "./gamepad";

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
  onExit?: () => void;
  onEnter?: () => void;
  /** The host fades its own cover in before the screen disappears. */
  beforeClose?: () => Promise<void>;
  /** The host removes the cover after the library is visible again. */
  afterClose?: () => void;
  useExternalView?: () => boolean;
  onError: (error: unknown) => void;
}

export interface BigPictureController {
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
  const { root, onLaunch, onExit, onError, trailersEnabled } = options;
  const background = element<HTMLImageElement>(root, "#big-bg");
  const logo = element<HTMLImageElement>(root, "#big-logo");
  const title = element<HTMLElement>(root, "#big-title");
  const meta = element<HTMLElement>(root, "#big-meta");
  const compatibility = element<HTMLElement>(root, "#big-compatibility");
  let compatibilityTimer = 0;
  let compatibilityGame = "";
  const source = element<HTMLElement>(root, "#big-source");
  const play = element<HTMLButtonElement>(root, "#big-play");
  const properties = element<HTMLButtonElement>(root, "#big-properties");
  const settings = element<HTMLButtonElement>(root, "#big-settings");
  const sound = element<HTMLButtonElement>(root, "#big-trailer-sound");
  const video = backgroundTrailer(element(root, "#big-video"), sound, true);
  const carousel = element<HTMLElement>(root, "#big-carousel");
  const gridPanel = element<HTMLElement>(root, "#big-grid");
  const gridCards = element<HTMLElement>(root, "#big-grid-cards");
  const viewRecent = element<HTMLButtonElement>(root, "#big-view-recent");
  const viewGrid = element<HTMLButtonElement>(root, "#big-view-grid");
  const position = element<HTMLElement>(root, "#big-position");
  const closeButton = element<HTMLButtonElement>(root, "#big-close");
  const hintKeys = element<HTMLElement>(root, "#big-hint-keys");
  const menu = element<HTMLElement>(root, "#big-menu");
  const menuButton = element<HTMLButtonElement>(root, "#big-menu-open");
  const menuTitle = element<HTMLElement>(root, "#big-menu-title");
  const menuActions = element<HTMLElement>(root, "#big-menu-actions");
  const status = element<HTMLElement>(root, "#big-status");
  const cover = element<HTMLImageElement>(root, "#big-cover");
  const coverBox = element<HTMLElement>(root, ".big-cover");
  const description = element<HTMLElement>(root, "#big-description");
  const stats = element<HTMLElement>(root, "#big-stats");
  const facts = element<HTMLElement>(root, "#big-facts");


  let active = false;
  let viewMode: "recent" | "grid" = "recent";
  let menuVisible = false;
  let changingFullscreen = false;
  let restoreWindow = false;
  let games: Game[] = [];
  let index = 0;
  let padTimer = 0;
  let clockTimer = 0;
  const clock = element<HTMLTimeElement>(root, "#big-clock");

  function updateClock(): void {
    const now = new Date();
    clock.dateTime = now.toISOString();
    clock.textContent = now.toLocaleTimeString(document.documentElement.lang || undefined, { hour: "numeric", minute: "2-digit" });
  }
  let lastPad: PadState = { ...EMPTY_PAD };
  let highlighted: HTMLElement | null = null;
  let restoreFocus: HTMLElement | null = null;
  let closing = false;

  function selected(): Game | null {
    return games[index] || null;
  }

  function updateTrailer(): void {
    video.set(selected(), active && trailersEnabled());
  }

  document.addEventListener("visibilitychange", updateTrailer);
  document.addEventListener("playnux:media-visibility", updateTrailer);

  function artworkCover(game: Game, className: string, onLoad?: () => void): HTMLElement {
    const cover = document.createElement("div");
    cover.className = className;
    cover.textContent = initials(game.name);
    if (game.cover_image) {
      const image = document.createElement("img");
      image.alt = "";
      image.loading = "lazy";
      image.decoding = "async";
      image.addEventListener("load", () => onLoad?.(), { once: true });
      setArtworkImage(image, game.cover_image, devicePixelRatio > 2 ? "carousel-hd" : "carousel");
      cover.append(image);
    }
    return cover;
  }

  function renderCarousel(): void {
    const items = games.map((game, itemIndex) => {
      const button = document.createElement("button");
      button.type = "button";
      button.className = "big-item";
      button.dataset.index = String(itemIndex);
      button.setAttribute("aria-label", game.name);
      button.title = game.name;
      button.tabIndex = -1;

      const label = document.createElement("span");
      label.textContent = game.name;
      button.append(artworkCover(game, "big-item-cover", () => button.classList.add("has-cover")), label);
      return button;
    });
    carousel.replaceChildren(...items);
    highlighted = null;
  }

  // The Library view shows every game as a poster grid instead of the shelf.
  function renderGrid(): void {
    const items = games.map((game, itemIndex) => {
      const button = document.createElement("button");
      button.type = "button";
      button.className = "big-grid-item";
      button.dataset.index = String(itemIndex);
      button.setAttribute("aria-label", game.name);
      button.title = game.name;
      button.tabIndex = -1;

      const label = document.createElement("span");
      label.textContent = game.name;
      button.append(artworkCover(game, "big-grid-cover", () => button.classList.add("has-cover")), label);
      return button;
    });
    gridCards.replaceChildren(...items);
    highlighted = null;
  }

  function currentItems(): HTMLElement[] {
    return viewMode === "grid"
      ? [...gridCards.children] as HTMLElement[]
      : [...carousel.children] as HTMLElement[];
  }

  function gridColumns(): number {
    return Math.max(1, getComputedStyle(gridCards).gridTemplateColumns.split(" ").filter(Boolean).length);
  }

  function setView(next: "recent" | "grid"): void {
    viewMode = next;
    root.classList.toggle("is-grid", next === "grid");
    gridPanel.hidden = next !== "grid";
    viewRecent.classList.toggle("is-active", next === "recent");
    viewGrid.classList.toggle("is-active", next === "grid");
    viewRecent.setAttribute("aria-selected", String(next === "recent"));
    viewGrid.setAttribute("aria-selected", String(next === "grid"));
    hintKeys.textContent = next === "grid"
      ? t("← → ↑ ↓ Browse · Enter Select · B Back")
      : t("← → Browse · ↑ Actions · ☰ Menu · A Select · B Exit");
    highlighted = null;
    render();
    if (next === "grid") (highlighted ?? gridCards).focus({ preventScroll: true });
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
    item.scrollIntoView({ behavior: "instant", block: "nearest", inline: viewMode === "grid" ? "nearest" : "center" });
    if (moveFocus) item.focus({ preventScroll: true });
  }

  function updateCompatibility(game: Game | null): void {
    const id = game?.id ?? "";
    if (id === compatibilityGame) return;
    compatibilityGame = id;
    window.clearTimeout(compatibilityTimer);
    compatibility.hidden = true;
    if (!game) return;
    compatibilityTimer = window.setTimeout(() => {
      void fetchCompatibility(game).then((payload) => {
        if (!active || compatibilityGame !== id) return;
        const proton = protonFromCompatibility(payload);
        const tier = proton?.tier;
        if (!tier || !proton.available) return;
        const saved = payload.blocks?.find((block) => block.plugin_id === "protondb")?.stale;
        compatibility.textContent = saved ? t("ProtonDB · {0} (saved)", tier) : `ProtonDB · ${tier}`;
        compatibility.hidden = false;
      }).catch(() => undefined);
    }, 350);
  }

  function menuItems(): HTMLButtonElement[] {
    return [...menuActions.querySelectorAll<HTMLButtonElement>("button")];
  }

  function closeMenu(restoreFocus = true): void {
    if (!menuVisible) return;
    menuVisible = false;
    menu.hidden = true;
    menuButton.setAttribute("aria-expanded", "false");
    if (restoreFocus && active) menuButton.focus({ preventScroll: true });
  }

  function renderMenu(): void {
    const game = selected();
    menuTitle.textContent = game?.name ?? "";
    if (!game) {
      menuActions.replaceChildren();
      return;
    }
    const items: HTMLButtonElement[] = [];
    const add = (glyph: string, label: string, run: () => void): void => {
      const button = document.createElement("button");
      button.type = "button";
      button.className = "big-menu-item";
      button.setAttribute("role", "menuitem");
      const icon = document.createElement("span");
      icon.className = "big-menu-icon";
      icon.textContent = glyph;
      icon.setAttribute("aria-hidden", "true");
      const text = document.createElement("span");
      text.textContent = label;
      button.append(icon, text);
      button.addEventListener("click", () => {
        closeMenu(false);
        run();
      });
      items.push(button);
    };
    if (canLaunch(game)) add("▶", t("Play"), launch);
    else if (!game.is_installed && options.canInstall?.(game)) {
      add("⬇", t("Install"), () => options.onInstall?.(game));
    }
    add("⚙", t("Properties"), () => options.onProperties(game));
    if (game.is_installed && options.canUninstall?.(game)) {
      add("−", t("Uninstall"), () => options.onUninstall?.(game));
    }
    if (!sound.hidden) add("♪", t("Trailer sound"), () => sound.click());
    add("✕", t("Exit Big Picture"), () => void close());
    menuActions.replaceChildren(...items);
  }

  function openMenu(): void {
    if (!selected() || menuVisible) return;
    menuVisible = true;
    renderMenu();
    menu.hidden = false;
    menuButton.setAttribute("aria-expanded", "true");
    menuItems()[0]?.focus({ preventScroll: true });
  }

  function renderStatus(game: Game | null): void {
    status.textContent = !game ? ""
      : game.is_installed ? t("Installed on this PC") : t("Not installed on this PC");
  }

  function definitionList(entries: [string, string][]): DocumentFragment {
    const fragment = document.createDocumentFragment();
    for (const [label, value] of entries) {
      if (!value) continue;
      const row = document.createElement("div");
      const term = document.createElement("dt");
      const definition = document.createElement("dd");
      term.textContent = label;
      definition.textContent = value;
      row.append(term, definition);
      fragment.append(row);
    }
    return fragment;
  }

  // Big Picture shows the same facts as the details page: a short stat strip
  // beside the play button and the store sheet under the artwork.
  function renderSheet(game: Game | null): void {
    stats.replaceChildren(definitionList(!game ? [] : [
      [t("Last played"), lastPlayedLabel(game.last_activity)],
      [t("Time played"), formatPlaytime(game.playtime)],
      [t("Size"), formatSize(game.install_size)],
    ]));
    facts.replaceChildren(definitionList(!game ? [] : [
      [t("Release"), releaseYear(game)],
      [t("Developers"), (game.developers ?? []).join(", ")],
      [t("Publishers"), (game.publishers ?? []).join(", ")],
      [t("Genres"), (game.genres ?? []).join(", ")],
      [t("Platforms"), (game.platforms ?? []).join(", ")],
    ]));
    description.textContent = !game ? "" : plainText(game.description);
    const artwork = game?.cover_image ?? "";
    coverBox.hidden = !artwork;
    if (artwork) setArtworkImage(cover, artwork, "cover");
    else cover.removeAttribute("src");
  }

  function render(): void {
    const game = selected();
    updateCompatibility(game);
    renderStatus(game);
    renderSheet(game);
    if (menuVisible) renderMenu();
    if (!game) {
      title.textContent = t("Your library is empty");
      meta.textContent = "";
      source.textContent = "";
      play.disabled = properties.disabled = true;
      position.textContent = "";
      background.removeAttribute("src");
      logo.hidden = true;
      facts.replaceChildren();
      stats.replaceChildren();
      description.textContent = "";
      coverBox.hidden = true;
      cover.removeAttribute("src");
      video.stop();
      return;
    }

    document.title = `${game.name} — Playnux Fullscreen`;
    const backdrop = game.background_image || game.cover_image || "";
    if (backdrop) {
      setArtworkImage(background, backdrop, "big-banner");
    } else {
      background.removeAttribute("src");
    }
    background.alt = "";

    title.textContent = game.name;
    logo.hidden = true;
    title.hidden = false;
    if (game.logo_image) {
      setArtworkImage(logo, game.logo_image, "logo-hd");
      void logo.decode().then(() => {
        if (selected()?.id !== game.id || !active) return;
        logo.hidden = false;
        title.hidden = true;
      }).catch(() => undefined);
    } else {
      logo.removeAttribute("src");
    }
    source.textContent = sourceLabel(game);

    const metaParts = [
      releaseYear(game),
      formatPlaytime(game.playtime),
      lastPlayedLabel(game.last_activity),
      ...(Array.isArray(game.genres) ? game.genres.slice(0, 2) : []),
    ].filter(Boolean);
    meta.textContent = metaParts.join("  ·  ");

    properties.disabled = false;
    play.disabled = !canLaunch(game);
    play.title = canLaunch(game) ? t("Play {0}", game.name) : launchBlockReason(game);
    play.textContent = canLaunch(game) ? t("▶  PLAY") : t("UNAVAILABLE");

    updateTrailer();
    highlight();
  }

  function move(delta: number): void {
    if (games.length === 0) {
      return;
    }
    index = (index + delta + games.length) % games.length;
    render();
  }

  function movePage(direction: number): void {
    const itemWidth = (highlighted?.offsetWidth ?? 105) + 12;
    const step = viewMode === "grid"
      ? gridColumns() * 2
      : Math.max(1, Math.floor(carousel.clientWidth / itemWidth) - 1);
    index = Math.max(0, Math.min(games.length - 1, index + direction * step));
    render();
  }

  function launch(): void {
    closeMenu(false);
    const game = selected();
    if (game && canLaunch(game)) {
      onLaunch(game);
    }
  }

  function actionButtons(): HTMLButtonElement[] {
    return [play, properties, settings].filter((button) => !button.disabled);
  }

  function focusActions(): void {
    actionButtons()[0]?.focus({ preventScroll: true });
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

  function pollGamepad(): void {
    if (!active) return;
    const current = readPad();
    const previous = lastPad;
    lastPad = current;
    if (document.querySelector("dialog[open]")) return;
    if (menuVisible) {
      const list = menuItems();
      const at = list.indexOf(document.activeElement as HTMLButtonElement);
      const step = (current.up && !previous.up) || (current.left && !previous.left) ? -1
        : (current.down && !previous.down) || (current.right && !previous.right) ? 1 : 0;
      if (step) list[(Math.max(0, at) + step + list.length) % list.length]?.focus({ preventScroll: true });
      if (current.a && !previous.a) (list[at] ?? list[0])?.click();
      if (current.b && !previous.b) closeMenu();
      return;
    }
    if (current.y && !previous.y) setView(viewMode === "grid" ? "recent" : "grid");
    if (viewMode === "grid") {
      if (current.left && !previous.left) move(-1);
      if (current.right && !previous.right) move(1);
      if (current.up && !previous.up) move(-gridColumns());
      if (current.down && !previous.down) move(gridColumns());
      if (current.a && !previous.a) setView("recent");
    } else {
      if (current.left && !previous.left) moveHorizontally(-1);
      if (current.right && !previous.right) moveHorizontally(1);
      if (current.up && !previous.up) focusActions();
      if (current.down && !previous.down) highlighted?.focus({ preventScroll: true });
      if (current.a && !previous.a) {
        const focused = actionButtons().find((button) => button === document.activeElement);
        if (focused) focused.click();
        else launch();
      }
    }
    if (current.previousPage && !previous.previousPage) movePage(-1);
    if (current.nextPage && !previous.nextPage) movePage(1);
    if (current.x && !previous.x && !sound.hidden) sound.click();
    if (current.b && !previous.b) void close();
  }

  function onKeyDown(event: KeyboardEvent): void {
    if (!active || document.querySelector("dialog[open]")) return;
    if (menuVisible) {
      if (event.key === "Escape") {
        event.preventDefault();
        closeMenu();
        return;
      }
      if (event.key === "Tab" || event.key.startsWith("Arrow")) {
        const list = menuItems();
        const at = list.indexOf(document.activeElement as HTMLButtonElement);
        const back = event.key === "ArrowUp" || event.key === "ArrowLeft" || (event.key === "Tab" && event.shiftKey);
        event.preventDefault();
        if (list.length) list[(at + (back ? -1 : 1) + list.length) % list.length]?.focus({ preventScroll: true });
      }
      return;
    }
    switch (event.key) {
      case "Tab": {
        const controls = [viewRecent, viewGrid, sound, closeButton, ...actionButtons(), highlighted].filter((control): control is HTMLElement =>
          Boolean(control && !control.hidden && !(control instanceof HTMLButtonElement && control.disabled)));
        const current = controls.indexOf(document.activeElement as HTMLElement);
        const offset = event.shiftKey ? -1 : 1;
        const next = current < 0 ? (event.shiftKey ? controls.length - 1 : 0) : (current + offset + controls.length) % controls.length;
        event.preventDefault();
        controls[next]?.focus({ preventScroll: true });
        break;
      }
      case "ArrowLeft":
      case "ArrowRight":
        event.preventDefault();
        if (viewMode === "grid") move(event.key === "ArrowLeft" ? -1 : 1);
        else moveHorizontally(event.key === "ArrowLeft" ? -1 : 1);
        break;
      case "ArrowUp":
        event.preventDefault();
        if (viewMode === "grid") move(-gridColumns());
        else focusActions();
        break;
      case "ArrowDown":
        event.preventDefault();
        if (viewMode === "grid") move(gridColumns());
        else highlighted?.focus({ preventScroll: true });
        break;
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
        if (event.target instanceof HTMLButtonElement && root.contains(event.target) && !carousel.contains(event.target)) break;
        event.preventDefault();
        launch();
        break;
      case "Escape":
        event.preventDefault();
        close();
        break;
    }
  }

  function onItemClick(event: MouseEvent): void {
    const target = (event.target as HTMLElement).closest<HTMLElement>("[data-index]");
    if (!target) return;
    const next = Number(target.dataset.index);
    if (Number.isInteger(next) && next >= 0 && next < games.length) {
      index = next;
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
    closing = true;
    // Cover the window first. The same sequence is used by Escape, the gamepad
    // B button, the Playnux exit control, and an action from a theme, so no path
    // exposes the library for one frame before the screen is gone.
    await options.beforeClose?.().catch(() => undefined);
    menuVisible = false;
    menu.hidden = true;
    menuButton.setAttribute("aria-expanded", "false");
    active = false;
    updateCompatibility(null);
    carousel.replaceChildren();
    gridCards.replaceChildren();
    highlighted = null;
    root.classList.remove("is-open");
    root.classList.remove("is-grid");
    gridPanel.hidden = true;
    root.setAttribute("aria-hidden", "true");
    video.stop();
    window.clearInterval(padTimer);
    padTimer = 0;
    window.clearInterval(clockTimer);
    clockTimer = 0;
    document.removeEventListener("keydown", onKeyDown);
    if (restoreWindow) {
      changingFullscreen = true;
      await Window.UnFullscreen().catch(onError).finally(() => {
        changingFullscreen = false;
      });
    }
    document.title = "Playnux";
    onExit?.();
    restoreFocus?.focus({ preventScroll: true });
    restoreFocus = null;
    options.afterClose?.();
    closing = false;
  }

  async function open(nextGames: Game[], selectedID = ""): Promise<void> {
    if (active || closing || changingFullscreen) {
      return;
    }
    restoreFocus = document.activeElement instanceof HTMLElement ? document.activeElement : null;
    if (options.nativeFullscreen !== false) {
      changingFullscreen = true;
      try {
        const enterFullscreen = !(await Window.IsFullscreen());
        if (enterFullscreen) await Window.Fullscreen();
        restoreWindow = enterFullscreen;
      } finally {
        changingFullscreen = false;
      }
    }
    closeMenu(false);
    games = [...nextGames];
    const found = selectedID ? games.findIndex((game) => game.id === selectedID) : -1;
    index = found >= 0 ? found : 0;
    active = true;
    lastPad = { ...EMPTY_PAD };
    if (!options.useExternalView?.()) {
      root.classList.add("is-open");
      root.setAttribute("aria-hidden", "false");
      document.addEventListener("keydown", onKeyDown);
      window.clearInterval(padTimer);
      padTimer = window.setInterval(pollGamepad, 140);
      updateClock();
      clockTimer = window.setInterval(updateClock, 1000);
      root.classList.toggle("is-grid", viewMode === "grid");
      gridPanel.hidden = viewMode !== "grid";
      renderCarousel();
      renderGrid();
      render();
      (highlighted ?? closeButton).focus({ preventScroll: true });
    }
    options.onEnter?.();
  }

  function setGames(nextGames: Game[]): void {
    const currentID = selected()?.id || "";
    games = [...nextGames];
    const found = currentID ? games.findIndex((game) => game.id === currentID) : -1;
    index = found >= 0 ? found : 0;
    if (active && !options.useExternalView?.()) {
      const focusedGame = carousel.contains(document.activeElement);
      // The clock interval already runs while Big Picture is open; refreshing
      // the list must not start a second one.
      updateClock();
      renderCarousel();
      renderGrid();
      render();
      if (focusedGame) (highlighted ?? closeButton).focus({ preventScroll: true });
    }
  }

  closeButton.addEventListener("click", close);
  menuButton.addEventListener("click", () => {
    if (menuVisible) closeMenu();
    else openMenu();
  });
  menu.addEventListener("click", (event) => {
    if (event.target === menu) closeMenu();
  });
  play.addEventListener("click", launch);
  properties.addEventListener("click", () => {
    const game = selected();
    if (game) options.onProperties(game);
  });
  settings.addEventListener("click", options.onSettings);
  carousel.addEventListener("click", onItemClick);
  carousel.addEventListener("dblclick", onItemDoubleClick);
  gridCards.addEventListener("click", onItemClick);
  gridCards.addEventListener("dblclick", onItemDoubleClick);
  viewRecent.addEventListener("click", () => setView("recent"));
  viewGrid.addEventListener("click", () => setView("grid"));

  return {
    open,
    close,
    isOpen: () => active,
    setGames,
  };
}
