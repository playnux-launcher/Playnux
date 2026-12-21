/**
 * The "Add game" dialog: a picked executable added manually to the library.
 *
 * System shortcuts and Flatpak discovery live in the built-in Local Games
 * plugin page. This module only collects the manual executable details and
 * reports the result.
 */

import * as HostService from "../../bindings/github.com/playnux/ui/host/host.js";
import type { Game } from "../../bindings/github.com/playnux/core/game/models.js";
import {
  LaunchMode,
  type ManualGameInput,
} from "../../bindings/github.com/playnux/core/api/system/models.js";
import { byId } from "../components/ui";
import { t } from "../i18n";
import { messageOf, showToast } from "../shared/feedback";
import { run as runPluginAction } from "../plugins/actions";

interface LocalCandidate {
  id: string;
  name: string;
  executable?: string;
  source?: string;
  added?: boolean;
}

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
  const scanButton = byId<HTMLButtonElement>("manual-scan");
  const scanResults = byId<HTMLElement>("manual-scan-results");
  const scanStatus = byId<HTMLElement>("manual-scan-status");
  const scanList = byId<HTMLElement>("manual-scan-list");
  const addSelectedButton = byId<HTMLButtonElement>("manual-add-selected");
  let busy = false;
  let candidates: LocalCandidate[] = [];
  const selectedCandidates = new Set<string>();

  function setBusy(value: boolean): void {
    busy = value;
    submitButton.disabled = value;
    pickButton.disabled = value;
    scanButton.disabled = value;
    addSelectedButton.disabled = value || selectedCandidates.size === 0;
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

  function open(): void {
    form.reset();
    launchMode.value = "automatic";
    customLaunch.hidden = true;
    setError("");
    scanResults.hidden = true;
    scanList.replaceChildren();
    scanStatus.textContent = "";
    candidates = [];
    selectedCandidates.clear();
    addSelectedButton.disabled = true;
    if (!dialog.open) {
      dialog.showModal();
    }
    pathInput.focus();
  }

  function renderCandidates(): void {
    scanList.replaceChildren(...candidates.map((candidate) => {
      const label = document.createElement("label");
      label.className = "manual-scan-row";
      const checkbox = document.createElement("input");
      checkbox.type = "checkbox";
      checkbox.checked = selectedCandidates.has(candidate.id);
      checkbox.disabled = Boolean(candidate.added);
      checkbox.addEventListener("change", () => {
        if (checkbox.checked) selectedCandidates.add(candidate.id);
        else selectedCandidates.delete(candidate.id);
        addSelectedButton.disabled = busy || selectedCandidates.size === 0;
      });
      const copy = document.createElement("span");
      copy.className = "manual-scan-copy";
      const name = document.createElement("strong");
      name.textContent = candidate.name;
      const detail = document.createElement("small");
      detail.textContent = [candidate.added ? t("Already in the library") : candidate.source, candidate.executable]
        .filter(Boolean).join(" · ");
      copy.append(name, detail);
      label.append(checkbox, copy);
      return label;
    }));
    addSelectedButton.disabled = busy || selectedCandidates.size === 0;
  }

  async function scanInstalledApps(): Promise<void> {
    scanResults.hidden = false;
    scanButton.disabled = true;
    scanStatus.textContent = t("Searching this PC for installed apps…");
    scanList.replaceChildren();
    try {
      candidates = await runPluginAction<LocalCandidate[]>("linux.list-candidates");
      selectedCandidates.clear();
      renderCandidates();
      scanStatus.textContent = candidates.length
        ? t("Select installed apps to add.")
        : t("No installed apps were found.");
    } catch (error) {
      scanStatus.textContent = messageOf(error, t("Could not search this PC for installed apps."));
    } finally {
      scanButton.disabled = busy;
    }
  }

  async function addSelectedApps(): Promise<void> {
    if (busy || selectedCandidates.size === 0) return;
    setBusy(true);
    scanStatus.textContent = t("Adding selected apps…");
    try {
      const result = await runPluginAction<{ games?: number }>("linux.add-games", {
        candidate_ids: [...selectedCandidates],
      });
      const count = result?.games ?? selectedCandidates.size;
      selectedCandidates.clear();
      await options.reloadLibrary(true);
      scanStatus.textContent = t("{0} apps added to the library.", count);
      showToast(t("{0} apps added to the library.", count));
      candidates = await runPluginAction<LocalCandidate[]>("linux.list-candidates");
      renderCandidates();
    } catch (error) {
      scanStatus.textContent = messageOf(error, t("Could not add the selected apps."));
    } finally {
      setBusy(false);
    }
  }

  async function pickExecutable(): Promise<void> {
    try {
      const path = await HostService.PickFile("executable");
      if (path) {
        pathInput.value = path;
        if (!nameInput.value.trim()) {
          nameInput.value = suggestName(path);
        }
        if (!commandInput.value.trim()) {
          commandInput.value = path;
        }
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
    cancelButton.addEventListener("click", () => dialog.close());
    scanButton.addEventListener("click", () => void scanInstalledApps());
    addSelectedButton.addEventListener("click", () => void addSelectedApps());
    pickButton.addEventListener("click", () => void pickExecutable());
    pickWorkingDirectoryButton.addEventListener("click", () => void pickWorkingDirectory());
    launchMode.addEventListener("change", () => {
      const isCustom = launchMode.value === "custom";
      customLaunch.hidden = !isCustom;
      if (isCustom && !commandInput.value.trim()) commandInput.value = pathInput.value.trim();
    });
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
