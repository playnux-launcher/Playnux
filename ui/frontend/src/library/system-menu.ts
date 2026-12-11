/**
 * The System menu (the toolkit button in the top bar).
 *
 * It only translates the menu items into the actions the rest of the app
 * exposes: the Add game dialog, the Settings tabs, and Big Picture. The menu
 * does not own any state beyond its own open/closed flag.
 */

import { byId } from "../components/ui";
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

  const toggle = (open?: boolean): void => {
    const isExpanded = trigger.getAttribute("aria-expanded") === "true";
    const next = typeof open === "boolean" ? open : !isExpanded;
    trigger.setAttribute("aria-expanded", String(next));
    popover.hidden = !next;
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

  byId("menu-add-game").addEventListener("click", () => {
    toggle(false);
    options.manualAdd.open();
  });
  byId("menu-scan-local").addEventListener("click", () => {
    toggle(false);
    options.settings().open("stores", "linux");
  });
  byId("menu-scan-roms").addEventListener("click", () => {
    toggle(false);
    options.settings().open("stores", "emulation");
  });
  byId("menu-metadata").addEventListener("click", () => {
    toggle(false);
    options.settings().openMetadata();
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
