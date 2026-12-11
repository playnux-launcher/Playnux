import type { Game } from "../../../bindings/github.com/playnux/core/models/models.js";
import { language, t } from "../../i18n";
import { facts } from "../../components/ui";
import { formatPlaytime, formatSize, lastPlayedLabel, sourceLabel } from "../../shared/format";

const dateFormat = new Intl.DateTimeFormat(language, { dateStyle: "medium" });

function dateLabel(value?: string): string {
  if (!value) return "";
  const date = new Date(value);
  return Number.isNaN(date.getTime()) ? "" : dateFormat.format(date);
}

/** Render the read-only details tab from the coordinator's current game. */
export function renderGameDetails(container: HTMLElement, game: Game): void {
  facts(container, [
    { label: t("Last played"), value: lastPlayedLabel(game.last_activity) },
    { label: t("Play time"), value: formatPlaytime(game.playtime) },
    { label: t("Play count"), value: game.play_count > 0 ? String(game.play_count) : "" },
    { label: t("Added"), value: dateLabel(game.added) },
    { label: t("Modified"), value: dateLabel(game.modified) },
    { label: t("Source"), value: sourceLabel(game) },
    { label: t("Store ID"), value: game.game_id },
    { label: t("Install folder"), value: game.install_directory },
    { label: t("Install size"), value: formatSize(game.install_size) },
  ]);
}
