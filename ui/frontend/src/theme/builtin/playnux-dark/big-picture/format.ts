import { t } from "./i18n";
import type { Game } from "../../../../../bindings/github.com/playnux/core/game/models";

export function initials(name: string): string {
  const words = name.replace(/[^\p{L}\p{N} ]+/gu, " ").split(/\s+/).filter(Boolean);
  return words.length ? (words.length === 1 ? words[0].slice(0, 2) : words[0][0] + words.at(-1)![0]).toUpperCase() : "?";
}
export function formatPlaytime(seconds: number): string {
  if (!seconds || seconds < 60) return "";
  const minutes = Math.floor(seconds / 60), hours = Math.floor(minutes / 60), rest = minutes % 60;
  return hours ? (rest ? `${hours} h ${rest} min` : `${hours} h`) : `${minutes} min`;
}
export function lastPlayedLabel(value: string | null | undefined): string {
  if (!value) return t("Never played");
  const date = new Date(value);
  if (Number.isNaN(date.getTime())) return "";
  const now = new Date();
  const days = Math.round((new Date(now.getFullYear(), now.getMonth(), now.getDate()).getTime() - new Date(date.getFullYear(), date.getMonth(), date.getDate()).getTime()) / 86400000);
  if (days === 0) return t("Played today");
  if (days === 1) return t("Played yesterday");
  if (days > 1 && days < 30) return t("Played {0} days ago", days);
  return t("Played on {0}", date.toLocaleDateString(undefined, { day: "2-digit", month: "short", year: "numeric" }));
}
export function canLaunch(game: Game): boolean { return Boolean((game as any).capabilities?.launch); }
export function launchBlockReason(game: Game): string { return canLaunch(game) ? "" : t("Unavailable"); }

export function sourceLabel(game: Game): string { return game.source || game.plugin_id || t("Library"); }
export function sourceClass(game: Game): string { return (game.plugin_id || game.source || "").trim().toLowerCase().replace(/[^a-z0-9]+/g, "-"); }
export function formatSize(bytes: number): string {
  if (!(bytes > 0)) return "";
  const units = ["B", "KB", "MB", "GB", "TB"];
  let size = bytes, unit = 0;
  while (size >= 1024 && unit < units.length - 1) { size /= 1024; unit++; }
  const digits = size >= 10 || unit === 0 ? 0 : 1;
  return `${new Intl.NumberFormat(undefined, { maximumFractionDigits: digits, minimumFractionDigits: digits }).format(size)} ${units[unit]}`;
}
export function releaseYear(game: Game): string {
  const year = Number((game as any).release_year ?? (game as any).releaseYear) || 0;
  if (year > 0) return String(year);
  const match = /^(\d{4})/.exec(String((game as any).release_date ?? (game as any).releaseDate ?? ""));
  return match?.[1] ?? "";
}
export function plainText(value: string): string {
  if (!value) return "";
  const html = value.replace(/<br[^>]*>/gi, "\n").replace(/<\/[^>]+>/g, "\n");
  const parsed = new DOMParser().parseFromString(html, "text/html");
  return (parsed.body?.textContent ?? "").replace(/[ \t]+/g, " ").replace(/\n{3,}/g, "\n\n").trim();
}
