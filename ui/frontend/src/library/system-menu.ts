/**
 * The System menu (the toolkit button in the top bar).
 *
 * It translates the menu items into the actions the rest of the app exposes:
 * the Add game dialog, the Settings tabs, Big Picture, and plugin app-menu
 * entries declared in `menuActions` with location "app".
 */

import * as Host from "../../bindings/github.com/playnux/ui/host/host.js";
import type { Manifest } from "../../bindings/github.com/playnux/core/plugins/api/models.js";
import { byId } from "../components/ui";
import { language } from "../i18n";
import { messageOf, showToast } from "../shared/feedback";
import { actionMessage } from "../plugins/action-result";
import { openPluginPage } from "../plugins/plugin-page";
import type { ManualAddController } from "./manual-add";
import type { setupSettings } from "../system/settings";

type SettingsController = ReturnType<typeof setupSettings>;

export interface SystemMenuOptions {
  settings: () => SettingsController;
  manualAdd: ManualAddController;
  openBigPicture: () => void;
}

export function setupSystemMenu(options: SystemMenuOptions): void {
  const trigger = byId<HTMLButtonElement>("system-menu-trigger");
  const popover = byId<HTMLElement>("system-menu-popover");
  const pluginItems = byId<HTMLElement>("system-menu-plugin-items");

  const toggle = (open?: boolean): void => {
    const isExpanded = trigger.getAttribute("aria-expanded") === "true";
    const next = typeof open === "boolean" ? open : !isExpanded;
    trigger.setAttribute("aria-expanded", String(next));
    popover.hidden = !next;
    if (next) void renderPluginMenuItems();
  };

  trigger.addEventListener("click", (event) => {
    event.stopPropagation();
    toggle();
  });

  document.addEventListener("click", (event) => {
    if (!trigger.contains(event.target as Node) && !popover.contains(event.target as Node)) {
      toggle(false);
    }
  });

  async function renderPluginMenuItems(): Promise<void> {
    try {
      const [manifests, failures] = await Promise.all([Host.GetPlugins(), Host.GetPluginFailures()]);
      const disabled = new Set((failures ?? []).map((failure) => failure.plugin_id));
      const buttons: HTMLButtonElement[] = [];
      for (const manifest of (manifests ?? []) as Manifest[]) {
        if (disabled.has(manifest.id)) continue;
        for (const action of manifest.menuActions ?? []) {
          if (action.location !== "app") continue;
          const label = manifest.translations?.[language]?.[action.label] ?? action.label;
          const button = document.createElement("button");
          button.type = "button";
          button.className = "menu-item";
          button.textContent = `${manifest.name} · ${label}`;
          button.addEventListener("click", () => {
            toggle(false);
            if (action.screenId) {
              void openPluginPage(manifest, action.screenId).catch((error) => showToast(messageOf(error), true));
            } else if (action.actionId) {
              void Host.RunPluginAction(action.actionId, {})
                .then((result) => { const message = actionMessage(result, ""); if (message) showToast(message); })
                .catch((error) => showToast(messageOf(error), true));
            }
          });
          buttons.push(button);
        }
      }
      pluginItems.replaceChildren(...buttons);
      pluginItems.hidden = buttons.length === 0;
    } catch (error) {
      showToast(messageOf(error), true);
    }
  }

  byId("menu-add-game").addEventListener("click", () => {
    toggle(false);
    options.manualAdd.open();
  });
  byId("menu-scan-roms").addEventListener("click", () => {
    toggle(false);
    options.settings().open("stores", "emulation");
  });
  byId("menu-metadata").addEventListener("click", () => {
    toggle(false);
    options.settings().openMetadata();
  });
  byId("menu-sync-libraries").addEventListener("click", () => {
    toggle(false);
    options.settings().syncAll();
  });
  byId("menu-plugins").addEventListener("click", () => {
    toggle(false);
    // Stores and metadata are plugins too, so one tab holds them all.
    options.settings().open("plugins");
  });
  byId("menu-settings").addEventListener("click", () => {
    toggle(false);
    options.settings().open("appearance");
  });
  byId("menu-big-picture").addEventListener("click", () => {
    toggle(false);
    options.openBigPicture();
  });
}
