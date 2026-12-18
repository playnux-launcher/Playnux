import { t } from "../i18n";
import { Events } from "@wailsio/runtime";
import type { Game } from "../../bindings/github.com/playnux/core/game/models";

// Go freezes the heap and releases the covers; the web side only swaps what
// is on screen. Images become a transparent pixel to release decoded textures
// and are restored on wake.
const TRANSPARENT_PIXEL =
  "data:image/gif;base64,R0lGODlhAQABAIAAAAAAAP///yH5BAEAAAAALAAAAAABAAEAAAIBRAA7";

const SELECTOR = [
  ".game-cover img",
  ".details-row-thumb img",
  ".big-item-cover img",
  ".big-grid-cover img",
  ".game-library-icon",
  "#drawer-cover",
  "#details-bg",
  "#details-logo",
  "#big-bg",
  "#big-logo",
].join(", ");

let sleeping = false;
let overlayTitle: HTMLElement | null = null;
let defaultTitle = document.title;

declare global {
  interface Window {
    playnuxSleep?: () => void;
    playnuxWake?: () => void;
  }
}

function titleElement(): HTMLElement | null {
  if (!overlayTitle) {
    overlayTitle = document.getElementById("sleep-game");
  }
  return overlayTitle;
}

function purgeImages(): void {
  document.querySelectorAll<HTMLImageElement>(SELECTOR).forEach((image) => {
    if (image.dataset.coverSrc) {
      image.src = TRANSPARENT_PIXEL;
      return;
    }
    const source = image.currentSrc || image.src || image.getAttribute("src") || "";
    if (!source || source === TRANSPARENT_PIXEL) {
      return;
    }
    image.dataset.coverSrc = source;
    image.src = TRANSPARENT_PIXEL;
  });
}

function restoreImages(): void {
  document.querySelectorAll<HTMLImageElement>(SELECTOR).forEach((image) => {
    const source = image.dataset.coverSrc;
    if (!source) {
      return;
    }
    delete image.dataset.coverSrc;
    image.src = source;
  });
}

function gameFromEvent(value: unknown): Game | null {
  if (!value || typeof value !== "object") {
    return null;
  }
  const name = (value as { name?: unknown }).name;
  return typeof name === "string" && name ? (value as Game) : null;
}

export function enterSleep(game: Game | null): void {
  if (!sleeping) {
    sleeping = true;
    document.documentElement.dataset.deepSleep = "true";
    defaultTitle = document.title;
    purgeImages();
    document.dispatchEvent(new Event("playnux:media-visibility"));
  }
  const label = game && game.name ? game.name : t("Game running");
  const title = titleElement();
  if (title) {
    title.textContent = label;
  }
  document.title = `${label} — Playnux`;
}

export function leaveSleep(): void {
  if (!sleeping) {
    return;
  }
  sleeping = false;
  restoreImages();
  delete document.documentElement.dataset.deepSleep;
  document.dispatchEvent(new Event("playnux:media-visibility"));
  document.title = defaultTitle;
}

export function installDeepSleep(): void {
  window.playnuxSleep = () => enterSleep(null);
  window.playnuxWake = () => leaveSleep();

  Events.On("gameplay:sleep", (event) => {
    enterSleep(gameFromEvent(event.data));
  });
  Events.On("gameplay:wake", () => {
    leaveSleep();
  });
}
