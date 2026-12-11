import { t } from "../i18n";
import type { Game } from "../../bindings/github.com/playnux/core/models/models.js";
import { sourceLabel } from "../shared/format";
import { byId } from "../components/ui";
import { createPropertiesDirtyState } from "./game-properties/dirty-state";
import { renderGameDetails } from "./game-properties/details";
import { createLaunchController } from "./game-properties/launch";
import { createGeneralPropertiesController } from "./game-properties/general";
import { createArtworkController } from "./game-properties/artwork";

export type PropertiesTab = "general" | "details" | "artwork" | "launch";

interface Options {
  error: (error: unknown) => string;
  recordGameError: (game: string, action: string, message: string) => void;
  onGameUpdated: (game: Game) => void;
  toast: (message: string, isError?: boolean) => void;
}

export function setupGameProperties(options: Options) {
  const dialog = byId<HTMLDialogElement>("game-properties");
  const close = byId<HTMLButtonElement>("properties-close");
  const cover = byId<HTMLImageElement>("properties-cover");
  const gameName = byId<HTMLElement>("properties-game-name");
  const gameMeta = byId<HTMLElement>("properties-game-meta");
  const tabs = Array.from(dialog.querySelectorAll<HTMLButtonElement>("[data-properties-tab]"));
  const panels = Array.from(dialog.querySelectorAll<HTMLElement>("[data-properties-panel]"));
  let game: Game | null = null;
  let busy = false;
  const changes = createPropertiesDirtyState(dialog, tabs);
  const markClean = changes.markClean;

  function showTab(target: PropertiesTab): void {
    for (const button of tabs) {
      const active = button.dataset.propertiesTab === target;
      button.setAttribute("aria-current", active ? "page" : "false");
    }
    for (const panel of panels) {
      panel.hidden = panel.dataset.propertiesPanel !== target;
    }
    if (target === "artwork") artwork.show();
  }

  // ── Header ───────────────────────────────────────────────────────────────
  function refreshHeader(): void {
    if (!game) return;
    const image = game.cover_image || game.background_image || "";
    cover.hidden = !image;
    if (image) cover.src = image;
    else cover.removeAttribute("src");
    gameName.textContent = game.name;
    gameMeta.textContent = [sourceLabel(game), game.is_installed ? t("Installed") : t("Not installed")]
      .filter(Boolean)
      .join(" · ");;

  }

  // ── Detalhes ────────────────────────────────────────────────────────────
  const detailsFacts = byId("properties-details-facts");

  function fillDetails(): void {
    if (game) renderGameDetails(detailsFacts, game);
  }

  function applyGame(updated: Game): void {
    game = updated;
    options.onGameUpdated(updated);
    refreshHeader();
    fillDetails();
  }

  const general = createGeneralPropertiesController({
    getGame: () => game,
    isCurrent: (target) => dialog.open && game === target,
    isBusy: () => busy,
    setBusy: (value) => { busy = value; },
    markClean,
    error: options.error,
    recordGameError: options.recordGameError,
    toast: options.toast,
    onGameUpdated: applyGame,
  });

  const artwork = createArtworkController({
    getGame: () => game,
    isBusy: () => busy,
    setBusy: (value) => { busy = value; },
    markClean,
    error: options.error,
    dialog,
    isCurrent: (target) => dialog.open && game === target,
    onGameUpdated: applyGame,
  });

  // Launch settings are isolated; the coordinator remains the only owner of the Game.
  const launch = createLaunchController({
    getGame: () => game,
    isBusy: () => busy,
    setBusy: (value) => { busy = value; },
    markClean,
    error: options.error,
    toast: options.toast,
    dialog,
  });

  // ── Ciclo de vida ────────────────────────────────────────────────────────
  function requestClose(): void {
    if (changes.confirmDiscard()) dialog.close();
  }
  close.addEventListener("click", requestClose);
  dialog.addEventListener("cancel", (event) => {
    if (!changes.hasChanges()) return;
    event.preventDefault();
    requestClose();
  });
  dialog.addEventListener("close", () => {
    changes.clear();
    game = null;
    busy = false;
    artwork.reset();
  });
  for (const button of tabs) {
    button.addEventListener("click", () => showTab(button.dataset.propertiesTab as PropertiesTab));
  }

  return {
    open(target: Game, initial: PropertiesTab = "general"): void {
      if (busy) return;
      game = target;
      changes.clear();
      general.render();
      fillDetails();
      launch.render();
      artwork.reset();
      artwork.renderCurrent();
      showTab(initial);
      refreshHeader();
      if (!dialog.open) dialog.showModal();
    },
    refresh(): void {
      if (dialog.open && game) {
        refreshHeader();
        // External library updates must not replace edits the user has not saved.
        if (!changes.hasChanges()) general.render();
        fillDetails();
        artwork.renderCurrent();
      }
    },
  };
}
