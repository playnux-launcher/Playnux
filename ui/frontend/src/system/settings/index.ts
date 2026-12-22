import * as Host from "../../../bindings/github.com/playnux/ui/host/host.js";
import type { Game } from "../../../bindings/github.com/playnux/core/game/models.js";
import type { MetadataPolicy, PreferencesPatch, StoreInfo, Theme } from "../../../bindings/github.com/playnux/core/api/system/models.js";
import type { Manifest } from "../../../bindings/github.com/playnux/core/plugins/api/models.js";

import { applyFontScale, DEFAULT_UI_SETTINGS, MAX_FONT_SCALE, MIN_FONT_SCALE } from "../../theme/appearance";
import { createBackgroundDownloads } from "../background-downloads";
import { libraryPlugins } from "../../plugins";
import { button, byId, facts } from "../../components/ui";
import { setSettingState, type SettingsProperty } from "../../plugins/settings";
import { createPluginPanel } from "../../plugins/plugin-settings";
import { language, translateStatic, t } from "../../i18n";
import { storeLabel } from "../../shared/format";
import { uiFromPreferences } from "../../shared/preferences";
import { createSettingsNav, type NavigationState } from "./nav";
import { createSettingsReports } from "./reports";
import { createPluginCatalogController } from "./plugin-catalog-controller";
import { storeInfosFromPlugins } from "./store-list";
import { installedPlugins } from "./plugins";

type Panel = string;

interface Options {
  stores: () => StoreInfo[];
  setStores: (stores: StoreInfo[]) => void;
  /** Fetch only the ID/name projection when a library-wide operation needs it. */
  listGames: () => Promise<Game[]>;
  filteredGames: () => Game[];
  selected: () => Game | null;
  addGame: () => void;
  reload: (discoverNew?: boolean) => Promise<void>;
  applyDownloads: (games: Game[]) => void;
  error: (error: unknown) => string;
  recordGameError: (game: string, action: string, message: string) => void;
  report: (message: string, error?: boolean) => void;
  downloadProgress: (progress: import("../background-downloads").DownloadProgress) => void;
}

// Filled in from the registered manifests: no plugin ID is hardcoded in the
// frontend.
let metadataSources: Record<string, string> = { store: t("Official game store") };
let defaultPriority: string[] = ["store"];
let builtinPlugins = new Set<string>();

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
  let appearanceRequest = 0;
  let savedFontScale = DEFAULT_UI_SETTINGS.font_scale;
  let savedGPU = DEFAULT_UI_SETTINGS.gpu_acceleration;
  let fontPreview = false;
  const railRoot = byId("settings-rail");
  const installedList = byId("plugin-installed");
  const installedStatus = byId("plugin-installed-status");
  const updateAllPlugins = byId<HTMLButtonElement>("plugin-installed-update-all");
  const installedProgress = byId("plugin-installed-progress");
  const policyForm = byId<HTMLFormElement>("metadata-policy");
  const sourceList = byId("metadata-sources");
  const automatic = byId<HTMLInputElement>("metadata-auto");
  const storeConfig = byId("integration-store-config");
  const catalogList = byId("plugin-catalog");
  const catalogStatus = byId("plugin-catalog-status");
  const catalogQueue = byId<HTMLOListElement>("plugin-catalog-queue");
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
  /** A plugin was installed or removed and only loads on the next launch. */
  let restartPending = false;
  const downloads = createBackgroundDownloads(options.error, options.downloadProgress);
  const reports = createSettingsReports(options);

  function requireRestart(message: string): void {
    restartPending = true;
    restartButton.hidden = false;
    status.textContent = message;
  }

  const nav = createSettingsNav(railRoot, {
    select: (panel, store) => {
      // Choosing a tab leaves the plugin information screen.
      pluginCatalog.clearDetails();
      showPanel(panel, store);
    },
  });

  const pluginCatalog = createPluginCatalogController({
    catalogList,
    catalogStatus,
    catalogQueue,
    installedList,
    installedStatus,
    updateAllButton: updateAllPlugins,
    installFileButton: catalogInstallFile,
    currentPanel: () => currentPanel,
    navigationState: () => navigationState(),
    renderNavigation: () => nav.render(navigationState()),
    runOperation: (task, feedback) => operation(task, dialog, feedback),
    reloadPluginPanels: async () => {
      pluginsLoaded = false;
      await loadPluginPanels();
    },
    requireRestart,
    showPanel,
    report: (plugin) => void reports.openPluginReport(plugin),
    error: options.error,
  });

  function navigationState(): NavigationState {
    return {
      panel: currentPanel,
      store: activeStore,
      stores: options.stores(),
      manifests: pluginManifests,
      builtinPlugins,
      catalog: pluginCatalog.items(),
      loadedPlugins: new Set(pluginManifests.map((manifest) => manifest.id)),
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
    if ((panel === "catalog" || panel === "installed") && !pluginCatalog.loaded()) void pluginCatalog.refresh();
    if (panel === "library") void renderLibrarySettings();
    if (panel === "report") void reports.render();
    if (panel === "appearance") void renderAppearance();
    if (panel === "catalog") pluginCatalog.renderCatalog();
    if (panel === "installed") pluginCatalog.renderInstalled();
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
      const preferences = await Host.GetPreferences("");
      byId<HTMLInputElement>("library-unify").checked = preferences.library.unify;
      const known = new Set(options.stores().map((store) => store.id));
      libraryPriority = (preferences.library.priority ?? []).filter((id) => known.has(id));
      for (const id of known) {
        if (!libraryPriority.includes(id)) libraryPriority.push(id);
      }
      renderLibraryPriority();
      await renderHiddenGames();
      statusLine.textContent = "";
    } catch (error) {
      statusLine.textContent = options.error(error);
    }
  }

  async function renderHiddenGames(): Promise<void> {
    const list = byId("library-hidden-games");
    const statusLine = byId("library-hidden-status");
    try {
      const page = await Host.GetGames({ filters: { hidden: true }, fields: ["id", "name", "source"] });
      const games = ((page?.items ?? []) as unknown as (Game | null)[])
        .filter((game): game is Game => game !== null && typeof game === "object");
      byId("library-hidden-empty").hidden = games.length > 0;
      list.replaceChildren(...games.map((game) => {
        const row = document.createElement("li");
        const name = document.createElement("span");
        name.textContent = `${game.name} · ${game.source}`;
        const restore = button(t("Restore"), () => void (async () => {
          restore.disabled = true;
          try {
            await Host.AddGameData(game.id, { game: { hidden: false } });
            await options.reload(false);
            await renderHiddenGames();
          } catch (error) {
            statusLine.textContent = options.error(error);
            restore.disabled = false;
          }
        })());
        row.append(name, restore);
        return row;
      }));
      statusLine.textContent = "";
    } catch (error) {
      statusLine.textContent = options.error(error);
    }
  }

  async function saveLibrarySettings(): Promise<void> {
    const statusLine = byId("library-status");
    statusLine.textContent = t("Saving…");
    try {
      await Host.AddPreferences({
        library: {
          unify: byId<HTMLInputElement>("library-unify").checked,
          priority: libraryPriority,
        },
      });
      await options.reload(false);
      statusLine.textContent = t("Preferences saved.");
    } catch (error) {
      statusLine.textContent = options.error(error);
    }
  }

  async function clearLibrary(): Promise<void> {
    const statusLine = byId("library-status");
    if (!window.confirm(t("Clear the library? All imported games and configured ROM folders will be removed. Connected accounts keep their settings."))) {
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

  function renderPolicy(policy: MetadataPolicy): void {
    automatic.checked = policy.automatic;
    const saved = (policy.sources ?? []).filter((id) => defaultPriority.includes(id));
    activeSources = new Set(saved);
    sourceOrder = [...saved, ...defaultPriority.filter((source) => !activeSources.has(source))];
    const mode = policy.mode === "replace" ? "replace" : "missing";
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
      const [preferences, themeInfos] = await Promise.all([Host.GetPreferences(""), Host.GetPlugins("theme")]);
      const themes = (themeInfos ?? []).map((info) => info.theme).filter(Boolean) as Theme[];
      if (request !== appearanceRequest) return;
      const settings = uiFromPreferences(preferences);
      savedFontScale = applyFontScale(settings.font_scale);
      savedGPU = settings.gpu_acceleration;
      fontPreview = false;
      appearanceScale.value = appearanceRange.value = String(savedFontScale);
      appearanceLanguage.value = language;
      renderThemeOptions(themes ?? [], settings.theme);
      renderBigPictureThemeOptions(themes ?? [], settings.big_picture_theme ?? "");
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

  const localImport = (store: StoreInfo) => store.supports_installed_import === true;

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
    const manifest = pluginManifests.find((item) => item.id === selected.id);
    const local = selected.local;
    storeSource.textContent = manifest?.description || plugin?.source || t("Online library");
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
    if (localImport(selected)) storeActions.append(button(t("Import installed games"), () => queueLibrarySync([selected], true)));
    const manifestDriven = Boolean(manifest && (manifest.screens ?? []).some((screen) => screen.page));
    if (currentPanel === "stores" && (remount || storeConfig.dataset.plugin !== selected.id || (manifestDriven && !storeConfig.querySelector("[data-plugin-panel]")))) {
      const previous = storeConfig.dataset.plugin;
      if (previous) providerStates.delete(previous);
      storeConfig.dataset.plugin = selected.id;
      storeConfig.replaceChildren();
      if (manifestDriven && manifest) {
        const panel = createPluginPanel(manifest, {
          status,
          run: (task, feedback) => operation(task, dialog, feedback),
          error: options.error,
          report: options.report,
          reload: options.reload,
        });
        panel.section.hidden = false;
        delete panel.section.dataset.integrationPanel;
        storeConfig.append(panel.section);
        providerStates.set(selected.id, panel.refresh);
      } else {
        storeConfig.innerHTML = plugin?.view ?? "";
        translateStatic(storeConfig);
        plugin?.setup?.(storeConfig, {
          store: selected,
          manifest,
          status,
          run: (task, feedback) => operation(task, dialog, feedback),
          reload: options.reload,
          sync: () => queueLibrarySync([{ ...selected, connected: true }]),
          error: options.error,
          report: options.report,
        });
      }
    }
  }

  function queueLibrarySync(stores: StoreInfo[], installedOnly = false): void {
    const available = stores.filter((store) => store.connected || localImport(store));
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
            const manifest = pluginManifests.find((item) => item.id === store.id);
            const action = manifest?.actions?.find((item) => item.type === "import_installed");
            if (!action) {
              throw new Error(`${storeLabel(store)}: ${options.error(new Error(t("This plugin does not declare an installed games import action.")))}`);
            }
            await Host.Run(action.id, {});
          } else {
            await Host.SyncStore(store.id);
          }
        } catch (error) {
          throw new Error(`${storeLabel(store)}: ${options.error(error)}`, { cause: error });
        }
      },
      () => options.reload(true),
      (store) => storeLabel(store),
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
    // showPanel starts the first load while the catalog is cold. Refresh here
    // only after it has loaded, so opening the dialog does not issue two host calls.
    if ((panel === "catalog" || panel === "installed") && pluginCatalog.loaded()) void pluginCatalog.refresh();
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
    const activePanel = currentPanel;
    const activeScrollTop = content.scrollTop;
    try {
      const infos = (await Host.GetPlugins("")) ?? [];
      options.setStores(storeInfosFromPlugins(infos));
      builtinPlugins = new Set(infos
        .filter((info) => Boolean((info as unknown as { builtin?: boolean }).builtin))
        .map((info) => info.id));
      const manifests = infos.filter((info) => info.kind !== "theme") as unknown as Manifest[];
      pluginManifests = manifests;
      // Stores have dedicated panels (login, folders, emulators), but a store
      // that declares settingsSchema also gets the generic form.
      const panels = manifests.filter((manifest) => manifest.kind !== "store");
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
          reload: options.reload,
        });
        content.append(panel.section);
        translateStatic(panel.section);
        providerStates.set(manifest.id, panel.refresh);
      }
      renderStores(true);
      await refreshProviders();
      // A removed plugin takes its panel with it; fall back to the Installed
      // list instead of leaving an empty content area.
      const existingPanels = new Set(Array.from(content.querySelectorAll<HTMLElement>("[data-integration-panel]"))
        .map((node) => node.dataset.integrationPanel));
      if (!existingPanels.has(currentPanel)) {
        currentPanel = "installed";
        if (dialog.open) showPanel(currentPanel);
      } else if (dialog.open) {
        // Rebuilding plugin settings can keep the current panel, but must not
        // route through showPanel(): that resets the shared settings scroller.
        for (const section of content.querySelectorAll<HTMLElement>("[data-integration-panel]")) {
          section.hidden = section.dataset.integrationPanel !== currentPanel;
        }
        content.scrollTop = activePanel === currentPanel ? activeScrollTop : content.scrollTop;
      }
      nav.render(navigationState());
    } catch (error) {
      pluginsLoaded = false;
      status.textContent = options.error(error);
    }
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
      const preferences = await Host.GetPreferences("");
      renderPolicy(preferences.metadata);
      metadataStatus.textContent = "";
    }, target, metadataStatus);
  }

  async function savePolicy(): Promise<MetadataPolicy> {
    const sources = sourceOrder.filter((source) => activeSources.has(source));
    const mode = policyForm.querySelector<HTMLInputElement>('input[name="metadata-mode"]:checked')?.value ?? "missing";
    const policy: MetadataPolicy = { automatic: automatic.checked, sources, mode };
    await Host.AddPreferences({ metadata: policy });
    return policy;
  }

  function enqueueMetadata(ids: string[], policy: MetadataPolicy, names = new Map<string, string>()): void {
    downloads.enqueue(
      t("Metadata"),
      [...new Set(ids)],
      async (id) => {
        try {
          return await Host.SyncGameMetadata(id, policy);
        } catch (error) {
          options.recordGameError(names.get(id) || t("Library game"), t("Metadata"), options.error(error));
          throw error;
        }
      },
      (games) => options.applyDownloads(games.filter((game): game is Game => game !== null)),
      (id) => names.get(id) || t("Library game"),
    );
  }

  byId("library-save").addEventListener("click", () => void saveLibrarySettings());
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
      const patch: PreferencesPatch = {
        appearance: {
          theme: byId<HTMLSelectElement>("appearance-theme").value,
          big_picture_theme: byId<HTMLSelectElement>("appearance-big-picture-theme").value,
          font_scale: appearanceScale.valueAsNumber,
          transitions: !byId<HTMLInputElement>("appearance-transitions").checked,
          gpu_acceleration: byId<HTMLInputElement>("appearance-gpu").checked,
          background_trailer: byId<HTMLInputElement>("appearance-bg-trailer").checked,
          big_picture_trailer: byId<HTMLInputElement>("appearance-bp-trailer").checked,
        },
      };
      if (appearanceLanguage.value !== language) {
        patch.general = { language: appearanceLanguage.value };
      }
      appearanceStatus.textContent = t("Saving…");
      const preferences = await Host.AddPreferences(patch);
      const saved = uiFromPreferences(preferences);
      const changedGPU = savedGPU !== saved.gpu_acceleration;
      savedGPU = saved.gpu_acceleration;
      savedFontScale = saved.font_scale;
      fontPreview = false;
      if (patch.general) return;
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
    void operation(async () => {
      const games = scope === "selected" ? (metadataGame ? [metadataGame] : [])
        : scope === "filtered" ? options.filteredGames() : await options.listGames();
      if (!games.length) {
        metadataStatus.textContent = t("No game selected.");
        return;
      }
      const policy = await savePolicy();
      if (metadataDialog.open) metadataDialog.close();
      metadataStatus.textContent = t("Downloads queued.");
      enqueueMetadata(games.map((game) => game.id), policy,
        new Map(games.map((game) => [game.id, game.name])));
    }, policyForm, metadataStatus);
  });

  void loadPluginPanels();
  // The catalog also lists plugins that are installed but not loaded yet, so
  // the Installed tab and its count are right on the first open.
  void pluginCatalog.refresh();

  return {
    open,
    openMetadata,
    syncAll(): void {
      queueLibrarySync(options.stores());
    },
    reportPlugin(pluginID: string) {
      const plugin = installedPlugins(navigationState()).find((entry) => entry.id === pluginID);
      if (plugin) void reports.openPluginReport(plugin);
    },
    refreshPluginStatus: () => pluginCatalog.refreshPluginStatus(),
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
      void Host.GetPreferences("").then(({ metadata }) => {
        if (!metadata.automatic) return;
        return options.listGames().then((games) => {
          const wanted = new Set(ids);
          const added = games.filter((game) => wanted.has(game.id));
          enqueueMetadata(ids, metadata, new Map(added.map((game) => [game.id, game.name])));
        });
      }).catch((error) => options.report(options.error(error), true));
    },
  };
}
