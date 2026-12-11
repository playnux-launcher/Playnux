import * as Host from "../../../bindings/github.com/playnux/ui/host/host.js";
import type { CatalogItem } from "../../../bindings/github.com/playnux/core/app/models.js";
import { t } from "../../i18n";
import { renderEmptyPluginStore, renderInstalledPlugins, renderPluginInfo, renderPluginStore, installedPlugins, type InstalledPlugin, type PluginActions } from "./plugins";
import type { NavigationState } from "./nav";

export interface PluginCatalogControllerOptions {
  catalogList: HTMLElement;
  catalogStatus: HTMLElement;
  installedList: HTMLElement;
  installedStatus: HTMLElement;
  installFileButton: HTMLButtonElement;
  currentPanel: () => string;
  navigationState: () => NavigationState;
  renderNavigation: () => void;
  runOperation: (task: () => Promise<void>, feedback: HTMLElement) => Promise<void>;
  reloadPluginPanels: () => Promise<void>;
  requireRestart: (message: string) => void;
  showPanel: (panel: string, store?: string) => void;
  report: (plugin: InstalledPlugin) => void;
  error: (error: unknown) => string;
}

export interface PluginCatalogController {
  items(): CatalogItem[];
  loaded(): boolean;
  clearDetails(): void;
  refresh(): Promise<void>;
  renderCatalog(): void;
  renderInstalled(): void;
  installPackage(): Promise<void>;
}

/** Owns catalog state and plugin install/update/remove orchestration. */
export function createPluginCatalogController(options: PluginCatalogControllerOptions): PluginCatalogController {
  const { catalogList, catalogStatus, installedList, installedStatus } = options;
  let catalogItems: CatalogItem[] = [];
  let catalogMessage = "";
  let catalogLoaded = false;
  let detailsPlugin: CatalogItem | null = null;
  const installQueue: CatalogItem[] = [];
  const installingIDs = new Set<string>();
  let drainingInstallQueue = false;

  const actions: PluginActions = {
    install: (item) => installPlugin(item),
    update: (item) => installPlugin(item),
    remove: (item) => removePlugin(item),
    openStore: () => options.showPanel("catalog"),
    configure: (plugin) => options.showPanel(plugin.panel, plugin.store),
    open: (item) => {
      detailsPlugin = item;
      renderCatalog();
      renderInstalled();
    },
    close: () => {
      detailsPlugin = null;
      renderCatalog();
      renderInstalled();
    },
    report: options.report,
  };

  function renderCatalog(): void {
    if (detailsPlugin) {
      renderPluginInfo(catalogList, detailsPlugin, actions);
      catalogStatus.textContent = "";
      return;
    }
    if (!catalogItems.length) {
      renderEmptyPluginStore(catalogList, catalogMessage ||
        t("No plugins are available in the catalog yet. Install a plugin package (.zip) from disk to add a store, metadata source, or compatibility plugin."));
      catalogStatus.textContent = "";
      return;
    }
    renderPluginStore(catalogList, catalogItems, actions);
    catalogStatus.textContent = catalogMessage;
  }

  function renderInstalled(): void {
    const plugins = installedPlugins(options.navigationState());
    if (detailsPlugin) renderPluginInfo(installedList, detailsPlugin, actions);
    else renderInstalledPlugins(installedList, plugins, actions);
    installedStatus.textContent = plugins.some((plugin) => !plugin.loaded)
      ? t("Plugins marked “Restart to load” are installed; their code starts with the next Playnux launch.")
      : "";
  }

  async function refresh(): Promise<void> {
    catalogStatus.textContent = t("Loading…");
    try {
      const catalog = await Host.GetPluginCatalog();
      catalogItems = catalog.items ?? [];
      catalogMessage = catalog.warning
        ? t("The official catalog could not be loaded. You can still install a plugin package from disk.")
        : "";
    } catch (error) {
      catalogItems = [];
      catalogMessage = options.error(error);
    }
    catalogLoaded = true;
    catalogStatus.title = catalogMessage;
    if (detailsPlugin) detailsPlugin = catalogItems.find((item) => item.id === detailsPlugin!.id) ?? null;
    renderCatalog();
    renderInstalled();
    options.renderNavigation();
  }

  async function reloadPlugins(): Promise<void> {
    await options.reloadPluginPanels();
    await refresh();
  }

  function installPlugin(item: CatalogItem): void {
    const feedback = options.currentPanel() === "installed" ? installedStatus : catalogStatus;
    if (installingIDs.has(item.id)) {
      feedback.textContent = t("{0} is already in the install queue.", item.name || item.id);
      return;
    }
    installingIDs.add(item.id);
    installQueue.push(item);
    feedback.textContent = t("{0} added to the install queue ({1} waiting).", item.name || item.id, installQueue.length);
    void drainInstallQueue(feedback);
  }

  async function drainInstallQueue(feedback: HTMLElement): Promise<void> {
    if (drainingInstallQueue) return;
    drainingInstallQueue = true;
    try {
      while (installQueue.length) {
        const item = installQueue.shift()!;
        feedback.textContent = item.update_available
          ? t("Updating {0}…", item.name || item.id)
          : t("Installing {0}…", item.name || item.id);
        try {
          await Host.InstallPlugin(item.id);
          await reloadPlugins();
          options.requireRestart(t("Installed {0}.", item.name || item.id));
        } catch (error) {
          feedback.textContent = t("{0}: {1}", item.name || item.id, options.error(error));
        } finally {
          installingIDs.delete(item.id);
        }
        if (installQueue.length) {
          feedback.textContent = t("{0} more plugin(s) waiting in the install queue.", installQueue.length);
        }
      }
    } finally {
      drainingInstallQueue = false;
      if (!installQueue.length) feedback.textContent = t("Install queue complete.");
    }
  }

  function removePlugin(item: CatalogItem): void {
    if (!window.confirm(t("Remove {0}? It stops loading after Playnux restarts.", item.name || item.id))) return;
    const feedback = options.currentPanel() === "installed" ? installedStatus : catalogStatus;
    void options.runOperation(async () => {
      feedback.textContent = t("Removing {0}…", item.name || item.id);
      await Host.RemovePlugin(item.id);
      await reloadPlugins();
      options.requireRestart(t("Removed {0}.", item.name || item.id));
    }, feedback);
  }

  async function installPackage(): Promise<void> {
    let path = "";
    try {
      path = await Host.PickPluginPackage();
    } catch (error) {
      catalogStatus.textContent = options.error(error);
      return;
    }
    if (!path) return;
    await options.runOperation(async () => {
      catalogStatus.textContent = t("Installing plugin package…");
      await Host.InstallPluginPackage(path);
      await reloadPlugins();
      options.requireRestart(t("Plugin installed."));
    }, catalogStatus);
  }

  options.installFileButton.addEventListener("click", () => void installPackage());

  return {
    items: () => catalogItems,
    loaded: () => catalogLoaded,
    clearDetails() { detailsPlugin = null; },
    refresh,
    renderCatalog,
    renderInstalled,
    installPackage,
  };
}
