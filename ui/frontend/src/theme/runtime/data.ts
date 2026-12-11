/**
 * Library data helpers shared by every screen of a theme.
 *
 * Filtering, sorting, the primary action, locale-aware formatting, and the
 * artwork guards used to be copied from theme to theme. They are pure
 * functions over the public game snapshot, so a theme can mix them freely.
 */
import { locale as currentLocale } from "./i18n";
import { formatFileSize } from "../../shared/file-size";
import { artworkThumbnailURL, loadArtworkImage, type ArtworkRole } from "../../shared/artwork-images";

export { artworkThumbnailURL };
export type { ArtworkRole };

/** Same optimized image loader used by Playnux Dark. */
export function loadArtwork(
  image: HTMLImageElement,
  source: string | null | undefined,
  role: ArtworkRole,
  onFailure?: () => void,
): void {
  loadArtworkImage(image, source, role, onFailure);
}

export interface GameLike {
  id?: string;
  name?: string;
  source?: string;
  installed?: boolean;
  favorite?: boolean;
  hidden?: boolean;
  playtime?: number;
  playCount?: number;
  lastActivity?: string | null;
  capabilities?: { launch?: boolean; install?: boolean; launchReason?: string };
  operation?: string;
}

export type FilterName = "all" | "favorites" | "recent" | "installed" | "other" | string;
export type SortMode = "playtime" | "name" | "last" | string;

export function matchesFilter(game: GameLike, filter: FilterName): boolean {
  switch (filter) {
    case "favorites": return Boolean(game.favorite);
    case "recent": return Boolean(game.lastActivity) || (Number(game.playCount) || 0) > 0;
    case "installed": return Boolean(game.installed);
    case "other": return !/steam/i.test(game.source || "");
    default: return true;
  }
}

export function sortGames<T extends GameLike>(games: T[], mode: SortMode, locale: string = currentLocale()): T[] {
  const copy = games.slice();
  if (mode === "name") copy.sort((left, right) => String(left.name).localeCompare(String(right.name), locale));
  else if (mode === "last") copy.sort((left, right) => new Date(right.lastActivity || 0).getTime() - new Date(left.lastActivity || 0).getTime());
  else copy.sort((left, right) => (Number(right.playtime) || 0) - (Number(left.playtime) || 0));
  return copy;
}

export function filterGames<T extends GameLike>(
  games: T[],
  options: { filter?: FilterName; query?: string; sort?: SortMode; locale?: string } = {},
): T[] {
  const needle = String(options.query || "").trim().toLowerCase();
  const filtered = games.filter((game) => {
    if (!matchesFilter(game, options.filter || "all")) return false;
    return !needle || String(game.name).toLowerCase().includes(needle);
  });
  return options.sort ? sortGames(filtered, options.sort, options.locale) : filtered;
}

/** primaryActionOf names the action a game's main button should run. */
export function primaryActionOf(game: GameLike | null | undefined): "launch" | "install" | "" {
  const capabilities = game?.capabilities || {};
  if (capabilities.launch) return "launch";
  if (capabilities.install) return "install";
  return "";
}

export interface PrimaryLabels {
  play: string;
  install: string;
  unavailable: string;
  launching: string;
  installing: string;
  uninstalling: string;
}

export function operationLabel(game: GameLike | null | undefined, labels: PrimaryLabels): string {
  if (!game) return "";
  if (game.operation === "launching") return labels.launching;
  if (game.operation === "installing") return labels.installing;
  if (game.operation === "uninstalling") return labels.uninstalling;
  return "";
}

export function primaryLabel(game: GameLike | null | undefined, labels: PrimaryLabels): string {
  const capabilities = game?.capabilities || {};
  return operationLabel(game, labels)
    || (capabilities.launch ? labels.play : capabilities.install ? labels.install : labels.unavailable);
}

export function primaryDisabled(game: GameLike | null | undefined, busy: boolean): boolean {
  const capabilities = game?.capabilities || {};
  return busy || (!capabilities.launch && !capabilities.install);
}

/** formatNumber uses the theme locale and trims trailing zeros. */
export function formatNumber(value: number, digits = 1, locale: string = currentLocale()): string {
  return new Intl.NumberFormat(locale, {
    maximumFractionDigits: digits,
    minimumFractionDigits: digits > 0 && value > 0 && value < 10 ? 1 : 0,
  }).format(value);
}

export function formatHours(seconds: number, hoursLabel: string, locale: string = currentLocale()): string {
  return `${formatNumber((Number(seconds) || 0) / 3600, 1, locale)} ${hoursLabel}`;
}

export function formatLastPlayed(value: string | null | undefined, neverLabel: string, locale: string = currentLocale()): string {
  const date = value ? new Date(value) : null;
  if (!date || Number.isNaN(date.getTime())) return neverLabel;
  const days = Math.floor((Date.now() - date.getTime()) / 86400000);
  return new Intl.RelativeTimeFormat(locale, { numeric: "auto" }).format(-Math.max(0, days), "day");
}

export function formatRelease(value: string | null | undefined, locale: string = currentLocale()): string {
  const date = value ? new Date(value) : null;
  if (!date || Number.isNaN(date.getTime())) return "";
  return new Intl.DateTimeFormat(locale, { day: "numeric", month: "short", year: "numeric" }).format(date);
}

export function formatSize(value: number, locale: string = currentLocale()): string {
  return formatFileSize(value, locale);
}

/** artworkURL strips quotes and newlines so a value cannot break a CSS url(). */
export function artworkURL(value: string | null | undefined): string {
  return String(value || "").replace(/["\\\n\r]/g, "");
}

export function setArtwork(node: HTMLElement | SVGElement | null | undefined, source: string | null | undefined): void {
  if (!(node instanceof HTMLElement)) return;
  const clean = artworkURL(source);
  node.style.backgroundImage = clean ? `url("${clean}")` : "none";
}

/** initials answers with one or two letters for a placeholder. */
export function initials(name: string | null | undefined): string {
  return String(name || "?")
    .split(/\s+/)
    .filter(Boolean)
    .slice(0, 2)
    .map((word) => word[0])
    .join("")
    .toUpperCase();
}

/** displayName splits `SomeGame_Title` for display without changing the name. */
export function displayName(name: string | null | undefined): string {
  return String(name || "")
    .replace(/([a-z\d])([A-Z])/g, "$1 $2")
    .replace(/[_-]+/g, " ")
    .trim();
}
