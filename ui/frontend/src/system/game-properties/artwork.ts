import { Browser } from "@wailsio/runtime";
import * as Host from "../../../bindings/github.com/playnux/ui/host/host.js";
import type { Game } from "../../../bindings/github.com/playnux/core/game/models.js";
import type { ArtworkField } from "../../library/game-information";
import { language, t } from "../../i18n";
import { byId } from "../../components/ui";
import { pickOne } from "../../components/pick-one";
import { sourceLabel } from "../../shared/format";
import { gameFromData } from "../../shared/game-data";
import { run } from "../../plugins/actions";
import type { PropertiesTab } from "./dirty-state";

/** Shape returned by the artwork search plugin action. */
interface WebImage {
  url: string;
  thumbnail: string;
  width: number;
  height: number;
}

async function findArtworkAction(type: string, preferredPlugin: string): Promise<string | null> {
  try {
    const plugins = await Host.GetPlugins("");
    const candidates = (plugins ?? []).filter((plugin) => plugin.kind !== "theme" && plugin.enabled !== false && plugin.loaded !== false);
    const preferred = candidates.find((plugin) => plugin.id === preferredPlugin);
    const owner = preferred ?? candidates.find((plugin) => (plugin.actions ?? []).some((action) => action.type === type));
    if (preferred && !(preferred.actions ?? []).some((action) => action.type === type)) return null;
    return (owner?.actions ?? []).find((action) => action.type === type)?.id ?? null;
  } catch {
    return null;
  }
}

export interface ArtworkControllerOptions {
  getGame: () => Game | null;
  isBusy: () => boolean;
  setBusy: (busy: boolean) => void;
  markClean: (tab: PropertiesTab) => void;
  error: (error: unknown) => string;
  dialog: HTMLDialogElement;
  isCurrent: (target: Game) => boolean;
  onGameUpdated: (updated: Game) => void;
}

export interface ArtworkController {
  /** Refreshes variants and current artwork for the active game. */
  renderCurrent(): void;
  /** Invalidates pending work and clears transient search/preview state. */
  reset(): void;
  /** Called when the Artwork tab becomes visible. */
  show(): void;
}

/** Owns artwork search, preview, source selection, and apply interactions. */
export function createArtworkController(options: ArtworkControllerOptions): ArtworkController {
  const form = byId<HTMLFormElement>("artwork-form");
  const variantField = byId<HTMLElement>("artwork-variant-field");
  const variantSelect = byId<HTMLSelectElement>("artwork-variant");
  const variantButton = byId<HTMLButtonElement>("artwork-use-variant");
  const sourceSelect = byId<HTMLSelectElement>("artwork-source");
  const searchTitle = byId("artwork-search-title");
  const browserButton = byId<HTMLButtonElement>("artwork-browser");
  const slots = options.dialog.querySelectorAll<HTMLButtonElement>("[data-artwork-field]");
  const currentArtwork = options.dialog.querySelectorAll<HTMLImageElement>("[data-current-art]");
  const fieldLabels: Record<ArtworkField, string> = { cover: t("cover"), background: "banner", logo: t("logo"), icon: t("icon") };
  const artworkFile = byId<HTMLInputElement>("artwork-file");
  const artworkURL = byId<HTMLInputElement>("artwork-url");
  const artworkURLField = byId("artwork-url-field");
  const preview = byId<HTMLImageElement>("artwork-preview");
  const status = byId<HTMLElement>("artwork-status");
  const queryInput = byId<HTMLInputElement>("artwork-query");
  const searchButton = byId<HTMLButtonElement>("artwork-search");
  let artworkField: ArtworkField = "cover";
  let selectedImage: { image: WebImage; provider: string } | null = null;
  let sessionGeneration = 0;
  let searchGeneration = 0;
  let previewURL = "";

  function isCurrentSession(target: Game, generation: number): boolean {
    return generation === sessionGeneration && options.dialog.open && options.isCurrent(target);
  }

  function fillVariants(): void {
    const game = options.getGame();
    const variants = game?.variants ?? [];
    const unified = variants.length > 1;
    variantField.hidden = !unified;
    if (!unified) {
      variantSelect.replaceChildren();
      return;
    }
    variantSelect.replaceChildren(...variants.map((variant) => {
      const label = `${sourceLabel(variant)}${variant.is_installed ? ` · ${t("Installed")}` : ""}`;
      return new Option(label, variant.id);
    }));
    variantSelect.value = game?.id ?? variants[0].id;
  }

  function renderCurrent(): void {
    const game = options.getGame();
    if (!game) return;
    fillVariants();
    const values: Record<ArtworkField, string | undefined> = {
      cover: game.cover_image,
      background: game.background_image,
      logo: game.logo_image,
      icon: game.icon,
    };
    currentArtwork.forEach((image) => {
      const path = values[image.dataset.currentArt as ArtworkField];
      image.onerror = () => { image.hidden = true; };
      image.hidden = !path;
      if (path) image.src = path;
      else image.removeAttribute("src");
    });
  }

  function resetSearch(): void {
    searchGeneration++;
    selectedImage = null;
    searchButton.disabled = false;
    const label = fieldLabels[artworkField];
    const google = sourceSelect.value === "google";
    searchTitle.textContent = t("Search for {0}", label);
    const game = options.getGame();
    queryInput.value = game ? (google ? `${game.name} ${label}` : game.name) : "";
    browserButton.hidden = !google;
    searchButton.textContent = google ? t("Search") : t("Choose image");
    artworkURLField.hidden = !google;
    artworkURL.disabled = !google;
    artworkURL.value = "";
    slots.forEach((slot) => slot.setAttribute("aria-pressed", String(slot.dataset.artworkField === artworkField)));
    status.textContent = "";
    options.markClean("artwork");
  }

  function refreshPreview(): void {
    if (previewURL) URL.revokeObjectURL(previewURL);
    const file = artworkFile.files?.[0];
    previewURL = file ? URL.createObjectURL(file) : "";
    const src = previewURL || selectedImage?.image.url || selectedImage?.image.thumbnail || "";
    preview.hidden = !src;
    preview.onerror = () => {
      const thumbnail = selectedImage?.image.thumbnail;
      if (thumbnail && thumbnail !== src && preview.getAttribute("src") !== thumbnail) preview.src = thumbnail;
    };
    if (src) preview.src = src;
    else preview.removeAttribute("src");
  }

  async function searchImages(): Promise<void> {
    const target = options.getGame();
    const query = queryInput.value.trim();
    if (!target || !query || searchButton.disabled) return;
    const generation = sessionGeneration;
    const request = ++searchGeneration;
    const field = artworkField;
    const provider = sourceSelect.value;
    selectedImage = null;
    refreshPreview();
    searchButton.disabled = true;
    status.textContent = provider === "google"
      ? t("Searching Google Images. Complete any verification in the search window.")
      : t("Searching for images…");
    try {
      if (provider === "steamgriddb") {
        const gameField = field === "icon" ? "icon" : `${field}_image`;
        const actionID = await findArtworkAction("pick_artwork", "steamgriddb");
        if (!actionID) throw new Error(t("No plugin provides artwork search."));
        await run(actionID, { game_id: target.id, field: gameField, query });
        if (!isCurrentSession(target, generation)) return;
        const updated = gameFromData(await Host.GetGameData(target.id), target);
        if (updated && isCurrentSession(target, generation)) {
          options.onGameUpdated(updated);
          renderCurrent();
          options.markClean("artwork");
          status.textContent = t("Image applied.");
        }
        return;
      }
      const searchAction = await findArtworkAction("search_images", "igdb");
      if (!searchAction) throw new Error(t("No plugin provides image search."));
      const results = (await run<WebImage[]>(searchAction, { query, transparent: field === "logo" })) ?? [];
      if (request !== searchGeneration || !isCurrentSession(target, generation)) return;
      if (results.length > 0) {
        const selected = await pickOne("img", results.map((image, index) => ({
          id: String(index),
          title: image.width && image.height ? `${image.width} × ${image.height}` : t("Image {0}", index + 1),
          thumbnailUrl: image.thumbnail || image.url,
          value: image,
        })));
        if (selected && request === searchGeneration && isCurrentSession(target, generation)) {
          selectedImage = { image: selected.value as WebImage, provider: "google" };
          artworkFile.value = "";
          artworkURL.value = "";
          refreshPreview();
          status.textContent = t("Image selected. Choose Apply image to save it.");
        }
      }
      if (!selectedImage) status.textContent = results.length ? t("No image selected.") : t("No images found.");
    } catch (error) {
      if (request === searchGeneration && isCurrentSession(target, generation)) status.textContent = options.error(error);
    } finally {
      if (request === searchGeneration && generation === sessionGeneration) searchButton.disabled = false;
    }
  }

  async function applyArtwork(event: SubmitEvent): Promise<void> {
    event.preventDefault();
    if (options.isBusy()) return;
    const target = options.getGame();
    const file = artworkFile.files?.[0];
    const remote = selectedImage;
    const url = artworkURL.disabled ? "" : artworkURL.value.trim();
    if (!target || (!file && !remote && !url)) {
      status.textContent = artworkURL.disabled ? t("Select a thumbnail or a file.") : t("Select a thumbnail, paste a URL, or choose a file.");
      return;
    }
    if (file && file.size > 3 * 1024 * 1024) {
      status.textContent = t("Choose an image up to 3 MB.");
      return;
    }
    const generation = sessionGeneration;
    const field = artworkField;
    const coreField = field === "cover" ? "cover_image" : field === "background" ? "background_image" : field === "logo" ? "logo_image" : "icon";
    options.setBusy(true);
    status.textContent = t("Applying image…");
    try {
      let source = remote?.image.url ?? url;
      if (!source && file) {
        source = await new Promise<string>((resolve, reject) => {
          const reader = new FileReader();
          reader.onload = () => resolve(String(reader.result));
          reader.onerror = () => reject(reader.error);
          reader.readAsDataURL(file);
        });
      }
      if (!source || generation !== sessionGeneration || !options.isCurrent(target)) return;
      const path = await Host.DownloadArtwork(source);
      if (!path || generation !== sessionGeneration || !options.isCurrent(target)) return;
      await Host.AddGameData(target.id, { game: { [coreField]: path } });
      const updated = gameFromData(await Host.GetGameData(target.id), target);
      if (!updated || !isCurrentSession(target, generation)) return;
      options.onGameUpdated(updated);
      renderCurrent();
      artworkFile.value = "";
      selectedImage = null;
      resetSearch();
      refreshPreview();
      status.textContent = t("Image applied.");
    } catch (error) {
      if (isCurrentSession(target, generation)) status.textContent = options.error(error);
    } finally {
      if (generation === sessionGeneration) options.setBusy(false);
    }
  }

  variantButton.addEventListener("click", () => {
    const target = options.getGame();
    const sourceID = variantSelect.value;
    if (!target || options.isBusy() || !sourceID) return;
    const generation = sessionGeneration;
    options.setBusy(true);
    variantButton.disabled = true;
    status.textContent = t("Applying artwork from the selected source…");
    void (async () => {
      if (sourceID !== target.id) {
        const sourceData = await Host.GetGameData(sourceID);
        const sourceGame = (sourceData?.game ?? {}) as Record<string, unknown>;
        const fields: Record<string, string> = {};
        for (const key of ["icon", "cover_image", "background_image", "logo_image"]) {
          const value = sourceGame[key];
          if (typeof value === "string" && value.trim()) fields[key] = value;
        }
        if (Object.keys(fields).length > 0) await Host.AddGameData(target.id, { game: fields });
      }
      return gameFromData(await Host.GetGameData(target.id), target);
    })().then((updated) => {
      if (!updated || !isCurrentSession(target, generation)) return;
      options.onGameUpdated(updated);
      renderCurrent();
      options.markClean("artwork");
      status.textContent = t("Artwork applied from the selected source.");
    }).catch((error) => {
      if (isCurrentSession(target, generation)) status.textContent = options.error(error);
    }).finally(() => {
      if (generation === sessionGeneration) options.setBusy(false);
      if (generation === sessionGeneration) variantButton.disabled = false;
    });
  });

  slots.forEach((slot) => slot.addEventListener("click", () => {
    if (!options.getGame()) return;
    artworkField = slot.dataset.artworkField as ArtworkField;
    artworkFile.value = "";
    resetSearch();
    refreshPreview();
    queryInput.focus();
  }));
  sourceSelect.addEventListener("change", () => {
    resetSearch();
    refreshPreview();
  });
  artworkFile.addEventListener("change", () => {
    artworkURL.value = "";
    selectedImage = null;
    refreshPreview();
  });
  artworkURL.addEventListener("input", () => {
    artworkFile.value = "";
    selectedImage = null;
    refreshPreview();
  });
  searchButton.addEventListener("click", () => void searchImages());
  queryInput.addEventListener("keydown", (event) => {
    if (event.key === "Enter") {
      event.preventDefault();
      void searchImages();
    }
  });
  browserButton.addEventListener("click", () => {
    const target = options.getGame();
    const query = queryInput.value.trim();
    if (!target || !query) return;
    const generation = sessionGeneration;
    const params = new URLSearchParams({ udm: "2", q: query, hl: language, safe: "active" });
    if (artworkField === "logo") params.set("tbs", "ic:trans");
    void Browser.OpenURL(`https://www.google.com/search?${params}`).catch((error) => {
      if (isCurrentSession(target, generation)) status.textContent = options.error(error);
    });
  });
  form.addEventListener("submit", (event) => void applyArtwork(event));

  function reset(): void {
    sessionGeneration++;
    searchGeneration++;
    selectedImage = null;
    form.reset();
    searchButton.disabled = false;
    if (previewURL) URL.revokeObjectURL(previewURL);
    previewURL = "";
    preview.hidden = true;
    preview.removeAttribute("src");
    artworkFile.value = "";
    artworkURL.value = "";
    status.textContent = "";
    fillVariants();
    resetSearch();
  }

  function show(): void {
    renderCurrent();
    refreshPreview();
  }

  return { renderCurrent, reset, show };
}
