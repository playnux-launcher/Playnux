import { Browser } from "@wailsio/runtime";
import * as Host from "../../../bindings/github.com/playnux/ui/host/host.js";
import type { Game } from "../../../bindings/github.com/playnux/core/game/models.js";
import type { Runner } from "../../../bindings/github.com/playnux/core/runner/wine/models.js";
import { t } from "../../i18n";
import { byId, facts } from "../../components/ui";
import { sourceLabel } from "../../shared/format";
import {
  hasProtonReports,
  officialProtonDownloads,
  openProtonReports,
  protonDownload,
  recommendationText,
  runnerMatches,
  runtimeLabel,
  type ProtonIntelligence,
} from "../../plugins/protondb";
import type { PropertiesTab } from "./dirty-state";

interface RunnerSelection {
  runner: "auto" | "wine" | "proton";
  protonPath: string;
}

export interface LaunchOptions {
  getGame: () => Game | null;
  isBusy: () => boolean;
  setBusy: (busy: boolean) => void;
  markClean: (tab: PropertiesTab) => void;
  error: (error: unknown) => string;
  toast: (message: string, isError?: boolean) => void;
  dialog: HTMLDialogElement;
}

export interface LaunchController {
  render(): void;
}

/** Owns launch settings and Proton UI while the parent retains the Game. */
export function createLaunchController(options: LaunchOptions): LaunchController {
  const localSettings = byId<HTMLFieldSetElement>("launch-local-settings");
  const runnerSelect = byId<HTMLSelectElement>("launch-runner");
  const directory = byId<HTMLInputElement>("launch-directory");
  const argumentsField = byId<HTMLTextAreaElement>("launch-arguments");
  const commandPreview = byId<HTMLElement>("launch-command");
  const runnerHint = byId<HTMLElement>("launch-runner-hint");
  const launchProvider = byId<HTMLElement>("launch-provider");
  const runtime = byId<HTMLElement>("launch-runtime");
  const launchStatus = byId<HTMLElement>("launch-status");
  const runtimeBadge = byId<HTMLElement>("properties-runtime-badge");
  const proton = byId<HTMLButtonElement>("launch-protondb");
  const steamProperties = byId<HTMLButtonElement>("launch-steam-properties");
  const download = byId<HTMLButtonElement>("launch-proton-download");
  const refreshRunners = byId<HTMLButtonElement>("launch-runner-refresh");
  const recommendation = byId("launch-recommendation");
  const save = byId<HTMLButtonElement>("launch-save");
  const launchForm = byId<HTMLFormElement>("launch-form");
  const missingPrefix = "download:";
  let runners: Runner[] = [];
  let windowsExecutable = "";
  let automaticLabel = "";
  let effectiveRuntime = "";
  let reportedVersion = "";
  let reportDetails: ProtonIntelligence | null | undefined;
  let savedPath = "";
  let launchGeneration = 0;

  function selectedRunner(): RunnerSelection {
    const value = runnerSelect.value || "auto";
    if (value === "auto" || value === "wine") return { runner: value, protonPath: "" };
    return { runner: "proton", protonPath: value };
  }

  function missingVersion(): string {
    return runnerSelect.value.startsWith(missingPrefix) ? runnerSelect.value.slice(missingPrefix.length) : "";
  }

  function updateCommandPreview(): void {
    const game = options.getGame();
    if (!game) return;
    const missing = missingVersion();
    const choice = selectedRunner();
    const args = argumentsField.value.split("\n").map((arg) => arg.trim()).filter(Boolean);
    const suffix = args.length ? " " + args.map((arg) => JSON.stringify(arg)).join(" ") : "";
    const selectedProton = runners.find((item) => item.path === choice.protonPath);
    const automaticProton = game.plugin_id === "linux" && windowsExecutable && choice.runner === "auto"
      ? runners.find((item) => item.kind === "proton")
      : undefined;
    const protonPath = selectedProton?.path || automaticProton?.path;
    download.hidden = !missing;
    refreshRunners.hidden = !windowsExecutable && !missing;
    save.disabled = localSettings.disabled || Boolean(missing) || (choice.runner !== "auto" && !windowsExecutable);
    if (missing) {
      download.textContent = protonDownload(missing).label;
      commandPreview.textContent = t("Waiting for installation");
      runnerHint.textContent = t("{0} was not found on this computer. Check installed runners after downloading it.", missing);
      return;
    }
    if (protonPath && windowsExecutable) {
      commandPreview.textContent = `${JSON.stringify(protonPath)} run ${JSON.stringify(windowsExecutable)}${suffix}`;
      runnerHint.textContent = t("Playnux starts the Windows executable in its own prefix. Choose Automatic to launch through the store client.");
      return;
    }
    if (windowsExecutable && (choice.runner === "wine" || game.plugin_id === "linux")) {
      commandPreview.textContent = `wine ${JSON.stringify(windowsExecutable)}${suffix}`;
      runnerHint.textContent = t("System Wine");
      return;
    }

    commandPreview.textContent = game.executable ? `${game.executable}${suffix}` : t("{0} client", sourceLabel(game));
    runnerHint.textContent = automaticLabel.startsWith("Native Linux")
      ? t("The Linux installation uses native mode.")
      : game.plugin_id === "emulation"
        ? t("Additional arguments are passed to the emulator.")
        : !windowsExecutable && game.is_installed
          ? t("Select this installation's Windows executable to use Proton in Playnux.")
          : t("The store client manages automatic launch.");
  }

  function protonName(path: string): string {
    return path.split("/").filter(Boolean).at(-2) || t("Saved Proton");
  }

  function runnerFor(version: string): Runner | undefined {
    return runners.find((entry) => entry.kind === "proton" &&
      (runnerMatches(version, entry.name) || runnerMatches(version, entry.version ?? "")));
  }

  function fillRunners(choice = runnerSelect.value): void {
    const list = [new Option(automaticLabel ? t("Automatic · {0}", runtimeLabel(automaticLabel)) : t("Automatic · Store client"), "auto")];
    if (windowsExecutable && runners.some((runner) => runner.kind === "wine")) {
      list.push(new Option(t("System Wine"), "wine"));
    }
    for (const runner of runners) {
      if (runner.kind !== "proton" || (!windowsExecutable && runner.path !== savedPath)) continue;
      const version = runner.version && !runnerMatches(runner.version, runner.name) ? ` · ${runner.version}` : "";
      list.push(new Option(runner.name + version, runner.path));
    }

    const missing = new Set<string>();
    if (windowsExecutable && reportedVersion && !runnerFor(reportedVersion)) missing.add(reportedVersion);
    if (windowsExecutable) {
      for (const version of officialProtonDownloads.keys()) {
        if (!runnerFor(version)) missing.add(version);
      }
    }
    if (savedPath && !runners.some((entry) => entry.path === savedPath)) missing.add(protonName(savedPath));
    if (missing.size) {
      const group = document.createElement("optgroup");
      group.label = t("Available to download");
      group.append(...[...missing].map((version) => new Option(version, missingPrefix + version)));
      runnerSelect.replaceChildren(...list, group);
    } else {
      runnerSelect.replaceChildren(...list);
    }
    if (choice.startsWith(missingPrefix)) {
      choice = runnerFor(choice.slice(missingPrefix.length))?.path ?? choice;
    } else if (choice === savedPath && savedPath && !runners.some((entry) => entry.path === savedPath)) {
      choice = missingPrefix + protonName(savedPath);
    }
    runnerSelect.value = [...runnerSelect.options].some((entry) => entry.value === choice) ? choice : "auto";
    runnerSelect.disabled = runnerSelect.options.length === 1;
    updateCommandPreview();
  }

  function render(): void {
    const target = options.getGame();
    if (!target) return;
    const generation = ++launchGeneration;
    const current = () => options.getGame() === target && options.dialog.open && generation === launchGeneration;
    const configurable = ["linux", "emulation", "steam", "gog", "epic"].includes(target.plugin_id);
    windowsExecutable = "";
    automaticLabel = "";
    effectiveRuntime = "";
    savedPath = "";
    reportedVersion = "";
    reportDetails = undefined;
    runners = [];
    directory.value = "";
    argumentsField.value = "";
    localSettings.disabled = true;
    runtimeBadge.hidden = true;
    save.hidden = !configurable;
    save.disabled = true;
    download.hidden = refreshRunners.hidden = true;
    runnerSelect.replaceChildren(new Option(t("Loading…"), "auto"));
    runtime.replaceChildren();
    runtime.hidden = true;
    recommendation.hidden = true;
    proton.hidden = steamProperties.hidden = !hasProtonReports(target);
    launchProvider.textContent = configurable ? "" : t("Managed by {0}.", sourceLabel(target));
    launchStatus.textContent = "";
    commandPreview.textContent = "—";
    options.markClean("launch");

    void Promise.all([
      Host.GetGameRuntime(target.id),
      Host.GetLaunchOptions(target.id),
      configurable ? Host.GetCompatibilityRunners() : [],
      configurable ? Host.GetWindowsExecutable(target.id) : "",
    ]).then(([result, settings, installed, executable]) => {
      if (!current()) return;
      automaticLabel = result.automatic || result.configured;
      effectiveRuntime = result.running || result.configured;
      if (reportDetails !== undefined) recommendation.textContent = `ProtonDB · ${recommendationText(reportDetails, effectiveRuntime)}`;
      facts(runtime, [
        { label: t("Configured"), value: runtimeLabel(result.configured) },
        { label: t("Running"), value: runtimeLabel(result.running) },
        { label: t("Proton last used by Steam"), value: runtimeLabel(result.last_used ?? "") },
      ]);
      const badge = result.running || result.configured;
      runtimeBadge.hidden = !badge;
      runtimeBadge.textContent = result.running ? t("Running · {0}", runtimeLabel(result.running)) : runtimeLabel(badge);
      if (!configurable) return;
      windowsExecutable = executable;
      runners = installed ?? [];
      directory.value = settings.directory || "";
      argumentsField.value = (settings.arguments ?? []).join("\n");
      savedPath = settings.proton_path || "";
      localSettings.disabled = false;
      fillRunners(settings.runner === "proton" ? savedPath : settings.runner || "auto");
    }).catch((error) => {
      if (current()) launchStatus.textContent = options.error(error);
    });

    if (hasProtonReports(target)) {
      void Host.GetGameData(target.id).then((payload) => {
        if (!current()) return;
        const protondb = payload?.plugins?.protondb?.fields?.protondb as ProtonIntelligence | undefined;
        reportDetails = protondb ?? null;
        recommendation.hidden = false;
        recommendation.textContent = `ProtonDB · ${recommendationText(protondb, effectiveRuntime)}`;
        reportedVersion = (protondb?.positive_reports ?? 0) >= 8 ? protondb?.recommended ?? "" : "";
        if (!localSettings.disabled) fillRunners();
      }).catch(() => undefined);
    }
  }

  download.addEventListener("click", () => {
    const version = missingVersion();
    if (version) void Browser.OpenURL(protonDownload(version).url).catch((error) => {
      launchStatus.textContent = options.error(error);
    });
  });
  refreshRunners.addEventListener("click", () => {
    const generation = launchGeneration;
    refreshRunners.disabled = true;
    void Host.GetCompatibilityRunners().then((installed) => {
      if (generation !== launchGeneration) return;
      runners = installed ?? [];
      fillRunners();
    }).catch((error) => {
      if (generation === launchGeneration) launchStatus.textContent = options.error(error);
    }).finally(() => {
      if (generation === launchGeneration) refreshRunners.disabled = false;
    });
  });
  runnerSelect.addEventListener("change", updateCommandPreview);
  argumentsField.addEventListener("input", updateCommandPreview);
  launchForm.addEventListener("submit", (event) => {
    event.preventDefault();
    const target = options.getGame();
    if (!target || options.isBusy() || localSettings.disabled || save.disabled || missingVersion()) return;
    const choice = selectedRunner();
    const args = argumentsField.value.split("\n").map((arg) => arg.trim()).filter(Boolean);
    const generation = launchGeneration;
    options.setBusy(true);
    save.disabled = true;
    launchStatus.textContent = t("Saving…");
    void Host.SaveLaunchOptions(target.id, directory.value, args, choice.runner, choice.protonPath).then(() => {
      if (options.getGame() !== target || generation !== launchGeneration) return;
      options.setBusy(false);
      options.toast(t("Launch options updated."));
      render();
    }).catch((error) => {
      if (generation === launchGeneration) launchStatus.textContent = options.error(error);
    }).finally(() => {
      if (generation === launchGeneration) {
        options.setBusy(false);
        updateCommandPreview();
      }
    });
  });
  steamProperties.addEventListener("click", () => {
    const game = options.getGame();
    if (!game || !hasProtonReports(game)) return;
    void Browser.OpenURL(`steam://gameproperties/${game.game_id}/compatibility`).catch((error) => {
      launchStatus.textContent = options.error(error);
    });
  });
  proton.addEventListener("click", () => {
    const game = options.getGame();
    if (!game) return;
    void openProtonReports(game).catch((error) => {
      launchStatus.textContent = options.error(error);
    });
  });

  return { render };
}
