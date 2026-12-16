import { t } from "../i18n";
import { Browser } from "@wailsio/runtime";
import * as Host from "../../bindings/github.com/playnux/ui/host/host.js";
import type { Game } from "../../bindings/github.com/playnux/core/game/models.js";
import { sourceLabel } from "../shared/format";
import { actionURL } from "../plugins/action-result";
import { createPluginFrame, type PluginFrame } from "../plugins/plugin-frame";
import { byId } from "../components/ui";
import { createPropertiesDirtyState } from "./game-properties/dirty-state";
import { renderGameDetails } from "./game-properties/details";
import { createLaunchController } from "./game-properties/launch";
import { createGeneralPropertiesController } from "./game-properties/general";
import { createArtworkController } from "./game-properties/artwork";
import { setUninstallButton, uninstallGame } from "../library/lifecycle";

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
  const uninstall = byId<HTMLButtonElement>("launch-uninstall");
  const tabs = Array.from(dialog.querySelectorAll<HTMLButtonElement>("[data-properties-tab]"));
  const panels = Array.from(dialog.querySelectorAll<HTMLElement>("[data-properties-panel]"));
  let game: Game | null = null;
  let busy = false;
  const pluginPageFrames: PluginFrame[] = [];
  const changes = createPropertiesDirtyState(dialog, tabs);
  const markClean = changes.markClean;

  function showTab(target: string): void {
    for (const button of tabs) {
      const source = button.dataset.pluginSource;
      button.hidden = Boolean(source && source !== game?.plugin_id);
      const active = button.dataset.propertiesTab === target;
      button.setAttribute("aria-current", active ? "page" : "false");
    }
    for (const panel of panels) {
      const source = panel.dataset.pluginSource;
      panel.hidden = panel.dataset.propertiesPanel !== target || Boolean(source && source !== game?.plugin_id);
    }
    for (const button of dialog.querySelectorAll<HTMLButtonElement>("[data-plugin-action-source]")) {
      const source = button.dataset.pluginActionSource;
      button.hidden = Boolean(source && source !== game?.plugin_id);
    }
    if (target === "artwork") artwork.show();
  }

  let pluginTabsLoaded = false;
  async function loadPluginTabs(): Promise<void> {
    if (pluginTabsLoaded) return;
    pluginTabsLoaded = true;
    const [manifests, failures] = await Promise.all([Host.GetPlugins(), Host.GetPluginFailures()]);
    const disabled = new Set((failures ?? []).map((failure) => failure.plugin_id));
    const definitions = (manifests ?? []).filter((manifest) => !disabled.has(manifest.id)).flatMap((manifest) =>
      (manifest.propertyTabs ?? [])
        .filter((tab) => tab.page || tab.actions?.length || (manifest.gameProperties ?? []).some((field) => field.tab === tab.id))
        .map((tab) => ({ ...tab, pluginID: manifest.id, translations: manifest.translations, manifest })),
    );
    for (const definition of definitions) {
      const key = `${definition.pluginID}:${definition.id}`;
      const button = document.createElement("button");
      button.type = "button";
      button.role = "tab";
      button.dataset.propertiesTab = key;
      button.dataset.pluginSource = definition.sourceId ?? "";
      button.textContent = definition.translations?.[document.documentElement.lang]?.[definition.title] ?? definition.title;
      button.addEventListener("click", () => showTab(key));
      const nav = dialog.querySelector<HTMLElement>(".properties-tabs")!;
      nav.append(button);
      tabs.push(button);
      const panel = document.createElement("section");
      panel.className = "properties-panel plugin-properties-panel";
      panel.dataset.propertiesPanel = key;
      panel.dataset.pluginSource = definition.sourceId ?? "";
      panel.setAttribute("role", "tabpanel");
      panel.hidden = true;
      if (definition.description) {
        const description = document.createElement("p");
        description.className = "properties-note";
        description.textContent = definition.translations?.[document.documentElement.lang]?.[definition.description] ?? definition.description;
        panel.append(description);
      }
      const fields = document.createElement("div");
      fields.className = "properties-form plugin-extra-fields";
      fields.dataset.pluginPropertyTab = key;
      if (definition.actions?.length) {
        const actions = document.createElement("div");
        actions.className = "properties-actions plugin-tab-actions";
        for (const action of definition.actions) {
          if (action.type !== "plugin") continue;
          const button = document.createElement("button");
          button.type = "button";
          button.className = "ghost-button";
          button.dataset.pluginActionSource = action.sourceId ?? "";
          button.textContent = definition.translations?.[document.documentElement.lang]?.[action.label] ?? action.label;
          button.addEventListener("click", async () => {
            if (!game || busy || (action.sourceId && action.sourceId !== game.plugin_id)) return;
            const currentGame = game;
            button.disabled = true;
            button.textContent = t("Refreshing…");
            try {
              const result = await Host.RunPluginAction(action.id, {
                game_id: currentGame.id,
                source: currentGame.plugin_id,
                source_id: currentGame.game_id,
              });
              const url = actionURL(result);
              if (url) {
                await Browser.OpenURL(url);
              } else if (game === currentGame && dialog.open) {
                general.render();
              }
            } catch (error) {
              options.toast(options.error(error), true);
            } finally {
              button.disabled = false;
              button.textContent = definition.translations?.[document.documentElement.lang]?.[action.label] ?? action.label;
            }
          });
          actions.append(button);
        }
        if (actions.childElementCount) panel.append(actions);
      }
      if (definition.page) {
        const pageHost = document.createElement("div");
        pageHost.className = "plugin-properties-page";
        const titleText = definition.translations?.[document.documentElement.lang]?.[definition.title] ?? definition.title;
        const page = createPluginFrame({
          manifest: definition.manifest,
          screenID: definition.id,
          page: definition.page,
          title: titleText,
          game: () => game,
          className: "plugin-properties-page-frame",
        });
        pluginPageFrames.push(page);
        pageHost.append(page.element);
        panel.append(pageHost);
      } else {
        panel.append(fields);
      }
      dialog.querySelector<HTMLElement>(".properties-body")!.append(panel);
      panels.push(panel);
    }
    if (dialog.open && game) {
      const active = tabs.find((button) => button.getAttribute("aria-current") === "page")?.dataset.propertiesTab ?? "general";
      showTab(active);
      general.render();
      for (const page of pluginPageFrames) page.refresh();
    }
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
    setUninstallButton(uninstall, game);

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
    markClean,
    error: options.error,
    dialog,
  });

  // ── Ciclo de vida ────────────────────────────────────────────────────────
  function requestClose(): void {
    if (changes.confirmDiscard()) dialog.close();
  }
  close.addEventListener("click", requestClose);
  uninstall.addEventListener("click", () => {
    if (game) void uninstallGame(game);
  });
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
      void loadPluginTabs().catch((error) => options.toast(options.error(error), true));
      changes.clear();
      general.render();
      fillDetails();
      launch.render();
      artwork.reset();
      artwork.renderCurrent();
      for (const page of pluginPageFrames) page.refresh();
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

