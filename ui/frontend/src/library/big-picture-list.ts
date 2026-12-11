import type { Game } from "../../bindings/github.com/playnux/core/models/models";
import { initials } from "../shared/format";
import { setArtworkImage } from "../shared/artwork-images";

export type BigPictureFilter = "all" | "installed" | "favorites";
export type BigPictureListView = "carousel" | "grid";

/** Applies the active library tab and search text without changing selection state. */
export function filterBigPictureGames(
  games: readonly Game[],
  filter: BigPictureFilter,
  query: string,
): Game[] {
  const needle = query.trim().toLowerCase();
  return games.filter((game) => {
    if (filter === "installed" && !game.is_installed) return false;
    if (filter === "favorites" && !game.favorite) return false;
    return !needle || game.name.toLowerCase().includes(needle);
  });
}

function artworkCover(game: Game, className: string, art = game.cover_image): HTMLElement {
  const cover = document.createElement("div");
  cover.className = className;
  cover.textContent = initials(game.name);
  if (art) {
    const image = document.createElement("img");
    image.alt = "";
    image.loading = "lazy";
    image.decoding = "async";
    image.addEventListener("load", () => cover.parentElement?.classList.add("has-cover"), { once: true });
    setArtworkImage(image, art, art === game.background_image ? "big-banner" : devicePixelRatio > 2 ? "carousel-hd" : "carousel");
    cover.append(image);
  }
  return cover;
}

/** Builds the artwork buttons for either Big Picture library presentation. */
export function createBigPictureItems(games: readonly Game[], view: BigPictureListView): HTMLButtonElement[] {
  return games.map((game, itemIndex) => {
    const button = document.createElement("button");
    button.type = "button";
    button.className = view === "grid" ? "big-grid-item" : "big-item";
    button.dataset.index = String(itemIndex);
    button.setAttribute("aria-label", game.name);
    button.title = game.name;
    button.tabIndex = -1;
    button.classList.toggle("is-uninstalled", !game.is_installed);

    const className = view === "grid" ? "big-grid-cover" : "big-item-cover";
    button.append(artworkCover(game, className));
    const label = document.createElement("span");
    label.textContent = game.name;
    button.append(label);
    return button;
  });
}
