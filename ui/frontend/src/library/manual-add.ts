/**
 * The "Add game" dialog: a picked executable or a local app discovered by the
 * Core.
 *
 * Both paths ask the Core to create the game; this module only collects the
 * choice and reports the result. It owns its own busy flag, discovered app list,
 * and selection, so the library screen does not carry dialog state.
 */

import * as HostService from "../../bindings/github.com/playnux/ui/host/host.js";
import type { Game } from "../../bindings/github.com/playnux/core/game/models.js";
import type { Manifest } from "../../bindings/github.com/playnux/core/plugins/api/models.js";
import {
  LaunchMode,
  type LocalApp,
  type ManualGameInput,
} from "../../bindings/github.com/playnux/core/api/system/models.js";
import { byId } from "../components/ui";
import { t } from "../i18n";
import { initials } from "../shared/format";
import { remoteImage } from "../shared/artwork-images";
import { messageOf, showToast } from "../shared/feedback";
import { openPluginPage } from "../plugins/plugin-page";

export interface ManualAddOptions {
  /** Reloads the whole library after the Core imports games. */
  reloadLibrary: (discoverNew: boolean) => Promise<void>;
  /** Shows the newly added game in the details panel. */
  selectGame: (game: Game) => Promise<void>;
  /** Opens the System screen that connects a local store. */
  openStores: () => void;
  /** Closes the Settings dialog when the add flow finishes inside it. */
  closeSettings: () => void;
}

export interface ManualAddController {
  /** Opens the dialog and starts discovering local apps. */
  open: () => void;
  /** Wires the dialog's own controls; call once during startup. */
  setup: () => void;
}

export function createManualAdd(options: ManualAddOptions): ManualAddController {
  const dialog = byId<HTMLDialogElement>("manual-dialog");
  const form = byId<HTMLFormElement>("manual-form");
  const pathInput = byId<HTMLInputElement>("manual-path");
  const nameInput = byId<HTMLInputElement>("manual-name");
  const launchMode = byId<HTMLSelectElement>("manual-launch-mode");
  const customLaunch = byId<HTMLElement>("manual-custom-launch");
  const commandInput = byId<HTMLInputElement>("manual-command");
  const argumentsInput = byId<HTMLTextAreaElement>("manual-arguments");
  const workingDirectoryInput = byId<HTMLInputElement>("manual-working-directory");
  const pickWorkingDirectoryButton = byId<HTMLButtonElement>("manual-pick-working-directory");
  const pickButton = byId<HTMLButtonElement>("manual-pick");
  const cancelButton = byId<HTMLButtonElement>("manual-cancel");
  const submitButton = byId<HTMLButtonElement>("manual-submit");
  const errorLine = byId<HTMLElement>("manual-error");
  const appsSearch = byId<HTMLInputElement>("apps-search");
  const appsRefresh = byId<HTMLButtonElement>("apps-refresh");
  const appsList = byId<HTMLElement>("apps-list");
  const appsAdd = byId<HTMLButtonElement>("apps-add");
  const pluginActions = document.createElement("div");
  pluginActions.className = "manual-plugin-actions";
  pluginActions.setAttribute("aria-label", t("Plugin actions"));
  dialog.querySelector(".dialog-tabs")?.after(pluginActions);
  let menuManifests: Manifest[] | null = null;

  async function renderPluginActions(): Promise<void> {
    if (!menuManifests) menuManifests = (await HostService.GetPlugins()) ?? [];
    const buttons: HTMLButtonElement[] = [];
    for (const manifest of menuManifests) {
      for (const action of manifest.menuActions ?? []) {
        if (action.location !== "add_game") continue;
        const button = document.createElement("button");
        button.type = "button";
        button.className = "ghost-button";
        button.textContent = manifest.translations?.[document.documentElement.lang]?.[action.label] ?? action.label;
        button.addEventListener("click", () => {
          void (async () => {
            try {
              if (action.screenId) {
                await openPluginPage(manifest, action.screenId, undefined, () => { void options.reloadLibrary(true); });
              } else if (action.actionId) {
                await HostService.RunPluginAction(action.actionId, {});
                await options.reloadLibrary(true);
              }
            } catch (error) {
              showToast(messageOf(error), true);
            }
          })();
        });
        buttons.push(button);
      }
    }
    pluginActions.replaceChildren(...buttons);
    pluginActions.hidden = buttons.length === 0;
  }

  let busy = false;
  let appsLoading = false;
  let localApps: LocalApp[] = [];
  let selectedApps = new Set<string>();

  function setBusy(value: boolean): void {
    busy = value;
    submitButton.disabled = value;
    pickButton.disabled = value;
    pathInput.disabled = value;
    nameInput.disabled = value;
    launchMode.disabled = value;
    commandInput.disabled = value;
    argumentsInput.disabled = value;
    workingDirectoryInput.disabled = value;
    pickWorkingDirectoryButton.disabled = value;
  }

  function setError(message: string): void {
    errorLine.textContent = message;
    errorLine.hidden = !message;
  }

  /** "Super Game.AppImage" from "/games/super_game.AppImage". */
  function suggestName(path: string): string {
    const base = path.split("/").filter(Boolean).pop() || path;
    return base.replace(/\.(sh|x86_64|x86|AppImage|exe)$/i, "").replace(/[_.]+/g, " ").trim();
  }

  function renderApps(): void {
    const query = appsSearch.value.trim().toLowerCase();
    const visible = localApps.filter((app) => !query || app.name.toLowerCase().includes(query));
    if (!visible.length) {
      const empty = document.createElement("p");
      empty.className = "apps-empty";
      empty.textContent = appsLoading ? t("Finding apps…") : t("No game apps found.");
      appsList.replaceChildren(empty);
      appsAdd.disabled = true;
      return;
    }
    const rows: HTMLElement[] = [];
    for (const app of visible) {
      const row = document.createElement("label");
      row.className = "app-row";
      const checkbox = document.createElement("input");
      checkbox.type = "checkbox";
      checkbox.checked = selectedApps.has(app.id);
      checkbox.disabled = app.added;
      checkbox.addEventListener("change", () => {
        if (checkbox.checked) selectedApps.add(app.id);
        else selectedApps.delete(app.id);
        appsAdd.disabled = selectedApps.size === 0;
      });
      const icon = document.createElement("span");
      icon.className = "app-icon";
      if (remoteImage(app.icon)) {
        const image = document.createElement("img");
        image.src = app.icon;
        image.alt = "";
        image.loading = "lazy";
        image.addEventListener("error", () => image.remove());
        icon.append(image);
      } else {
        icon.textContent = initials(app.name);
      }
      const copy = document.createElement("span");
      copy.className = "app-copy";
      const name = document.createElement("strong");
      name.textContent = app.name;
      const meta = document.createElement("span");
      const sourceLabel = app.added ? t("{0} · Already in the library", app.source) : app.source;
      meta.textContent = app.executable ? `${sourceLabel} · ${app.executable}` : sourceLabel;
      copy.append(name, meta);
      row.append(checkbox, icon, copy);
      rows.push(row);
    }
    appsList.replaceChildren(...rows);
    appsAdd.disabled = selectedApps.size === 0;
  }

  async function loadLocalApps(): Promise<void> {
    if (appsLoading) return;
    appsLoading = true;
    appsAdd.disabled = true;
    renderApps();
    try {
      localApps = (await HostService.ListGameCandidates()) ?? [];
      for (const app of localApps) {
        if (app.added) selectedApps.delete(app.id);
      }
      appsRefresh.disabled = false;
    } catch (error) {
      localApps = [];
      setError(messageOf(error));
    } finally {
      appsLoading = false;
      renderApps();
    }
  }

  async function addSelectedApps(): Promise<void> {
    const ids = [...selectedApps];
    if (!ids.length || busy) return;
    busy = true;
    appsAdd.disabled = true;
    setError("");
    try {
      const added = await HostService.AddGame({ candidate_ids: ids });
      selectedApps.clear();
      await options.reloadLibrary(true);
      await loadLocalApps();
      dialog.close();
      options.closeSettings();
      showToast(t("{0} apps added to the library.", added?.length ?? ids.length));
    } catch (error) {
      setError(messageOf(error));
    } finally {
      busy = false;
      appsAdd.disabled = selectedApps.size === 0;
    }
  }

  function open(): void {
    form.reset();
    launchMode.value = "automatic";
    customLaunch.hidden = true;
    setError("");
    selectedApps = new Set();
    appsSearch.value = "";
    renderApps();
    if (!dialog.open) {
      dialog.showModal();
    }
    void loadLocalApps();
    pathInput.focus();
  }

  async function pickExecutable(): Promise<void> {
    try {
      const path = await HostService.PickGameExecutable();
      if (path) {
        pathInput.value = path;
        if (!nameInput.value.trim()) {
          nameInput.value = suggestName(path);
        }
        if (!commandInput.value.trim()) commandInput.value = path;
      }
    } catch (error) {
      const message = messageOf(error);
      if (!/cancel/i.test(message)) {
        setError(message);
      }
    }
  }

  async function pickWorkingDirectory(): Promise<void> {
    try {
      const path = await HostService.PickDirectory();
      if (path) workingDirectoryInput.value = path;
    } catch (error) {
      const message = messageOf(error);
      if (!/cancel/i.test(message)) setError(message);
    }
  }

  async function addManualGame(): Promise<void> {
    if (busy) {
      return;
    }
    const path = pathInput.value.trim();
    if (!path) {
      setError(t("Choose or enter an executable path."));
      pathInput.focus();
      return;
    }
    setBusy(true);
    setError("");
    try {
      const manual: ManualGameInput = {
        name: nameInput.value.trim(),
        executable: path,
        launch_mode: launchMode.value === "custom" ? LaunchMode.LaunchModeCustom : LaunchMode.LaunchModeAutomatic,
        command: commandInput.value.trim(),
        arguments: argumentsInput.value.split(/\r?\n/).map((argument) => argument.trim()).filter(Boolean),
        working_directory: workingDirectoryInput.value.trim(),
      };
      const added = await HostService.AddGame({ manual });
      const game = added?.[0];
      if (game) {
        dialog.close();
        await options.reloadLibrary(true);
        await options.selectGame(game);
        showToast(t("{0} added to the library.", game.name));
      }
    } catch (error) {
      setError(messageOf(error));
    } finally {
      setBusy(false);
    }
  }

  function setup(): void {
    void renderPluginActions().catch((error) => showToast(messageOf(error), true));
    cancelButton.addEventListener("click", () => dialog.close());
    pickButton.addEventListener("click", () => void pickExecutable());
    pickWorkingDirectoryButton.addEventListener("click", () => void pickWorkingDirectory());
    launchMode.addEventListener("change", () => {
      const isCustom = launchMode.value === "custom";
      customLaunch.hidden = !isCustom;
      if (isCustom && !commandInput.value.trim()) commandInput.value = pathInput.value.trim();
    });
    appsRefresh.addEventListener("click", () => {
      appsRefresh.disabled = true;
      void loadLocalApps();
    });
    appsSearch.addEventListener("input", renderApps);
    appsAdd.addEventListener("click", () => void addSelectedApps());
    dialog.querySelector("#apps-cancel")?.addEventListener("click", () => dialog.close());
    // The dialog has two tabs: a picked executable and the local app list.
    for (const tab of dialog.querySelectorAll<HTMLButtonElement>("[data-manual-tab]")) {
      tab.addEventListener("click", () => {
        const target = tab.dataset.manualTab;
        for (const other of dialog.querySelectorAll<HTMLButtonElement>("[data-manual-tab]")) {
          const active = other.dataset.manualTab === target;
          other.classList.toggle("is-active", active);
          other.setAttribute("aria-selected", String(active));
        }
        for (const panel of dialog.querySelectorAll<HTMLElement>("[data-manual-panel]")) {
          panel.hidden = panel.dataset.manualPanel !== target;
        }
      });
    }
    form.addEventListener("submit", (event) => {
      event.preventDefault();
      void addManualGame();
    });
    dialog.addEventListener("close", () => {
      setBusy(false);
      setError("");
    });
  }

  return { open, setup };
}
