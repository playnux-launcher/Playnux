import type { Game } from "../../../../../bindings/github.com/playnux/core/game/models";
import { canLaunch, formatPlaytime, launchBlockReason, lastPlayedLabel } from "./format";
import { createArtworkCrossfade, setArtworkImage } from "../../../../shared/artwork-images";
import { fetchGameData, formatPluginValue } from "./compatibility";
import { t } from "./i18n";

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
  const backgroundNext = element<HTMLImageElement>(root, "#big-bg-next");
  const backgroundFade = createArtworkCrossfade(background, backgroundNext, "big-banner");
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
    compatibility.dataset.gameId = id;
    delete compatibility.dataset.error;
    window.clearTimeout(compatibilityTimer);
    compatibility.hidden = true;
    if (!game) return;
    compatibilityTimer = window.setTimeout(() => {
      void fetchGameData(game).then((payload) => {
        if (!isActive() || compatibilityGame !== id) return;
        const entries = Object.entries(payload.plugins ?? {}).flatMap(([pluginID, data]) => {
          if (!data?.fields) return [];
          return (data.definition ?? [])
            .filter((field) => !field.entity || field.entity === "game")
            .filter((field) => field.slot === "compatibility")
            .filter((field) => Object.hasOwn(data.fields!, field.key))
            .map((field) => ({
              pluginName: data.name || pluginID,
              priority: field.priority ?? 0,
              field,
              value: data.fields?.[field.key],
            }));
        }).sort((left, right) => left.priority - right.priority);
        const badges = document.createDocumentFragment();
        for (const entry of entries) {
          const formatted = formatPluginValue(entry.value, entry.field.type);
          if (!formatted) continue;
          const label = document.createElement("span");
          label.className = "big-compatibility-label";
          label.textContent = entry.pluginName;
          const value = document.createElement("strong");
          value.textContent = formatted;
          const badge = document.createElement("span");
          badge.className = "big-compatibility-item";
          badge.append(label, value);
          badges.append(badge);
        }
        compatibility.replaceChildren(badges);
        compatibility.hidden = !compatibility.childElementCount;
      }).catch((error: unknown) => {
        compatibility.dataset.error = error instanceof Error ? error.message : String(error);
      });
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
      backgroundFade.clear();
      setArtworkImage(logo, "", "logo-hd");
      logo.hidden = true;
      stats.replaceChildren();
      video.stop();
      return;
    }

    document.title = `${game.name} — Playnux Fullscreen`;
    const backdrop = game.background_image || game.cover_image || "";
    backgroundFade.set(backdrop);
    background.alt = "";

    title.textContent = game.name;
    logo.hidden = true;
    if (game.logo_image) {
      // Show the new game's title while its logo decodes; hiding both leaves a
      // blank flash during rapid navigation.
      title.hidden = false;
      const showLogo = () => {
        if (isActive() && isCurrentGame(game.id) && logo.naturalWidth > 0) {
          logo.hidden = false;
          title.hidden = true;
        }
      };
      const showTitle = () => {
        if (isActive() && isCurrentGame(game.id)) title.hidden = false;
      };
      // `setArtworkImage` waits for layout before requesting an optimized
      // image. `decode()` alone can reject while the element has no `src`; keep
      // load/error handlers so a deferred request can still reveal the logo.
      logo.onload = showLogo;
      logo.onerror = showTitle;
      setArtworkImage(logo, game.logo_image, "logo-hd");
      void logo.decode().then(() => {
        showLogo();
      }).catch(() => {
        showTitle();
      });
    } else {
      setArtworkImage(logo, "", "logo-hd");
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
    clear() {
      updateCompatibility(null);
      backgroundFade.clear();
      setArtworkImage(logo, "", "logo-hd");
    },
  };
}
