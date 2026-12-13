import type { Game } from "../../bindings/github.com/playnux/core/game/models";
import { canLaunch, formatPlaytime, launchBlockReason, lastPlayedLabel } from "../shared/format";
import { setArtworkImage } from "../shared/artwork-images";
import { fetchGameData } from "./compatibility";
import type { ProtonIntelligence } from "../plugins/protondb";
import { t } from "../i18n";

interface TrailerView {
  set(game: Game | null, enabled: boolean): void;
  stop(): void;
}

export interface BigPictureDetailsOptions {
  root: HTMLElement;
  play: HTMLButtonElement;
  video: TrailerView;
  isActive: () => boolean;
  isCurrentGame: (id: string) => boolean;
  updateTrailer: () => void;
  highlight: () => void;
}

export interface BigPictureDetails {
  render(game: Game | null, libraryIsEmpty: boolean): void;
  clear(): void;
}

function element<T extends HTMLElement>(root: ParentNode, selector: string): T {
  const found = root.querySelector<T>(selector);
  if (!found) throw new Error(t("Big Picture element {0} is missing", selector));
  return found;
}

/** Renders the selected game's hero, launch action, stats, and compatibility. */
export function createBigPictureDetails(options: BigPictureDetailsOptions): BigPictureDetails {
  const { root, play, video, isActive, isCurrentGame, updateTrailer, highlight } = options;
  const background = element<HTMLImageElement>(root, "#big-bg");
  const logo = element<HTMLImageElement>(root, "#big-logo");
  const title = element<HTMLElement>(root, "#big-title");
  const compatibility = element<HTMLElement>(root, "#big-compatibility");
  const stats = element<HTMLElement>(root, "#big-stats");
  let compatibilityTimer = 0;
  let compatibilityGame = "";

  function updateCompatibility(game: Game | null): void {
    const id = game?.id ?? "";
    if (id === compatibilityGame) return;
    compatibilityGame = id;
    window.clearTimeout(compatibilityTimer);
    compatibility.hidden = true;
    if (!game) return;
    compatibilityTimer = window.setTimeout(() => {
      void fetchGameData(game).then((payload) => {
        if (!isActive() || compatibilityGame !== id) return;
        const proton = payload?.plugins?.protondb?.fields?.protondb as ProtonIntelligence | undefined;
        const tier = proton?.tier;
        if (!tier || !proton.available) return;
        const expiresAt = payload.plugins?.protondb?.expiresAt;
        const saved = Boolean(expiresAt && Date.parse(expiresAt) <= Date.now());
        compatibility.textContent = saved ? t("ProtonDB · {0} (saved)", tier) : `ProtonDB · ${tier}`;
        compatibility.hidden = false;
      }).catch(() => undefined);
    }, 350);
  }

  function renderStats(game: Game | null): void {
    const fragment = document.createDocumentFragment();
    if (game) {
      for (const [label, value] of [
        [t("Last played"), lastPlayedLabel(game.last_activity)],
        [t("Time played"), formatPlaytime(game.playtime)],
      ]) {
        if (!value) continue;
        const row = document.createElement("div");
        const term = document.createElement("dt");
        const definition = document.createElement("dd");
        term.textContent = label;
        definition.textContent = value;
        row.append(term, definition);
        fragment.append(row);
      }
    }
    stats.replaceChildren(fragment);
  }

  function render(game: Game | null, libraryIsEmpty: boolean): void {
    updateCompatibility(game);
    renderStats(game);
    if (!game) {
      title.textContent = libraryIsEmpty ? t("Your library is empty") : t("No games match your search");
      title.hidden = false;
      play.disabled = true;
      element<HTMLElement>(root, "#big-position").textContent = "";
      if (libraryIsEmpty) background.removeAttribute("src");
      logo.hidden = true;
      stats.replaceChildren();
      video.stop();
      return;
    }

    document.title = `${game.name} — Playnux Fullscreen`;
    const backdrop = game.background_image || game.cover_image || "";
    if (backdrop) setArtworkImage(background, backdrop, "big-banner");
    else background.removeAttribute("src");
    background.alt = "";

    title.textContent = game.name;
    logo.hidden = true;
    if (game.logo_image) {
      // Show the new game's title while its logo decodes; hiding both leaves a
      // blank flash during rapid navigation.
      title.hidden = false;
      setArtworkImage(logo, game.logo_image, "logo-hd");
      void logo.decode().then(() => {
        if (isActive() && isCurrentGame(game.id)) {
          logo.hidden = false;
          title.hidden = true;
        }
      }).catch(() => {
        if (isActive() && isCurrentGame(game.id)) title.hidden = false;
      });
    } else {
      logo.removeAttribute("src");
      title.hidden = false;
    }
    play.disabled = !canLaunch(game);
    play.title = canLaunch(game) ? t("Play {0}", game.name) : launchBlockReason(game);
    play.textContent = canLaunch(game) ? t("▶  PLAY") : t("UNAVAILABLE");

    updateTrailer();
    highlight();
  }

  return {
    render,
    clear() { updateCompatibility(null); },
  };
}
