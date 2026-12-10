import { Browser } from "@wailsio/runtime";

import * as Host from "../../../bindings/github.com/playnux/ui/host/host.js";
import type { Game } from "../../../bindings/github.com/playnux/core/models/models.js";
import type { CatalogItem, LibrarySettings, MetadataSettings, StoreInfo, Theme } from "../../../bindings/github.com/playnux/core/app/models.js";
import type { Manifest } from "../../../bindings/github.com/playnux/core/pluginapi/models.js";

import { applyFontScale, DEFAULT_UI_SETTINGS, MAX_FONT_SCALE, MIN_FONT_SCALE, type UISettingsLike } from "../../theme/appearance";
import { createBackgroundDownloads } from "../background-downloads";
import { libraryPlugins } from "../../plugins";
import { button, byId, facts } from "../../components/ui";
import { setSettingState, type SettingsProperty } from "../../plugins/settings";
import { createPluginPanel } from "../../plugins/plugin-settings";
import { language, setLanguage, translateStatic, t } from "../../i18n";
import { storeLabel } from "../../shared/format";
import { createSettingsNav, type NavigationState } from "./nav";
import {
  installedPlugins,
  renderEmptyPluginStore,
  renderInstalledPlugins,
  renderPluginInfo,
  renderPluginStore,
  type InstalledPlugin,
} from "./plugins";

type Panel = string;

interface Options {
  stores: () => StoreInfo[];
  games: () => Game[];
  filteredGames: () => Game[];
  selected: () => Game | null;
  addGame: () => void;
  reload: (discoverNew?: boolean) => Promise<void>;
  applyDownloads: (games: Game[]) => void;
  error: (error: unknown) => string;
  recordGameError: (game: string, action: string, message: string) => void;
  report: (message: string, error?: boolean) => void;
  applyAppearance: (settings: UISettingsLike) => void;
}

// Filled in from the registered manifests: no plugin ID is hardcoded in the
// frontend.
let metadataSources: Record<string, string> = { store: t("Official game store") };
let defaultPriority: string[] = ["store"];

export function setupSettings(options: Options) {
  const dialog = byId<HTMLDialogElement>("integrations-dialog");
  const status = byId("integrations-status");
  const metadataDialog = byId<HTMLDialogElement>("metadata-dialog");
  const metadataStatus = byId("metadata-status");
  const storeProperties = byId("integration-store-properties");
  const storeActions = byId("integration-store-actions");
  const storeName = byId("integration-store-name");
  const storeSource = byId("integration-store-source");
  const storeState = byId("integration-store-state");
  const appearanceForm = byId<HTMLFormElement>("appearance-form");
  const appearanceScale = byId<HTMLInputElement>("appearance-font-size");
  const appearanceRange = byId<HTMLInputElement>("appearance-font-range");
  const appearanceLanguage = byId<HTMLSelectElement>("appearance-language");
  const appearanceStatus = byId("appearance-status");
  const appearanceSave = byId<HTMLButtonElement>("appearance-save");
  const syncLibraries = byId<HTMLButtonElement>("sync-libraries");
  const reportProblem = byId<HTMLTextAreaElement>("report-problem");
  const reportSystem = byId("report-system");
  const reportStatus = byId("report-status");
  let appearanceRequest = 0;
  let savedFontScale = DEFAULT_UI_SETTINGS.font_scale;
  let savedGPU = DEFAULT_UI_SETTINGS.gpu_acceleration;
  // Kept so saving appearance never overrides the view the toolbar button
  // already persists.
  let savedView = DEFAULT_UI_SETTINGS.view_mode;
  let fontPreview = false;
  const railRoot = byId("settings-rail");
  const installedList = byId("plugin-installed");
  const installedStatus = byId("plugin-installed-status");
  const installedProgress = byId("plugin-installed-progress");
  const policyForm = byId<HTMLFormElement>("metadata-policy");
  const sourceList = byId("metadata-sources");
  const automatic = byId<HTMLInputElement>("metadata-auto");
  const storeConfig = byId("integration-store-config");
  const catalogList = byId("plugin-catalog");
  const catalogStatus = byId("plugin-catalog-status");
  const catalogProgress = byId("plugin-catalog-progress");
  const catalogInstallFile = byId<HTMLButtonElement>("plugin-catalog-install-file");
  const content = byId("integration-content");
  const restartButton = byId<HTMLButtonElement>("integrations-restart");
  const providerStates = new Map<string, () => Promise<void>>();
  let busy = false;
  let currentPanel: Panel = "stores";
  let activeStore = "";
  let metadataGame: Game | null = null;
  let sourceOrder: string[] = [...defaultPriority];
  let activeSources = new Set<string>(defaultPriority);
  let pluginsLoaded = false;
  let libraryPriority: string[] = [];
  let pluginManifests: Manifest[] = [];
  let catalogItems: CatalogItem[] = [];
  /** Catalog plugin whose information screen is open. */
  let detailsPlugin: CatalogItem | null = null;
  let catalogMessage = "";
  let catalogLoaded = false;
  /** A plugin was installed or removed and only loads on the next launch. */
  let restartPending = false;
  const downloads = createBackgroundDownloads(options.error);

  const nav = createSettingsNav(railRoot, {
    select: (panel, store) => {
      // Choosing a tab leaves the plugin information screen.
      detailsPlugin = null;
      showPanel(panel, store);
    },
  });

  function navigationState(): NavigationState {
    return {
      panel: currentPanel,
      store: activeStore,
      stores: options.stores(),
      manifests: pluginManifests,
      catalog: catalogItems,
      loadedPlugins: new Set(pluginManifests.map((manifest) => manifest.id)),
      localSources: new Set(Object.entries(libraryPlugins)
        .filter(([, plugin]) => plugin?.local)
        .map(([id]) => id)),
      providerPanels: new Set(providerStates.keys()),
    };
  }

  function showPanel(panel: Panel, store?: string): void {
    if (store) activeStore = store;
    const enteringStores = panel === "stores" && (!dialog.open || currentPanel !== "stores" || !!store);
    if (currentPanel === "appearance" && panel !== currentPanel) restoreFontPreview();
    currentPanel = panel;
    content.scrollTop = 0;
    status.textContent = "";
    syncLibraries.hidden = panel !== "stores" && panel !== "library";
    appearanceSave.hidden = appearanceStatus.hidden = panel !== "appearance";
    renderStores(enteringStores);
    dialog.querySelectorAll<HTMLElement>("[data-integration-panel]").forEach((section) => {
      section.hidden = section.dataset.integrationPanel !== panel;
    });
    nav.render(navigationState());
    if ((panel === "catalog" || panel === "installed") && !catalogLoaded) void refreshPluginCatalog();
    if (panel === "library") void renderLibrarySettings();
    if (panel === "report") void renderReport();
    if (panel === "appearance") void renderAppearance();
    if (panel === "catalog") void renderCatalog();
    if (panel === "installed") void renderInstalled();
    if (panel === "downloads") showMetadataPolicy(null, false);
  }

  function renderLibraryPriority(focusID?: string, focusStep?: number): void {
    const list = byId("library-priority");
    const names = new Map(options.stores().map((store) => [store.id, storeLabel(store)]));
    list.replaceChildren(...libraryPriority.map((id, index) => {
      const row = document.createElement("li");
      const label = document.createElement("span");
      label.textContent = names.get(id) ?? id;
      const rank = document.createElement("span");
      rank.className = "library-priority-rank";
      rank.textContent = String(index + 1);
      rank.setAttribute("aria-hidden", "true");
      row.append(rank, label);
      for (const [step, symbol, description] of [[-1, "↑", t("Move up")], [1, "↓", t("Move down")]] as const) {
        const target = index + step;
        const move = button(symbol, () => {
          [libraryPriority[index], libraryPriority[target]] = [libraryPriority[target], libraryPriority[index]];
          renderLibraryPriority(id, step);
        });
        move.setAttribute("aria-label", `${description} ${names.get(id) ?? id}`);
        move.dataset.direction = String(step);
        move.disabled = target < 0 || target >= libraryPriority.length;
        row.append(move);
      }
      if (id === focusID) {
        const preferred = row.querySelector<HTMLButtonElement>(`button[data-direction="${focusStep}"]:not(:disabled)`);
        const fallback = row.querySelector<HTMLButtonElement>("button:not(:disabled)");
        queueMicrotask(() => (preferred ?? fallback)?.focus());
      }
      return row;
    }));
  }

  async function renderLibrarySettings(): Promise<void> {
    const statusLine = byId("library-status");
    try {
      const settings: LibrarySettings = await Host.GetLibrarySettings();
      byId<HTMLInputElement>("library-unify").checked = settings.unify;
      const known = new Set(options.stores().map((store) => store.id));
      libraryPriority = (settings.priority ?? []).filter((id) => known.has(id));
      for (const id of known) {
        if (!libraryPriority.includes(id)) libraryPriority.push(id);
      }
      renderLibraryPriority();
      statusLine.textContent = "";
    } catch (error) {
      statusLine.textContent = options.error(error);
    }
  }

  async function saveLibrarySettings(): Promise<void> {
    const statusLine = byId("library-status");
    statusLine.textContent = t("Saving…");
    try {
      await Host.SaveLibrarySettings({
        unify: byId<HTMLInputElement>("library-unify").checked,
        priority: libraryPriority,
      });
      await options.reload(false);
      statusLine.textContent = t("Preferences saved.");
    } catch (error) {
      statusLine.textContent = options.error(error);
    }
  }

  async function clearLibrary(): Promise<void> {
    const statusLine = byId("library-status");
    if (!window.confirm(t("Clear the library? All imported games and local folders will be removed. Connected accounts keep their settings."))) {
      return;
    }
    statusLine.textContent = t("Clearing library…");
    try {
      await Host.ClearLibrary();
      await options.reload(false);
      await renderLibrarySettings();
      statusLine.textContent = t("Library cleared.");
    } catch (error) {
      statusLine.textContent = options.error(error);
    }
  }

  function renderSourceOrder(focusSource?: string, focusStep?: number): void {
    sourceList.replaceChildren(...sourceOrder.map((source, index) => {
      const row = document.createElement("li");
      const label = document.createElement("label");
      const toggle = document.createElement("input");
      toggle.type = "checkbox";
      toggle.checked = activeSources.has(source);
      toggle.addEventListener("change", () => {
        if (toggle.checked) activeSources.add(source);
        else activeSources.delete(source);
      });
      label.append(toggle, metadataSources[source] ?? source);
      row.append(label);
      for (const [step, symbol, description] of [[-1, "↑", t("Move up")], [1, "↓", t("Move down")]] as const) {
        const target = index + step;
        const move = button(symbol, () => {
          [sourceOrder[index], sourceOrder[target]] = [sourceOrder[target], sourceOrder[index]];
          renderSourceOrder(source, step);
        });
        move.setAttribute("aria-label", `${description} ${metadataSources[source] ?? source}`);
        move.disabled = target < 0 || target >= sourceOrder.length;
        row.append(move);
        if (source === focusSource && step === focusStep) {
          queueMicrotask(() => (move.disabled ? toggle : move).focus());
        }
      }
      return row;
    }));
  }

  function renderPolicy(settings: MetadataSettings): void {
    automatic.checked = settings.policy.automatic;
    const saved = (settings.policy.sources ?? []).filter((id) => defaultPriority.includes(id));
    activeSources = new Set(saved);
    sourceOrder = [...saved, ...defaultPriority.filter((source) => !activeSources.has(source))];
    const mode = settings.policy.mode === "replace" ? "replace" : "missing";
    policyForm.querySelector<HTMLInputElement>(`input[name="metadata-mode"][value="${mode}"]`)!.checked = true;
    renderSourceOrder();
  }

  function restoreFontPreview(): void {
    appearanceRequest++;
    if (fontPreview) {
      applyFontScale(savedFontScale);
      fontPreview = false;
    }
  }

  function previewFontScale(scale: number): void {
    if (!Number.isInteger(scale) || scale < MIN_FONT_SCALE || scale > MAX_FONT_SCALE) return;
    appearanceScale.value = appearanceRange.value = String(scale);
    applyFontScale(scale);
    fontPreview = scale !== savedFontScale;
  }

  // The theme picker lists the builtin theme and every installed theme package.
  // Installing or removing a theme shows up the next time this screen opens.
  function renderThemeOptions(themes: Theme[], selected: string): void {
    const select = byId<HTMLSelectElement>("appearance-theme");
    const eligible = themes.filter((theme) => theme.surface !== "big-picture");
    select.replaceChildren(...eligible.map((theme) => new Option(theme.name, theme.id)));
    select.value = eligible.some((theme) => theme.id === selected) ? selected : "theme-playnite-dark";
  }

  // Big Picture has its own slot: it lists the themes that declare that
  // surface, plus the option to follow the library theme.
  function renderBigPictureThemeOptions(themes: Theme[], selected: string): void {
    const select = byId<HTMLSelectElement>("appearance-big-picture-theme");
    const eligible = themes.filter((theme) => theme.surface === "big-picture" || theme.surface === "both");
    select.replaceChildren(
      new Option(t("Use the library theme"), ""),
      ...eligible.map((theme) => new Option(theme.name, theme.id)),
    );
    select.value = eligible.some((theme) => theme.id === selected) ? selected : "";
  }

  async function renderAppearance(): Promise<void> {
    const request = ++appearanceRequest;
    appearanceForm.inert = true;
    appearanceSave.disabled = true;
    appearanceStatus.textContent = t("Loading…");
    try {
      const [settings, themes] = await Promise.all([Host.GetUISettings(), Host.GetThemes()]);
      if (request !== appearanceRequest) return;
      savedFontScale = applyFontScale(settings.font_scale);
      savedGPU = settings.gpu_acceleration;
      fontPreview = false;
      appearanceScale.value = appearanceRange.value = String(savedFontScale);
      appearanceLanguage.value = language;
      renderThemeOptions(themes ?? [], settings.theme);
      renderBigPictureThemeOptions(themes ?? [], settings.big_picture_theme ?? "");
      savedView = settings.view_mode;
      byId<HTMLInputElement>("appearance-transitions").checked = !settings.transitions;
      byId<HTMLInputElement>("appearance-gpu").checked = settings.gpu_acceleration;
      byId<HTMLInputElement>("appearance-bg-trailer").checked = settings.background_trailer;
      byId<HTMLInputElement>("appearance-bp-trailer").checked = settings.big_picture_trailer;
      appearanceStatus.textContent = "";
      appearanceSave.disabled = false;
    } catch (error) {
      if (request === appearanceRequest) appearanceStatus.textContent = options.error(error);
    } finally {
      if (request === appearanceRequest) appearanceForm.inert = false;
    }
  }

  const localImport = (id: string) => libraryPlugins[id]?.importsInstalled === true;

  async function operation(
    callback: () => Promise<void>,
    target: HTMLElement = dialog,
    feedback = target === metadataDialog ? metadataStatus : status,
  ): Promise<void> {
    if (busy) return;
    busy = true;
    const controls = Array.from(target.querySelectorAll<HTMLInputElement | HTMLSelectElement | HTMLButtonElement>(
      "button:not(.desktop-close), input, select",
    )).filter((control) => !control.inert);
    target.setAttribute("aria-busy", "true");
    const progress = feedback === catalogStatus ? catalogProgress : feedback === installedStatus ? installedProgress : null;
    if (progress) progress.hidden = false;
    controls.forEach((control) => { control.inert = true; });
    try {
      await callback();
    } catch (error) {
      feedback.textContent = options.error(error);
    } finally {
      busy = false;
      target.removeAttribute("aria-busy");
      if (progress) progress.hidden = true;
      controls.forEach((control) => { control.inert = false; });
    }
  }

  // The Core checks SHA-256 and apiVersion before installing. The catalog is
  // the single source for both plugin tabs: what can be installed and what is
  // already installed, with or without the online registry.
  async function refreshPluginCatalog(): Promise<void> {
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
    // Keep an open information screen on the refreshed item.
    if (detailsPlugin) detailsPlugin = catalogItems.find((item) => item.id === detailsPlugin!.id) ?? null;
    renderCatalog();
    renderInstalled();
    nav.render(navigationState());
  }

  const pluginActions = {
    install: (item: CatalogItem) => installPlugin(item),
    update: (item: CatalogItem) => installPlugin(item),
    remove: (item: CatalogItem) => removePlugin(item),
    openStore: () => showPanel("catalog"),
    configure: (plugin: InstalledPlugin) => showPanel(plugin.panel, plugin.store),
    open: (item: CatalogItem) => {
      detailsPlugin = item;
      renderCatalog();
      renderInstalled();
    },
    close: () => {
      detailsPlugin = null;
      renderCatalog();
      renderInstalled();
    },
  };

  function renderCatalog(): void {
    if (detailsPlugin) {
      renderPluginInfo(catalogList, detailsPlugin, pluginActions);
      catalogStatus.textContent = "";
      return;
    }
    if (!catalogItems.length) {
      renderEmptyPluginStore(catalogList, catalogMessage ||
        t("No plugins are available in the catalog yet. Install a plugin package (.zip) from disk to add a store, metadata source, or compatibility plugin."));
      catalogStatus.textContent = "";
      return;
    }
    renderPluginStore(catalogList, catalogItems, pluginActions);
    catalogStatus.textContent = catalogMessage;
  }

  function renderInstalled(): void {
    const plugins = installedPlugins(navigationState());
    if (detailsPlugin) renderPluginInfo(installedList, detailsPlugin, pluginActions);
    else renderInstalledPlugins(installedList, plugins, pluginActions);
    installedStatus.textContent = plugins.some((plugin) => !plugin.loaded)
      ? t("Plugins marked “Restart to load” are installed; their code starts with the next Playnux launch.")
      : "";
  }

  // Install and remove touch the plugin folder, so the manifest cache and the
  // catalog must be rebuilt before the next screen render. Without this the new
  // plugin stayed invisible until the app restarted.
  async function reloadPlugins(): Promise<void> {
    pluginsLoaded = false;
    await loadPluginPanels();
    await refreshPluginCatalog();
  }

  // Plugin code only loads on the next launch. The footer keeps a restart
  // button available instead of a message telling the user to quit by hand.
  function requireRestart(message: string): void {
    restartPending = true;
    restartButton.hidden = false;
    status.textContent = message;
  }

  function installPlugin(item: CatalogItem): void {
    const feedback = currentPanel === "installed" ? installedStatus : catalogStatus;
    void operation(async () => {
      feedback.textContent = item.update_available
        ? t("Updating {0}…", item.name || item.id)
        : t("Installing {0}…", item.name || item.id);
      await Host.InstallPlugin(item.id);
      await reloadPlugins();
      requireRestart(t("Installed {0}.", item.name || item.id));
    }, dialog, feedback);
  }

  async function installPluginFile(): Promise<void> {
    let path = "";
    try {
      path = await Host.PickPluginPackage();
    } catch (error) {
      catalogStatus.textContent = options.error(error);
      return;
    }
    if (!path) return;
    await operation(async () => {
      catalogStatus.textContent = t("Installing plugin package…");
      await Host.InstallPluginPackage(path);
      await reloadPlugins();
      requireRestart(t("Plugin installed."));
    }, dialog, catalogStatus);
  }

  function removePlugin(item: CatalogItem): void {
    if (!window.confirm(t("Remove {0}? It stops loading after Playnux restarts.", item.name || item.id))) {
      return;
    }
    const feedback = currentPanel === "installed" ? installedStatus : catalogStatus;
    void operation(async () => {
      feedback.textContent = t("Removing {0}…", item.name || item.id);
      await Host.RemovePlugin(item.id);
      await reloadPlugins();
      requireRestart(t("Removed {0}.", item.name || item.id));
    }, dialog, feedback);
  }

  function renderStores(remount = false): void {
    const stores = options.stores();
    const selected = stores.find((store) => store.id === activeStore) ?? stores[0];
    activeStore = selected?.id ?? "";
    storeName.textContent = selected ? storeLabel(selected) : t("Libraries");
    storeProperties.replaceChildren();
    storeActions.replaceChildren();
    storeProperties.hidden = true;
    storeState.hidden = false;
    if (!selected) {
      setSettingState(storeState, t("No integration available"), "unavailable");
      storeSource.textContent = "";
      storeConfig.replaceChildren();
      delete storeConfig.dataset.plugin;
      return;
    }
    const plugin = libraryPlugins[selected.id];
    const local = plugin?.local;
    storeSource.textContent = plugin?.source ?? t("Online library");
    if (selected.login_unavailable_reason) {
      setSettingState(storeState, t("Unavailable"), "unavailable");
    } else {
      setSettingState(storeState,
        local ? t("Local source") : selected.connected ? t("Account connected") : t("Account not connected"),
        local ? "local" : selected.connected ? "ready" : "pending",
      );
    }
    const properties: SettingsProperty[] = [
      ...(plugin?.properties?.(selected) ?? []),
      ...(selected.clients ?? []).map((client): SettingsProperty => ({
        label: client.name,
        value: client.installed ? t("Detected") : t("Not installed"),
        state: client.installed ? "ready" : "unavailable",
      })),
    ];
    facts(storeProperties, properties);
    if (selected.connected) storeActions.append(button(t("Sync library"), () => queueLibrarySync([selected])));
    if (localImport(selected.id)) storeActions.append(button(t("Import installed games"), () => queueLibrarySync([selected], true)));
    if (currentPanel === "stores" && (remount || storeConfig.dataset.plugin !== selected.id)) {
      storeConfig.dataset.plugin = selected.id;
      storeConfig.innerHTML = plugin?.view ?? "";
      translateStatic(storeConfig);
      plugin?.setup?.(storeConfig, {
        store: selected,
        status,
        run: (task, feedback) => operation(task, dialog, feedback),
        reload: options.reload,
        sync: () => queueLibrarySync([{ ...selected, connected: true }]),
        error: options.error,
        report: options.report,
      });
    }
  }

  function queueLibrarySync(stores: StoreInfo[], installedOnly = false): void {
    const available = stores.filter((store) => store.connected || localImport(store.id));
    if (!available.length) {
      status.textContent = t("No library available to sync.");
      return;
    }
    dialog.close();
    downloads.enqueue(
      t("Libraries"),
      available,
      async (store) => {
        try {
          if (installedOnly || !store.connected) {
            await Host.ImportInstalledGames(store.id);
          } else {
            await Host.SyncStore(store.id);
          }
        } catch (error) {
          throw new Error(`${storeLabel(store)}: ${options.error(error)}`, { cause: error });
        }
      },
      () => options.reload(true),
    );
  }

  function open(panel: Panel, storeID?: string, message = ""): void {
    if (busy) return;
    if (panel === "plugins") {
      panel = "catalog";
    }
    // With no store plugin installed there is nothing to configure;
    // send the user straight to the catalog so they can install one.
    if (panel === "stores" && !options.stores().length) {
      panel = "catalog";
    }
    void loadPluginPanels();
    if (storeID) activeStore = storeID;
    showPanel(panel);
    status.textContent = message;
    restartButton.hidden = !restartPending;
    if (!dialog.open) dialog.showModal();
    if (panel === "catalog" || panel === "installed") void refreshPluginCatalog();
    void refreshProviders();
  }

  async function refreshProviders(): Promise<void> {
    try {
      await Promise.all([...providerStates.values()].map((refresh) => refresh()));
    } catch (error) {
      status.textContent = options.error(error);
    }
  }

  // Builds the settings tabs from the manifests. A new plugin appears here
  // without needing HTML or a fixed list in the frontend.
  async function loadPluginPanels(): Promise<void> {
    if (pluginsLoaded) return;
    pluginsLoaded = true;
    try {
      const manifests = (await Host.GetPlugins()) ?? [];
      pluginManifests = manifests;
      // Stores have dedicated panels (login, folders, emulators), but a store
      // that declares settingsSchema also gets the generic form.
      const panels = manifests.filter((manifest) =>
        manifest.kind !== "store" || (manifest.settings?.length ?? 0) > 0);
      const metadata = manifests.filter((manifest) => manifest.kind === "metadata");
      metadataSources = { store: t("Official game store") };
      for (const manifest of metadata) metadataSources[manifest.id] = manifest.name;
      defaultPriority = ["store", ...metadata.map((manifest) => manifest.id)];
      sourceOrder = [...defaultPriority];
      activeSources = new Set(defaultPriority);
      providerStates.clear();
      content.querySelectorAll("[data-plugin-panel]").forEach((node) => node.remove());
      for (const manifest of panels) {
        const panel = createPluginPanel(manifest, {
          status,
          run: (task) => operation(task),
          error: options.error,
          report: options.report,
        });
        content.append(panel.section);
        translateStatic(panel.section);
        providerStates.set(manifest.id, panel.refresh);
      }
      await refreshProviders();
      // A removed plugin takes its panel with it; fall back to the Installed
      // list instead of leaving an empty content area.
      const existingPanels = new Set(Array.from(content.querySelectorAll<HTMLElement>("[data-integration-panel]"))
        .map((node) => node.dataset.integrationPanel));
      if (!existingPanels.has(currentPanel)) currentPanel = "installed";
      if (dialog.open) showPanel(currentPanel);
      nav.render(navigationState());
    } catch (error) {
      pluginsLoaded = false;
      status.textContent = options.error(error);
    }
  }

  // The report page fills a GitHub issue with what the user wrote plus the
  // environment details that usually explain a bug.
  const issueTracker = "https://github.com/Ywtoo/Playnux/issues/new";
  let reportVersion = "";

  function graphicsAdapter(): string {
    try {
      const canvas = document.createElement("canvas");
      const context = canvas.getContext("webgl");
      if (!context) return "";
      const info = context.getExtension("WEBGL_debug_renderer_info");
      const value = info ? context.getParameter(info.UNMASKED_RENDERER_WEBGL) : context.getParameter(context.RENDERER);
      return typeof value === "string" ? value : "";
    } catch {
      return "";
    }
  }

  function reportFacts(): Array<[string, string]> {
    const factsList: Array<[string, string]> = [
      [t("Playnux version"), reportVersion],
      [t("Operating system"), navigator.platform || ""],
      [t("Processor threads"), navigator.hardwareConcurrency ? String(navigator.hardwareConcurrency) : ""],
      [t("Graphics"), graphicsAdapter()],
      [t("Screen"), `${window.screen.width}×${window.screen.height} @${window.devicePixelRatio || 1}x`],
      [t("Language"), language],
    ];
    return factsList.filter(([, value]) => Boolean(value));
  }

  function reportBody(): string {
    const problem = reportProblem.value.trim() || t("Describe the problem here.");
    const details = reportFacts().map(([name, value]) => `- ${name}: ${value}`).join("\n");
    return `${problem}\n\n### ${t("System")}\n${details}\n\n### ${t("Logs")}\n${t("Attach the Playnux log or the terminal output if you have it.")}`;
  }

  async function renderReport(): Promise<void> {
    reportStatus.textContent = "";
    if (!reportVersion) {
      try {
        reportVersion = await Host.GetVersion();
      } catch {
        reportVersion = "";
      }
    }
    reportSystem.replaceChildren(...reportFacts().map(([name, value]) => {
      const row = document.createElement("div");
      const key = document.createElement("dt");
      key.textContent = name;
      const detail = document.createElement("dd");
      detail.textContent = value;
      row.append(key, detail);
      return row;
    }));
  }

  function openReport(): void {
    if (!reportProblem.value.trim()) {
      reportProblem.focus();
      reportStatus.textContent = t("Describe the problem before opening the issue.");
      return;
    }
    const title = reportProblem.value.trim().split("\n")[0].slice(0, 90) || t("Problem report");
    const url = `${issueTracker}?title=${encodeURIComponent(title)}&body=${encodeURIComponent(reportBody())}`;
    reportStatus.textContent = t("Opening GitHub…");
    void Browser.OpenURL(url).then(() => {
      reportStatus.textContent = t("GitHub opened in your browser.");
    }).catch((error) => {
      reportStatus.textContent = options.error(error);
    });
  }

  function openMetadata(game = options.selected()): void {
    showMetadataPolicy(game, true);
  }

  function showMetadataPolicy(game: Game | null, modal: boolean): void {
    if (busy || metadataDialog.open) return;
    const target = modal ? metadataDialog : byId("settings-downloads");
    target.append(policyForm);
    byId("metadata-done").hidden = !modal;
    metadataGame = game;
    const selection = policyForm.querySelector<HTMLInputElement>('[value="selected"]')!;
    selection.disabled = !game;
    selection.checked = !!game;
    if (!game) policyForm.querySelector<HTMLInputElement>('[value="all"]')!.checked = true;
    sourceList.replaceChildren();
    metadataStatus.textContent = t("Loading settings…");
    if (modal) metadataDialog.showModal();
    void operation(async () => {
      await loadPluginPanels();
      renderPolicy(await Host.GetMetadataSettings());
      metadataStatus.textContent = "";
    }, target, metadataStatus);
  }

  async function savePolicy(): Promise<MetadataSettings["policy"]> {
    const sources = sourceOrder.filter((source) => activeSources.has(source));
    const mode = policyForm.querySelector<HTMLInputElement>('input[name="metadata-mode"]:checked')?.value ?? "missing";
    await Host.SaveMetadataPolicy(automatic.checked, sources, mode);
    return { automatic: automatic.checked, sources, mode };
  }

  function enqueueMetadata(ids: string[], policy: MetadataSettings["policy"]): void {
    const names = new Map(options.games().map((game) => [game.id, game.name]));
    downloads.enqueue(
      t("Metadata"),
      [...new Set(ids)],
      async (id) => {
        try {
          return await Host.DownloadGameMetadata(id, policy.sources, policy.mode);
        } catch (error) {
          options.recordGameError(names.get(id) || t("Library game"), t("Metadata"), options.error(error));
          throw error;
        }
      },
      (games) => options.applyDownloads(games.filter((game): game is Game => game !== null)),
    );
  }

  catalogInstallFile.addEventListener("click", () => void installPluginFile());
  byId("library-save").addEventListener("click", () => void saveLibrarySettings());
  byId("report-open").addEventListener("click", () => openReport());
  byId("library-sync-stores").addEventListener("click", () => {
    byId("library-sync-status").textContent = t("Syncing every connected library…");
    options.report(t("Syncing every connected library…"));
    queueLibrarySync(options.stores());
  });
  byId("library-fetch-data").addEventListener("click", () => {
    byId("library-sync-status").textContent = t("Choose the scope to download metadata and artwork again.");
    options.report(t("Fetching game data…"));
    openMetadata(null);
  });
  byId("library-add-game").addEventListener("click", () => {
    dialog.close();
    options.addGame();
  });
  byId("library-clear").addEventListener("click", () => void clearLibrary());

  byId("appearance-reset").addEventListener("click", () => {
    if (appearanceForm.inert || appearanceSave.disabled) return;
    byId<HTMLSelectElement>("appearance-theme").value = DEFAULT_UI_SETTINGS.theme;
    byId<HTMLSelectElement>("appearance-big-picture-theme").value = DEFAULT_UI_SETTINGS.big_picture_theme;
    byId<HTMLInputElement>("appearance-transitions").checked = !DEFAULT_UI_SETTINGS.transitions;
    byId<HTMLInputElement>("appearance-gpu").checked = DEFAULT_UI_SETTINGS.gpu_acceleration;
    byId<HTMLInputElement>("appearance-bg-trailer").checked = DEFAULT_UI_SETTINGS.background_trailer;
    byId<HTMLInputElement>("appearance-bp-trailer").checked = DEFAULT_UI_SETTINGS.big_picture_trailer;
    previewFontScale(DEFAULT_UI_SETTINGS.font_scale);
    appearanceStatus.textContent = t("Default appearance staged. Save to apply it.");
  });

  appearanceScale.addEventListener("input", () => previewFontScale(appearanceScale.valueAsNumber));
  appearanceRange.addEventListener("input", () => previewFontScale(appearanceRange.valueAsNumber));
  appearanceForm.addEventListener("submit", (event) => {
    event.preventDefault();
    void operation(async () => {
      const settings: UISettingsLike = {
        language,
        theme: byId<HTMLSelectElement>("appearance-theme").value,
        big_picture_theme: byId<HTMLSelectElement>("appearance-big-picture-theme").value,
        font_scale: appearanceScale.valueAsNumber,
        view_mode: savedView,
        transitions: !byId<HTMLInputElement>("appearance-transitions").checked,
        gpu_acceleration: byId<HTMLInputElement>("appearance-gpu").checked,
        background_trailer: byId<HTMLInputElement>("appearance-bg-trailer").checked,
        big_picture_trailer: byId<HTMLInputElement>("appearance-bp-trailer").checked,
      };
      appearanceStatus.textContent = t("Saving…");
      await Host.SaveUISettings(settings);
      if (appearanceLanguage.value !== language) {
        await Host.SetLanguage(appearanceLanguage.value);
        setLanguage(appearanceLanguage.value);
        location.reload();
        return;
      }
      const changedGPU = savedGPU !== settings.gpu_acceleration;
      savedGPU = settings.gpu_acceleration;
      savedFontScale = settings.font_scale;
      fontPreview = false;
      options.applyAppearance(settings);
      appearanceStatus.textContent = changedGPU
        ? t("Appearance saved. Restart Playnux to apply the GPU setting.")
        : t("Appearance saved.");
    }, dialog, appearanceStatus);
  });

  dialog.addEventListener("close", () => {
    restoreFontPreview();
    // The footer message belongs to the visit; the restart button stays until
    // the app actually restarts.
    status.textContent = "";
  });
  restartButton.addEventListener("click", () => {
    restartButton.disabled = true;
    status.textContent = t("Restarting Playnux…");
    void Host.Restart().catch((error) => {
      restartButton.disabled = false;
      status.textContent = options.error(error);
    });
  });
  byId("integrations-close").addEventListener("click", () => dialog.close());
  byId("metadata-close").addEventListener("click", () => metadataDialog.close());
  byId("metadata-done").addEventListener("click", () => metadataDialog.close());
  syncLibraries.addEventListener("click", () => queueLibrarySync(options.stores()));
  byId("metadata-save").addEventListener("click", () => void operation(async () => {
    await savePolicy();
    metadataStatus.textContent = t("Metadata defaults saved.");
  }, policyForm, metadataStatus));
  policyForm.addEventListener("submit", (event) => {
    event.preventDefault();
    const scope = policyForm.querySelector<HTMLInputElement>('input[name="scope"]:checked')?.value;
    const games = scope === "selected" ? (metadataGame ? [metadataGame] : [])
      : scope === "filtered" ? options.filteredGames() : options.games();
    if (!games.length) {
      metadataStatus.textContent = t("No game selected.");
      return;
    }
    void operation(async () => {
      const policy = await savePolicy();
      if (metadataDialog.open) metadataDialog.close();
      metadataStatus.textContent = t("Downloads queued.");
      enqueueMetadata(games.map((game) => game.id), policy);
    }, policyForm, metadataStatus);
  });

  void loadPluginPanels();
  // The catalog also lists plugins that are installed but not loaded yet, so
  // the Installed tab and its count are right on the first open.
  void refreshPluginCatalog();

  return {
    open,
    openMetadata,
    close: () => dialog.close(),
    isOpen: () => dialog.open,
    refreshStores: () => {
      if (dialog.open) {
        renderStores();
        nav.render(navigationState());
      }
    },
    downloadNew(ids: string[]) {
      if (!ids.length) return;
      void Host.GetMetadataSettings().then(({ policy }) => {
        if (policy.automatic) enqueueMetadata(ids, policy);
      }).catch((error) => options.report(options.error(error), true));
    },
  };
}
