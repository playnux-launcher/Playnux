import * as Host from "../../../bindings/github.com/playnux/ui/host/host.js";
import type { CatalogItem } from "../../../bindings/github.com/playnux/core/api/system/models.js";
import { openPluginPage } from "../../plugins/plugin-page";
import { actionMessage } from "../../plugins/action-result";
import { t } from "../../i18n";
import { renderEmptyPluginStore, renderInstalledPlugins, renderPluginInfo, renderPluginStore, updateInstalledPluginItem, updatePluginStoreItem, installedPlugins, type CatalogInstallState, type InstalledPlugin, type PluginActions, type PluginReadmeState } from "./plugins";
import type { NavigationState } from "./nav";

export interface PluginCatalogControllerOptions {
  catalogList: HTMLElement;
  catalogStatus: HTMLElement;
  catalogQueue: HTMLOListElement;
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
  refreshPluginStatus(): Promise<void>;
  renderCatalog(): void;
  renderInstalled(): void;
  installPackage(): Promise<void>;
}

/** Owns catalog state and plugin install/update/remove orchestration. */
export function createPluginCatalogController(options: PluginCatalogControllerOptions): PluginCatalogController {
  const { catalogList, catalogStatus, catalogQueue, installedList, installedStatus } = options;
  let catalogItems: CatalogItem[] = [];
  let catalogMessage = "";
  let catalogLoaded = false;
  let pluginFailures = new Map<string, string>();
  let detailsPlugin: CatalogItem | null = null;
  const readmeStates = new Map<string, PluginReadmeState>();
  const installQueue: CatalogItem[] = [];
  const installingIDs = new Set<string>();
  const installStates = new Map<string, { name: string; phase: "waiting" | "installing" | "updating" | "installed" | "failed"; error?: string }>();
  let drainingInstallQueue = false;
  let preservedCatalogScroll: number | null = null;

  function catalogScroller(): HTMLElement {
    return catalogList.closest<HTMLElement>(".integrations-content") ?? catalogList;
  }

  function restoreCatalogScroll(scrollTop: number): void {
    const scroller = catalogScroller();
    requestAnimationFrame(() => requestAnimationFrame(() => { scroller.scrollTop = scrollTop; }));
  }

  function installState(item: CatalogItem): CatalogInstallState | undefined {
    const queued = installStates.get(item.id);
    if (queued) {
      if (queued.phase === "installed") return { label: t("Installed"), status: "ready" };
      if (queued.phase === "failed") return { label: t("Failed"), status: "failed", phase: "failed", error: queued.error };
      const label = queued.phase === "waiting" ? t("Waiting") : queued.phase === "updating" ? t("Updating") : t("Installing");
      return { label, status: "working", phase: queued.phase };
    }
    if (pluginFailures.has(item.id)) return { label: t("Disabled after error"), status: "failed" };
    if (!item.installed) return undefined;
    if (item.category === "theme") return { label: t("Installed"), status: "ready" };
    const stores = options.navigationState().stores;
    const store = stores.find((entry) => entry.id === item.id);
    if (store) return { label: store.connected ? t("Connected") : t("Not connected"), status: store.connected ? "ready" : "pending" };
    return options.navigationState().loadedPlugins.has(item.id)
      ? { label: t("Loaded"), status: "ready" }
      : { label: t("Restart to load"), status: "pending" };
  }

  function renderInstallQueue(): void {
    catalogQueue.hidden = installStates.size === 0;
    const currentIDs = new Set<string>();
    for (const [id, state] of installStates) {
      currentIDs.add(id);
      let row = [...catalogQueue.querySelectorAll<HTMLLIElement>("li")]
        .find((candidate) => candidate.dataset.pluginId === id);
      if (!row) {
        row = document.createElement("li");
        row.dataset.pluginId = id;
        catalogQueue.append(row);
      }
      row.dataset.pluginId = id;
      row.dataset.status = state.phase;
      const label = state.phase === "waiting" ? t("Waiting")
        : state.phase === "installing" ? t("Installing")
          : state.phase === "updating" ? t("Updating")
            : state.phase === "installed" ? t("Installed") : t("Failed");
      row.textContent = state.error ? `${state.name} — ${label}: ${state.error}` : `${state.name} — ${label}`;
    }
    for (const row of catalogQueue.querySelectorAll<HTMLLIElement>("li")) {
      if (!currentIDs.has(row.dataset.pluginId ?? "")) row.remove();
    }
  }

  const actions: PluginActions = {
    install: (item) => installPlugin(item),
    update: (item) => installPlugin(item),
    remove: (item) => removePlugin(item),
    openStore: () => options.showPanel("catalog"),
    configure: (plugin) => options.showPanel(plugin.panel, plugin.store),
    open: (item) => {
      detailsPlugin = item;
      loadReadme(item);
      renderCatalog();
      renderInstalled();
    },
    close: () => {
      detailsPlugin = null;
      renderCatalog();
      renderInstalled();
    },
    report: options.report,
    enable: (plugin) => {
      void options.runOperation(async () => {
        await Host.EnablePlugin(plugin.id);
        await options.reloadPluginPanels();
        await refreshPluginStatus();
      }, installedStatus);
    },
    runMenuAction: (plugin, action) => {
      const manifest = options.navigationState().manifests.find((item) => item.id === plugin.id);
      if (!manifest) return;
      if (action.screenId) {
        void openPluginPage(manifest, action.screenId).catch((error) => { installedStatus.textContent = options.error(error); });
      } else if (action.actionId) {
        void options.runOperation(async () => {
          const result = await Host.RunPluginAction(action.actionId!, {});
          installedStatus.textContent = actionMessage(result, t("Done."));
        }, installedStatus);
      }
    },
  };

  function loadReadme(item: CatalogItem): void {
    if (!item.readme_url || readmeStates.has(item.id)) {
      if (!item.readme_url) readmeStates.set(item.id, { status: "missing" });
      return;
    }
    readmeStates.set(item.id, { status: "loading" });
    void Host.GetPluginReadme(item.id).then((result) => {
      readmeStates.set(item.id, result.markdown
        ? { status: "ready", markdown: result.markdown, baseURL: result.base_url }
        : { status: "missing" });
      if (detailsPlugin?.id === item.id) {
        renderCatalog();
        renderInstalled();
      }
    }).catch(() => {
      readmeStates.set(item.id, { status: "failed" });
      if (detailsPlugin?.id === item.id) {
        renderCatalog();
        renderInstalled();
      }
    });
  }

  function renderCatalog(): void {
    if (detailsPlugin) {
      loadReadme(detailsPlugin);
      renderPluginInfo(catalogList, detailsPlugin, actions, installState(detailsPlugin), readmeStates.get(detailsPlugin.id));
      catalogStatus.textContent = "";
      return;
    }
    if (!catalogItems.length) {
      renderEmptyPluginStore(catalogList, catalogMessage ||
        t("No plugins are available in the catalog yet. Install a plugin package (.zip) from disk to add a store, metadata source, or compatibility plugin."));
      catalogStatus.textContent = "";
      return;
    }
    renderPluginStore(catalogList, catalogItems, actions, installState);
    catalogStatus.textContent = catalogMessage;
  }

  function updateCatalogItem(item: CatalogItem): void {
    const state = installState(item);
    if (detailsPlugin?.id === item.id) {
      detailsPlugin = item;
      loadReadme(item);
      renderPluginInfo(catalogList, item, actions, state, readmeStates.get(item.id));
      return;
    }
    updatePluginStoreItem(catalogList, item, actions, state);
    const installed = installedPlugins(options.navigationState()).find((plugin) => plugin.id === item.id);
    if (installed) {
      installed.failure = pluginFailures.get(item.id);
      installed.queueState = state;
      updateInstalledPluginItem(installedList, installed, actions);
    }
  }

  function renderInstalled(): void {
    const plugins = installedPlugins(options.navigationState()).map((plugin) => ({
      ...plugin,
      failure: pluginFailures.get(plugin.id),
      queueState: plugin.item ? installState(plugin.item) : undefined,
    }));
    if (detailsPlugin) renderPluginInfo(installedList, detailsPlugin, actions, undefined, readmeStates.get(detailsPlugin.id));
    else renderInstalledPlugins(installedList, plugins, actions);
    installedStatus.textContent = plugins.some((plugin) => !plugin.loaded)
      ? t("Plugins marked “Restart to load” are installed; their code starts with the next Playnux launch.")
      : "";
  }

  async function refresh(): Promise<void> {
    const scroller = catalogScroller();
    const scrollTopAtStart = preservedCatalogScroll ?? scroller.scrollTop;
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
    try {
      const failures = await Host.GetPluginFailures();
      pluginFailures = new Map((failures ?? []).map((failure) => [failure.plugin_id, failure.message]));
    } catch {
      pluginFailures = new Map();
    }
    catalogLoaded = true;
    catalogStatus.title = catalogMessage;
    if (detailsPlugin) detailsPlugin = catalogItems.find((item) => item.id === detailsPlugin!.id) ?? null;
    const scrollTop = preservedCatalogScroll ?? scroller.scrollTop ?? scrollTopAtStart;
    renderCatalog();
    renderInstalled();
    options.renderNavigation();
    restoreCatalogScroll(scrollTop);
  }

  async function refreshPluginStatus(): Promise<void> {
    try {
      const failures = await Host.GetPluginFailures();
      pluginFailures = new Map((failures ?? []).map((failure) => [failure.plugin_id, failure.message]));
      for (const item of catalogItems) updateCatalogItem(item);
      for (const plugin of installedPlugins(options.navigationState())) {
        plugin.failure = pluginFailures.get(plugin.id);
        plugin.queueState = plugin.item ? installState(plugin.item) : undefined;
        updateInstalledPluginItem(installedList, plugin, actions);
      }
    } catch {
      // The failure notice and notification list still show the error.
    }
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
    if (!drainingInstallQueue) {
      installStates.clear();
      preservedCatalogScroll = catalogScroller().scrollTop;
    }
    installingIDs.add(item.id);
    installQueue.push(item);
    installStates.set(item.id, { name: item.name || item.id, phase: "waiting" });
    renderInstallQueue();
    updateCatalogItem(item);
    feedback.textContent = t("{0} added to the install queue ({1} waiting).", item.name || item.id, installQueue.length);
    void drainInstallQueue(feedback);
  }

  async function drainInstallQueue(feedback: HTMLElement): Promise<void> {
    if (drainingInstallQueue) return;
    drainingInstallQueue = true;
    try {
      while (installQueue.length) {
        const item = installQueue.shift()!;
        const state = installStates.get(item.id);
        if (state) state.phase = item.update_available ? "updating" : "installing";
        renderInstallQueue();
        updateCatalogItem(item);
        feedback.textContent = item.update_available
          ? t("Updating {0}…", item.name || item.id)
          : t("Installing {0}…", item.name || item.id);
        try {
          await Host.InstallPlugin(item.id);
          if (state) state.phase = "installed";
          renderInstallQueue();
          item.installed = true;
          item.installed_version = item.version || item.installed_version;
          item.update_available = false;
          updateCatalogItem(item);
          options.renderNavigation();
          options.requireRestart(t("Installed {0}.", item.name || item.id));
        } catch (error) {
          if (state) {
            state.phase = "failed";
            state.error = options.error(error);
          }
          renderInstallQueue();
          updateCatalogItem(item);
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
      if (!installQueue.length) {
        feedback.textContent = t("Install queue complete.");
        preservedCatalogScroll = null;
      }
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
    refreshPluginStatus,
    renderCatalog,
    renderInstalled,
    installPackage,
  };
}
