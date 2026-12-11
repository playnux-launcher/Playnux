import { t } from "../../i18n";
import { el, mount } from "../../components/ui";
import type { SettingState } from "../../plugins/settings";
import { installedPlugins, type PluginCatalogState } from "./plugins";

export interface NavigationState extends PluginCatalogState {
  panel: string;
  store: string;
  /** Plugin IDs whose store view comes from the frontend (Steam, Linux, …). */
  localSources: Set<string>;
}

export interface NavigationActions {
  select(panel: string, store?: string): void;
}

function isActive(node: HTMLElement, state: NavigationState): boolean {
  if (node.hasAttribute("disabled")) return false;
  const panel = node.dataset.settingsPanel;
  if (panel !== state.panel) return false;
  const store = node.dataset.settingsStore;
  return !store || store === state.store;
}

// The rail follows Playnite's settings tree: a short list of expandable
// groups whose children are the pages. Nothing selects a group itself.
export function createSettingsNav(railRoot: HTMLElement, actions: NavigationActions) {
  let current: NavigationState | null = null;
  /** What the rail was built from; a plain selection does not change it. */
  let built = "";
  const openGroups = new Map<string, boolean>();

  function railItem(
    panel: string,
    label: string,
    options: { store?: string; state?: SettingState; description?: string; badge?: string } = {},
  ): HTMLButtonElement {
    const dataset: Record<string, string> = options.store
      ? { settingsPanel: panel, settingsStore: options.store }
      : { settingsPanel: panel };
    const control = el("button", {
      type: "button",
      class: "settings-rail-item",
      dataset,
      title: options.description,
    },
      options.state
        ? el("span", {
          class: "settings-nav-indicator",
          dataset: { state: options.state },
          "aria-hidden": "true",
        })
        : null,
      el("span", { class: "settings-rail-label", text: label }),
      options.badge ? el("span", { class: "settings-rail-badge", text: options.badge }) : null,
    ) as HTMLButtonElement;
    if (["appearance", "library", "catalog", "installed", "downloads", "report", "suggestion"].includes(panel)) {
      const svg = document.createElementNS("http://www.w3.org/2000/svg", "svg");
      const use = document.createElementNS("http://www.w3.org/2000/svg", "use");
      svg.classList.add("settings-icon");
      svg.setAttribute("aria-hidden", "true");
      use.setAttribute("href", `#settings-icon-${panel}`);
      svg.append(use);
      control.prepend(svg);
    }
    control.addEventListener("click", () => actions.select(panel, options.store));
    return control;
  }

  // The expandable rows are plain buttons: the tree keeps its own state, so
  // expanding never depends on the browser's <details> behaviour and a
  // selection never closes a group the user opened.
  function railGroup(
    key: string,
    label: string,
    items: HTMLElement[],
    openByDefault: boolean,
  ): HTMLElement {
    const id = `settings-group-${key.replace(/[^\w-]/g, "-")}`;
    const expanded = openGroups.get(key) ?? openByDefault;
    const list = el("div", { class: "settings-rail-items", id });
    mount(list, ...items);
    list.hidden = !expanded;
    const toggle = el("button", {
      type: "button",
      class: `settings-rail-toggle${expanded ? " is-open" : ""}`,
      "aria-expanded": String(expanded),
      "aria-controls": id,
    },
      el("span", { class: "settings-rail-caret", "aria-hidden": "true" }),
      el("span", { class: "settings-rail-toggle-label", text: label }),
    ) as HTMLButtonElement;
    toggle.addEventListener("click", () => {
      const open = list.hidden;
      list.hidden = !open;
      openGroups.set(key, open);
      toggle.classList.toggle("is-open", open);
      toggle.setAttribute("aria-expanded", String(open));
    });
    return el("div", { class: "settings-rail-group" }, toggle, list);
  }

  function renderGeneral(): HTMLElement[] {
    return [
      railItem("appearance", t("Appearance and performance")),
      railItem("library", t("Library and merging")),
    ];
  }

  function renderFeedback(): HTMLElement[] {
    return [
      railItem("suggestion", t("Suggest an improvement")),
      railItem("report", t("Report a bug or error")),
    ];
  }

  // Store and installed plugins are pages of their own; a plugin opens its
  // settings from the Installed page instead of a second list in the tree.
  function renderPlugins(state: NavigationState): HTMLElement[] {
    return [
      railItem("catalog", t("Store")),
      railItem("installed", t("Installed"), { badge: String(installedPlugins(state).length) }),
      railItem("downloads", t("Priority and downloads")),
    ];
  }

  /** Only a change here needs a new rail; a selection reuses the same one. */
  function signature(state: NavigationState): string {
    return String(installedPlugins(state).length);
  }

  /** Moves the highlight without rebuilding the rows under the pointer. */
  function syncActive(): void {
    const state = current;
    if (!state) return;
    let matched = false;
    for (const node of railRoot.querySelectorAll<HTMLElement>("[data-settings-panel]")) {
      const active = isActive(node, state);
      node.classList.toggle("is-active", active);
      if (active) {
        node.setAttribute("aria-current", "page");
        matched = true;
      } else node.removeAttribute("aria-current");
    }
    // A plugin page keeps "Installed" highlighted: the plugin list lives
    // there, and only there can the user leave the plugin screen.
    if (matched || !(state.panel === "stores" || state.providerPanels.has(state.panel))) return;
    const installed = railRoot.querySelector<HTMLElement>('[data-settings-panel="installed"]');
    installed?.classList.add("is-active");
    installed?.setAttribute("aria-current", "page");
  }

  function render(): void {
    const state = current;
    if (!state) return;
    const key = signature(state);
    if (key === built && railRoot.childElementCount) {
      syncActive();
      return;
    }
    const scrollTop = railRoot.scrollTop;
    built = key;
    mount(railRoot,
      railGroup("general", t("General"), renderGeneral(), true),
      railGroup("plugins", t("Plugins"), renderPlugins(state), true),
      railGroup("feedback", t("Help and feedback"), renderFeedback(), true),
    );
    syncActive();
    railRoot.scrollTop = scrollTop;
  }

  return {
    render(state: NavigationState): void {
      current = state;
      render();
    },
  };
}
