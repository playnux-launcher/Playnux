import { Browser } from "@wailsio/runtime";
import type { CatalogItem, StoreInfo } from "../../../bindings/github.com/playnux/core/app/models.js";
import type { Manifest } from "../../../bindings/github.com/playnux/core/pluginapi/models.js";
import { language, t } from "../../i18n";
import { el, emptyState, mount } from "../../components/ui";

export interface PluginCatalogState {
  stores: StoreInfo[];
  manifests: Manifest[];
  catalog: CatalogItem[];
  /** Plugin IDs the plugin host loaded at startup. */
  loadedPlugins: Set<string>;
  /** Plugin IDs whose settings form the frontend built. */
  providerPanels: Set<string>;
}

export interface InstalledPlugin {
  id: string;
  name: string;
  version: string;
  description: string;
  category: string;
  loaded: boolean;
  configurable: boolean;
  updateAvailable: boolean;
  panel: string;
  store?: string;
  item?: CatalogItem;
}

export interface PluginActions {
  install: (item: CatalogItem) => void;
  update: (item: CatalogItem) => void;
  remove: (item: CatalogItem) => void;
  openStore: () => void;
  configure: (plugin: InstalledPlugin) => void;
  /** Opens the information screen of one catalog plugin. */
  open: (item: CatalogItem) => void;
  /** Returns from the information screen to the list. */
  close: () => void;
  /** Opens a prefilled report for an installed plugin or theme. */
  report: (plugin: InstalledPlugin) => void;
}

function storeCategory(item: Pick<CatalogItem, "id" | "category">): string {
  if (item.id === "emulation") return "Emulators";
  switch (item.category) {
    case "store": return "Libraries";
    case "metadata": return "Integrations";
    case "theme": return "Themes";
    default: return "Tools";
  }
}

function categoryLabel(category: string): string {
  switch (category) {
    case "store": return t("Store");
    case "metadata": return t("Metadata");
    case "theme": return t("Theme");
    case "misc": return t("Miscellaneous");
    default: return category;
  }
}

function configFor(state: PluginCatalogState, id: string, category: string): Pick<InstalledPlugin, "loaded" | "configurable" | "panel" | "store"> {
  // A theme is a stylesheet: once installed there is nothing to load on the
  // next launch, so it never asks for a restart.
  if (category === "theme") {
    return { loaded: true, configurable: false, panel: "installed" };
  }
  const store = state.stores.find((item) => item.id === id);
  if (store) {
    return { loaded: true, configurable: true, panel: "stores", store: id };
  }
  if (state.providerPanels.has(id)) {
    return { loaded: true, configurable: true, panel: id };
  }
  // Loaded plugins without a settings schema have nothing to configure. A
  // plugin that is installed but not loaded keeps its row visible, so the
  // install never looks lost before the next launch.
  return {
    loaded: state.loadedPlugins.has(id),
    configurable: false,
    panel: "installed",
  };
}

/** Everything installed, whether or not the plugin host loaded it yet. */
export function installedPlugins(state: PluginCatalogState): InstalledPlugin[] {
  const rows = new Map<string, InstalledPlugin>();
  for (const item of state.catalog) {
    if (!item.installed) continue;
    rows.set(item.id, {
      id: item.id,
      name: item.name || item.id,
      version: item.installed_version || item.version,
      description: item.description || "",
      category: item.category,
      updateAvailable: item.update_available,
      item,
      ...configFor(state, item.id, item.category),
    });
  }
  // Only when the catalog could not be read at all do the loaded manifests
  // stand in for it. Otherwise a plugin removed from disk but still loaded in
  // memory would come back as installed until the next launch.
  for (const manifest of state.manifests) {
    if (state.catalog.length > 0 || rows.has(manifest.id)) continue;
    rows.set(manifest.id, {
      id: manifest.id,
      name: manifest.name,
      version: manifest.version,
      description: manifest.description || "",
      category: manifest.kind,
      updateAvailable: false,
      ...configFor(state, manifest.id, manifest.kind),
    });
  }
  return [...rows.values()].sort((left, right) => left.name.localeCompare(right.name));
}

/** The registry sends YYYY-MM-DD; other values are shown untouched. */
function formatDate(value: string): string {
  if (!value) return "";
  const date = new Date(`${value}T00:00:00`);
  if (Number.isNaN(date.getTime())) return value;
  return new Intl.DateTimeFormat(language === "pt-BR" ? "pt-BR" : "en", { dateStyle: "medium" }).format(date);
}

function iconFallback(item: Pick<CatalogItem, "id" | "category">, className: string): HTMLElement {
  const pluginSymbols: Record<string, string> = {
    steam: "◉", gog: "◎", epic: "◆", xbox: "✕", emulation: "✥",
    igdb: "≡", steamgriddb: "▦", protondb: "◈", anticheat: "⛨",
    "steam-theme": "◒",
  };
  const symbols: Record<string, string> = {
    Libraries: "▤", Emulators: "✥", Integrations: "◇", Themes: "◐", Tools: "⚙",
  };
  return el("span", {
    class: `${className} plugin-icon-fallback`,
    text: pluginSymbols[item.id] || symbols[storeCategory(item)],
    "aria-hidden": "true",
  });
}

const storefrontIcons = new Map([
  ["steam", "/plugin-icons/steam.png"],
  ["epic", "/plugin-icons/epic.png"],
  ["gog", "/plugin-icons/gog.png"],
]);

function storefrontIcon(item: Pick<CatalogItem, "id" | "category">): string | undefined {
  return item.category === "store" ? storefrontIcons.get(item.id) : undefined;
}

/** Bundled storefront icons work offline. Other plugins can supply a catalog icon. */
function pluginIcon(
  item: Pick<CatalogItem, "id" | "category" | "icon">,
  className = "plugin-card-icon",
): HTMLElement {
  const source = storefrontIcon(item) || item.icon;
  if (!source) return iconFallback(item, className);
  const image = el("img", {
    class: className,
    src: source,
    alt: "",
    loading: "lazy",
  }) as HTMLImageElement;
  image.addEventListener("error", () => image.replaceWith(iconFallback(item, className)));
  return image;
}

function externalLink(label: string, url: string): HTMLButtonElement {
  const control = el("button", {
    type: "button",
    class: "link-button",
    text: label,
    title: url,
  }) as HTMLButtonElement;
  control.addEventListener("click", () => {
    void Browser.OpenURL(url).catch(() => undefined);
  });
  return control;
}

/** Link to the source repository declared as owner/repo. */
function repositoryURL(item: CatalogItem): string {
  if (item.homepage) return item.homepage;
  return item.repository ? `https://github.com/${item.repository}` : "";
}

function actionButtons(item: CatalogItem, actions: PluginActions): HTMLElement[] {
  const controls: HTMLElement[] = [];
  if (!item.installed) {
    const install = el("button", {
      type: "button",
      class: "primary-button",
      text: t("Install"),
    }) as HTMLButtonElement;
    install.addEventListener("click", () => actions.install(item));
    controls.push(install);
    return controls;
  }
  if (item.update_available) {
    const update = el("button", {
      type: "button",
      class: "primary-button",
      text: t("Update to {0}", item.version ?? ""),
    }) as HTMLButtonElement;
    update.addEventListener("click", () => actions.update(item));
    controls.push(update);
  }
  const remove = el("button", {
    type: "button",
    class: "ghost-button danger-button",
    text: t("Remove"),
  }) as HTMLButtonElement;
  remove.addEventListener("click", () => actions.remove(item));
  controls.push(remove);
  return controls;
}

function pluginCard(
  item: Pick<CatalogItem, "id" | "name" | "category" | "version" | "description" | "review_status">,
  catalog: CatalogItem | undefined,
  controls: HTMLElement[],
  state?: { label: string; status: "ready" | "pending" },
  onOpen?: () => void,
): HTMLElement {
  const developer = catalog?.author || catalog?.repository?.split("/")[0];
  const affiliation = storefrontIcon(item) ? t("Unofficial integration") : "";
  const metadata = [item.version, developer, affiliation].filter(Boolean).join(" · ");
  const name = item.name || item.id;
  const body = el(onOpen ? "button" : "div", {
    type: onOpen ? "button" : undefined,
    class: "plugin-card-open",
    "aria-label": onOpen ? name : undefined,
  },
    el("span", { class: "plugin-card-header" },
      pluginIcon(catalog ?? item),
      el("span", { class: "plugin-card-text" },
        el("strong", { text: name }),
        metadata ? el("span", { class: "plugin-catalog-version", text: metadata }) : null,
        state ? el("span", {
          class: "settings-installed-state",
          dataset: { state: state.status },
          text: state.label,
        }) : null,
      ),
    ),
    item.description ? el("span", { class: "plugin-catalog-description", text: item.description }) : null,
    catalog?.review_status === "investigating"
      ? el("span", { class: "plugin-review-warning", role: "status", text: t("Version {0} is under investigation. Reports are being reviewed; downloads remain available.", catalog.review_version || catalog.version) })
      : null,
  );
  if (onOpen) body.addEventListener("click", onOpen);
  return el("article", { class: "plugin-catalog-item plugin-card" },
    body,
    el("footer", { class: "plugin-card-footer" },
      el("span", { class: "plugin-card-category", text: t(storeCategory(item)) }),
      controls.length ? el("div", { class: "desktop-actions plugin-catalog-actions" }, ...controls) : null,
    ),
  );
}

/** Shown when the catalog itself could not be read or is empty. The install
 * button in the panel header is the only way in, so this stays a message. */
export function renderEmptyPluginStore(root: HTMLElement, message: string): void {
  mount(root, emptyState(message));
}

const storeFilter = { query: "", category: "", status: "all" };
const installedFilter = { query: "", category: "", status: "all" };

export function renderPluginStore(root: HTMLElement, items: CatalogItem[], actions: PluginActions): void {
  renderPluginBrowser(root, items, storeFilter, (item) => pluginCard(
    item,
    item,
    actionButtons(item, actions),
    item.installed ? { label: t("Installed"), status: "ready" } : undefined,
    () => actions.open(item),
  ));
}

function renderPluginBrowser<T extends Pick<CatalogItem, "id" | "category" | "name" | "description"> & {
  author?: string;
  repository?: string;
  installed?: boolean;
  update_available?: boolean;
  item?: CatalogItem;
}>(
  root: HTMLElement,
  items: T[],
  filter: { query: string; category: string; status: string },
  renderCard: (item: T) => HTMLElement,
): void {

  const categories = ["Libraries", "Emulators", "Integrations", "Themes", "Tools"]
    .filter((category) => items.some((item) => storeCategory(item) === category));
  if (!categories.includes(filter.category)) filter.category = "";

  const search = el("input", {
    type: "search",
    class: "plugin-store-search",
    placeholder: t("Search plugins…"),
    "aria-label": t("Search plugins…"),
  }) as HTMLInputElement;
  search.value = filter.query;
  const clear = el("button", { class: "ghost-button compact", type: "button", text: t("Clear search"), hidden: !search.value });
  clear.addEventListener("click", () => {
    search.value = filter.query = "";
    renderResults();
    search.focus();
  });

  const statusOptions = filter === storeFilter
    ? [["all", "All statuses"], ["available", "Available"], ["installed", "Installed"], ["updates", "Updates"]]
    : [["all", "All statuses"], ["updates", "Updates"]];
  const status = el("select", { class: "plugin-status-filter", "aria-label": t("Plugin status") },
    ...statusOptions.map(([value, label]) => el("option", { value, text: t(label) })),
  ) as HTMLSelectElement;
  status.value = filter.status;
  status.addEventListener("change", () => {
    filter.status = status.value;
    renderResults();
  });
  const filters = el("div", { class: "plugin-store-filters", role: "group", "aria-label": t("Plugin categories") });
  const results = el("div", { class: "plugin-store-grid" });
  const count = el("p", { class: "plugin-store-count", role: "status" });

  function renderResults(): void {
    clear.hidden = !filter.query;
    const terms = filter.query.trim().toLocaleLowerCase().split(/\s+/);
    const matches = items.filter((item) => {
      if (filter.category && storeCategory(item) !== filter.category) return false;
      const installed = item.installed ?? item.item?.installed ?? (filter === installedFilter);
      if (filter.status === "installed" && !installed) return false;
      if (filter.status === "available" && installed) return false;
      if (filter.status === "updates" && !(item.update_available ?? item.item?.update_available)) return false;
      const searchable = [item.name, item.id, item.description, item.author ?? item.item?.author, item.repository ?? item.item?.repository, t(storeCategory(item))]
        .filter(Boolean).join(" ").toLocaleLowerCase();
      return terms.every((term) => searchable.includes(term));
    });
    count.textContent = t("{0} plugins", matches.length);
    results.replaceChildren(...(matches.length
      ? matches.map(renderCard)
      : [emptyState(t("No plugins match your search."))]));
    for (const button of filters.querySelectorAll("button")) {
      button.setAttribute("aria-pressed", String(button.dataset.category === filter.category));
    }
  }

  for (const category of ["", ...categories]) {
    const button = el("button", { type: "button", text: t(category || "All"), dataset: { category } });
    button.addEventListener("click", () => {
      filter.category = category;
      renderResults();
    });
    filters.append(button);
  }
  search.addEventListener("input", () => {
    filter.query = search.value;
    renderResults();
  });
  mount(root, el("div", { class: "plugin-store-toolbar" },
    el("div", { class: "plugin-search-row" }, search, clear, status), filters), count, results);
  renderResults();
}

/** One plugin with everything the catalog published about it. */
export function renderPluginInfo(root: HTMLElement, item: CatalogItem, actions: PluginActions): void {
  const back = el("button", {
    type: "button",
    class: "ghost-button plugin-details-back",
    text: t("Back"),
  }) as HTMLButtonElement;
  back.addEventListener("click", actions.close);

  const meta = [
    categoryLabel(item.category),
    t("Version {0}", item.version ?? ""),
    storefrontIcon(item) ? t("Unofficial integration") : "",
  ].filter(Boolean).join(" · ");
  const rows: HTMLElement[] = [];
  const detail = (label: string, ...values: (HTMLElement | string | null)[]): void => {
    const content = values.filter((value): value is HTMLElement | string => value !== null && value !== "");
    if (!content.length) return;
    rows.push(el("div", {},
      el("dt", { text: t(label) }),
      el("dd", {}, ...content),
    ));
  };
  detail("Author", item.author ?? "");
  detail("Source", item.repository ? externalLink(item.repository, repositoryURL(item)) : null);
  detail("Homepage", item.homepage ? externalLink(item.homepage, item.homepage) : null);
  detail("Last updated", formatDate(item.updated ?? ""));
  if (item.review_status === "investigating") {
    detail("Review status", el("span", { class: "plugin-review-warning", text: t("Version {0} is under investigation. Reports are being reviewed; downloads remain available.", item.review_version || item.version) }));
  }
  detail("Installed", item.installed
    ? t("Version {0}", item.installed_version || item.version || "")
    : t("Not installed"));

  mount(root,
    back,
    el("div", { class: "plugin-details-heading" },
      pluginIcon(item, "plugin-details-icon"),
      el("div", { class: "plugin-details-title" },
        el("h4", { text: item.name || item.id }),
        el("p", { text: meta }),
      ),
    ),
    item.description ? el("p", { class: "plugin-details-description", text: item.description }) : null,
    rows.length ? el("dl", { class: "desktop-properties plugin-details-properties" }, ...rows) : null,
    el("div", { class: "desktop-actions" }, ...actionButtons(item, actions)),
  );
}

/** Installed tab: every installed plugin opens its own settings. */
export function renderInstalledPlugins(
  root: HTMLElement,
  plugins: InstalledPlugin[],
  actions: PluginActions,
): void {
  if (!plugins.length) {
    const open = el("button", {
      type: "button",
      class: "ghost-button",
      text: t("Open plugin store"),
    }) as HTMLButtonElement;
    open.addEventListener("click", actions.openStore);
    mount(root, emptyState(
      t("No plugins are installed yet. Open the store to install a store, metadata, or compatibility plugin."),
      open,
    ));
    return;
  }
  renderPluginBrowser(root, plugins, installedFilter, (plugin) => {
    const controls: HTMLElement[] = [];
    if (plugin.configurable) {
      const configure = el("button", {
        type: "button",
        class: "primary-button",
        text: t("Configure"),
      }) as HTMLButtonElement;
      configure.addEventListener("click", () => actions.configure(plugin));
      controls.push(configure);
    }
    if (plugin.updateAvailable && plugin.item) {
      const update = el("button", {
        type: "button",
        class: "ghost-button",
        text: t("Update to {0}", plugin.item.version ?? ""),
      }) as HTMLButtonElement;
      update.addEventListener("click", () => actions.update(plugin.item!));
      controls.push(update);
    }
    if (plugin.item) {
      const remove = el("button", {
        type: "button",
        class: "ghost-button danger-button",
        text: t("Remove"),
      }) as HTMLButtonElement;
      remove.addEventListener("click", () => actions.remove(plugin.item!));
      controls.push(remove);
    }
    const report = el("button", {
      type: "button",
      class: "ghost-button",
      text: t("Report plugin"),
      title: t("Report this plugin or theme to the official catalog maintainers."),
    }) as HTMLButtonElement;
    report.addEventListener("click", (event) => {
      event.stopPropagation();
      actions.report(plugin);
    });
    controls.push(report);
    const item = plugin.item;
    const open = item ? () => actions.open(item)
      : plugin.configurable ? () => actions.configure(plugin) : undefined;
    return pluginCard(plugin, item, controls, {
      label: plugin.loaded ? t("Loaded") : t("Restart to load"),
      status: plugin.loaded ? "ready" : "pending",
    }, open);
  });
}
