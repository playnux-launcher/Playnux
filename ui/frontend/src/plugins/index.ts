import { t } from "../i18n";
import emulation from "./emulation/settings.html?raw";

import { setup as setupEmulation } from "./emulation";
import type { SettingsContext, SettingsProperty } from "./settings";

interface LibraryPluginSettings {
  view?: string;
  source: string;
  setup?: (root: HTMLElement, context: SettingsContext) => void;
  properties?: (store: SettingsContext["store"]) => SettingsProperty[];
}

export const libraryPlugins: Partial<Record<string, LibraryPluginSettings>> = {
  steam: { source: t("Steam and local libraries") },
  epic: { source: t("Epic Games, Heroic, and Legendary") },
  gog: { source: t("GOG and Heroic") },
  xbox: { source: t("Microsoft account") },
  linux: { source: t("Linux shortcuts and Flatpaks") },
  emulation: { view: emulation, source: t("ROM folders"), setup: setupEmulation },
};
