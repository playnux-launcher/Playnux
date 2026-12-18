import type { Manifest } from "../../bindings/github.com/playnux/core/plugins/api/models.js";
import { language } from "../i18n";
import { createPluginFrame } from "./plugin-frame";
import type { SettingsOperations } from "./settings";

export interface PluginPanel {
  section: HTMLElement;
  refresh: () => Promise<void>;
}

/**
 * Hosts the plugin's own HTML pages inside the plugin settings panel. The
 * System does not generate forms: every screen comes from a `screens[].page`
 * asset and the page talks to the Core through the Playnux bridge.
 */
export function createPluginPanel(manifest: Manifest, _context: SettingsOperations): PluginPanel {
  const section = document.createElement("section");
  section.dataset.integrationPanel = manifest.id;
  section.dataset.pluginPanel = manifest.id;
  section.hidden = true;

  const title = document.createElement("h3");
  title.textContent = pluginText(manifest, manifest.name);
  section.append(title);

  if (manifest.description) {
    const description = document.createElement("p");
    description.className = "plugin-description";
    description.textContent = pluginText(manifest, manifest.description);
    section.append(description);
  }

  const pageFrames: ReturnType<typeof createPluginFrame>[] = [];
  for (const screen of (manifest.screens ?? []).filter((item) => item.page && !item.gameScoped)) {
    const fieldset = document.createElement("fieldset");
    fieldset.className = "desktop-group plugin-settings-page";
    fieldset.dataset.pluginScreen = screen.id;
    if (screen.title !== manifest.name) {
      const legend = document.createElement("legend");
      legend.textContent = pluginText(manifest, screen.title);
      fieldset.append(legend);
    }
    if (screen.description) {
      const description = document.createElement("p");
      description.className = "plugin-description";
      description.textContent = pluginText(manifest, screen.description);
      fieldset.append(description);
    }
    const page = createPluginFrame({
      manifest,
      screenID: screen.id,
      page: screen.page!,
      title: pluginText(manifest, screen.title),
      className: "plugin-settings-page-frame",
      autoResize: true,
    });
    pageFrames.push(page);
    fieldset.append(page.element);
    section.append(fieldset);
  }

  return {
    section,
    refresh: async () => {
      for (const page of pageFrames) page.refresh();
    },
  };
}

function pluginText(manifest: Manifest, english: string): string {
  return manifest.translations?.[language]?.[english] ?? english;
}
