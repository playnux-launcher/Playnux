import { Browser } from "@wailsio/runtime";

import * as Host from "../../../bindings/github.com/playnux/ui/host/host.js";
import { byId } from "../../components/ui";
import { language, t } from "../../i18n";
import type { InstalledPlugin } from "./plugins";

interface Options {
  error: (error: unknown) => string;
  report: (message: string, error?: boolean) => void;
}

interface RecentAppError {
  game: string;
  action: string;
  message: string;
  time: number;
}

const issueTracker = "https://github.com/playnux-launcher/Playnux/issues/new";
const catalogIssueTracker = "https://github.com/playnux-launcher/playnux-catalog/issues/new";
const bugTemplate = "bug_report.md";
const suggestionTemplate = "feature_request.md";
const pluginTemplate = "plugin_report.md";

export function createSettingsReports(options: Options) {
  const reportProblem = byId<HTMLTextAreaElement>("report-problem");
  const reportSystem = byId("report-system");
  const reportErrors = byId("report-errors");
  const reportStatus = byId("report-status");
  const suggestionText = byId<HTMLTextAreaElement>("suggestion-text");
  const suggestionStatus = byId("suggestion-status");
  let reportVersion = "";

  function recentAppErrors(): RecentAppError[] {
    try {
      const parsed: unknown = JSON.parse(localStorage.getItem("playnux:game-errors") ?? "[]");
      if (!Array.isArray(parsed)) return [];
      return parsed.filter((item): item is RecentAppError => item &&
        typeof item.game === "string" && typeof item.action === "string" &&
        typeof item.message === "string" && Number.isFinite(item.time)).slice(0, 3);
    } catch {
      return [];
    }
  }

  function errorReportSection(): string {
    const errors = recentAppErrors();
    if (!errors.length) return "No recent Playnux errors were recorded.";
    return errors.map((error) => {
      const when = new Date(error.time).toISOString();
      const message = error.message.slice(0, 500);
      const quote = message.split("\n").map((line) => `> ${line}`).join("\n");
      return `#### ${error.game} · ${error.action} · ${when}\n\n${quote}`;
    }).join("\n\n");
  }

  function issueURL(base: string, template: string, title: string, body: string): string {
    const params = new URLSearchParams({ template, title, body });
    return `${base}?${params.toString()}`;
  }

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
    const facts: Array<[string, string]> = [
      [t("Playnux version"), reportVersion],
      [t("Operating system"), navigator.platform || ""],
      [t("Processor threads"), navigator.hardwareConcurrency ? String(navigator.hardwareConcurrency) : ""],
      [t("Graphics"), graphicsAdapter()],
      [t("Screen"), `${window.screen.width}×${window.screen.height} @${window.devicePixelRatio || 1}x`],
      [t("Language"), language],
    ];
    return facts.filter(([, value]) => Boolean(value));
  }

  function reportBody(): string {
    const problem = reportProblem.value.trim() || t("Describe the problem here.");
    const details = reportFacts().map(([name, value]) => `- ${name}: ${value}`).join("\n");
    return `${problem}\n\n### ${t("System")}\n${details}\n\n### Recent Playnux errors\n${errorReportSection()}`;
  }

  async function render(): Promise<void> {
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
    const errors = recentAppErrors();
    reportErrors.replaceChildren(...(errors.length
      ? errors.map((error) => {
        const item = document.createElement("li");
        const time = new Date(error.time).toLocaleString(language);
        item.textContent = `${time} · ${error.game} · ${error.action}: ${error.message.slice(0, 180)}`;
        return item;
      })
      : [Object.assign(document.createElement("li"), { textContent: t("No recent errors were recorded.") })]));
  }

  function openReport(): void {
    if (!reportProblem.value.trim()) {
      reportProblem.focus();
      reportStatus.textContent = t("Describe the problem before opening the issue.");
      return;
    }
    const title = `[Bug] ${reportProblem.value.trim().split("\n")[0].slice(0, 80) || t("Problem report")}`;
    const url = issueURL(issueTracker, bugTemplate, title, reportBody());
    reportStatus.textContent = t("Opening GitHub…");
    void Browser.OpenURL(url).then(() => {
      reportStatus.textContent = t("GitHub opened in your browser.");
    }).catch((error) => {
      reportStatus.textContent = options.error(error);
    });
  }

  async function openSuggestion(): Promise<void> {
    const text = suggestionText.value.trim();
    if (!text) {
      suggestionText.focus();
      suggestionStatus.textContent = t("Describe your suggestion before opening the issue.");
      return;
    }
    suggestionStatus.textContent = t("Opening GitHub…");
    const body = `### Suggestion\n${text}\n\n### Why this would help\n`;
    const url = issueURL(issueTracker, suggestionTemplate, `[Suggestion] ${text.split("\n")[0].slice(0, 80)}`, body);
    try {
      await Browser.OpenURL(url);
      suggestionStatus.textContent = t("GitHub opened in your browser.");
    } catch (error) {
      suggestionStatus.textContent = options.error(error);
    }
  }

  // githubRepoURL reads the catalog's `owner/repo` form or a full repository
  // URL and answers the repository page, or "" when it is not GitHub.
  function githubRepoURL(value: string): string {
    const text = value.trim().replace(/\.git$/i, "").replace(/\/$/, "");
    if (!text) return "";
    const shorthand = /^([A-Za-z0-9_.-]+)\/([A-Za-z0-9_.-]+)$/.exec(text);
    if (shorthand) return `https://github.com/${shorthand[1]}/${shorthand[2]}`;
    try {
      const parsed = new URL(text);
      if (parsed.hostname !== "github.com") return "";
      const path = parsed.pathname.replace(/\.git$/i, "").replace(/\/$/, "");
      return path.split("/").filter(Boolean).length === 2 ? `${parsed.origin}${path}` : "";
    } catch {
      return "";
    }
  }

  async function openPluginReport(plugin: InstalledPlugin): Promise<void> {
    let pluginFailure = "No plugin failure is currently recorded.";
    try {
      if (!reportVersion) reportVersion = await Host.GetVersion();
    } catch {
      reportVersion = "";
    }
    try {
      const failure = (await Host.GetPluginFailures())?.find((item) => item.plugin_id === plugin.id);
      if (failure) pluginFailure = failure.message;
    } catch {
      // The report still opens with the saved app notification history.
    }
    const item = plugin.item;
    const details = [
      `- Plugin/theme: ${plugin.name}`,
      `- ID: ${plugin.id}`,
      `- Category: ${plugin.category}`,
      `- Installed version: ${plugin.version}`,
      `- Listed in official catalog: ${item ? "yes" : "no"}`,
      `- Project repository: ${item?.repository || item?.homepage || "not declared"}`,
      ...reportFacts().map(([name, value]) => `- ${name}: ${value}`),
    ].join("\n");
    const title = `[Plugin report] ${plugin.name} ${plugin.version}`;
    const body = `### Package and system\n${details}\n\n### What should be reviewed?\nDescribe the behavior, concern, or error you encountered.\n\n### Plugin error\n${pluginFailure}\n\n### Recent Playnux errors\n${errorReportSection()}\n`;
    let url = issueURL(catalogIssueTracker, pluginTemplate, title, body);
    const repository = githubRepoURL(item?.repository || "") || githubRepoURL(item?.homepage || "");
    if (repository) {
      url = `${repository}/issues/new?${new URLSearchParams({ title, body })}`;
    }
    try {
      await Browser.OpenURL(url);
    } catch (error) {
      options.report(options.error(error), true);
    }
  }

  byId<HTMLButtonElement>("report-open").addEventListener("click", openReport);
  byId<HTMLButtonElement>("suggestion-open").addEventListener("click", () => void openSuggestion());

  return { render, openPluginReport };
}
