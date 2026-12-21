import { Browser } from "@wailsio/runtime";
import * as Host from "../../bindings/github.com/playnux/ui/host/host.js";
import type { GameDataUpdate, GameLaunchUpdate, Manifest } from "../../bindings/github.com/playnux/core/plugins/api/models.js";
import type { PluginSettingsUpdate } from "../../bindings/github.com/playnux/core/api/system/models.js";
import type { Game } from "../../bindings/github.com/playnux/core/game/models.js";
import { language } from "../i18n";
import { messageOf } from "../shared/feedback";
import { collectThemeTokens } from "../shared/theme-tokens";
import { PLUGIN_PAGE_CHANNEL, type PluginPageRequestMethod } from "./page-contract";

export { PLUGIN_PAGE_CHANNEL } from "./page-contract";

export interface PluginFrameOptions {
  manifest: Manifest;
  screenID: string;
  page: string;
  title: string;
  game?: () => Game | null;
  className?: string;
  /** Let the page grow its iframe to fit its content (settings and properties panels). */
  autoResize?: boolean;
  active?: () => boolean;
}

export interface PluginFrame {
  element: HTMLIFrameElement;
  refresh(): void;
  destroy(): void;
}

/** URL served by the System for a plugin package asset. */
export function pluginPageURL(pluginID: string, page: string): string {
  const encoded = page.split("/").map((part) => encodeURIComponent(part)).join("/");
  return `/plugin-page/${encodeURIComponent(pluginID)}/${encoded}`;
}

/**
 * Creates the sandboxed iframe that hosts a plugin HTML page. The System owns
 * the context, translations, theme tokens and bridge; the page never gets
 * same-origin access to the main window.
 */
export function createPluginFrame(options: PluginFrameOptions): PluginFrame {
  const frame = document.createElement("iframe");
  if (options.className) frame.className = options.className;
  frame.title = options.title;
  frame.setAttribute("sandbox", "allow-scripts allow-forms");
  frame.setAttribute("referrerpolicy", "no-referrer");
  let ready = false;
  let destroyed = false;

  const postInit = (): void => {
    if (!ready || destroyed || options.active?.() === false) return;
    const game = options.game?.() ?? null;
    const translations = options.manifest.translations?.[language] ?? {};
    const tokens = collectThemeTokens();
    tokens["--pnx-root-font-size"] = getComputedStyle(document.documentElement).fontSize;
    const reducedMotion = document.body.classList.contains("no-transitions")
      || window.matchMedia("(prefers-reduced-motion: reduce)").matches;
    tokens["--pnx-effects-enabled"] = reducedMotion ? "0" : "1";
    frame.contentWindow?.postMessage({
      channel: PLUGIN_PAGE_CHANNEL,
      type: "init",
      context: {
        pluginID: options.manifest.id,
        screenID: options.screenID,
        gameID: game?.id ?? "",
        gameName: game?.name ?? "",
      },
      language,
      translations,
      tokens,
      reducedMotion,
    }, "*");
  };

  const reducedMotionQuery = window.matchMedia?.("(prefers-reduced-motion: reduce)");
  const refreshAccessibilityState = (): void => postInit();
  reducedMotionQuery?.addEventListener("change", refreshAccessibilityState);

  const reply = (type: string, requestID: unknown, payload: Record<string, unknown>): void => {
    if (destroyed) return;
    frame.contentWindow?.postMessage({ channel: PLUGIN_PAGE_CHANNEL, type, requestID, ...payload }, "*");
  };

  const onMessage = async (event: MessageEvent): Promise<void> => {
    if (destroyed || event.source !== frame.contentWindow || !event.data || event.data.channel !== PLUGIN_PAGE_CHANNEL) return;
    if (event.data.type === "ready") {
      ready = true;
      postInit();
      return;
    }
    if (event.data.type === "resize") {
      if (!options.autoResize) return;
      const height = Number(event.data.height);
      if (Number.isFinite(height) && height > 0) {
        frame.style.height = `${Math.min(Math.max(Math.ceil(height), 80), 2400)}px`;
      }
      return;
    }
    if (event.data.type === "action") {
      if (typeof event.data.actionID !== "string" || !event.data.actionID) {
        reply("action_error", event.data.requestID, { error: "Missing plugin action ID." });
        return;
      }
      try {
        const result = await Host.Run(event.data.actionID, event.data.args ?? {});
        openResultURL(result);
        reply("action_result", event.data.requestID, { result });
      } catch (error) {
        reply("action_error", event.data.requestID, { error: messageOf(error) });
      }
      return;
    }
    if (event.data.type === "request") {
      await handleRequest(options.manifest.id, event.data).then(
        (result) => reply("request_result", event.data.requestID, { result }),
        (error) => reply("request_error", event.data.requestID, { error: messageOf(error) }),
      );
    }
  };
  window.addEventListener("message", onMessage);
  frame.src = pluginPageURL(options.manifest.id, options.page) + `?v=${encodeURIComponent(options.manifest.version)}`;

  return {
    element: frame,
    refresh: postInit,
    destroy(): void {
      destroyed = true;
      reducedMotionQuery?.removeEventListener("change", refreshAccessibilityState);
      window.removeEventListener("message", onMessage);
    },
  };
}

async function handleRequest(pluginID: string, data: Record<string, unknown>): Promise<unknown> {
  const method = data.method as PluginPageRequestMethod;
  switch (method) {
    case "getPluginSettings":
      return Host.GetPluginSettings(pluginID);
    case "addPluginSettings":
      return Host.AddPluginSettings(pluginID, (data.update ?? {}) as PluginSettingsUpdate);
    case "pickGameExecutable":
      return Host.PickFile("executable");
    case "pickDirectory":
      return Host.PickDirectory();
    default:
      break;
  }
  const gameID = typeof data.gameID === "string" ? data.gameID : "";
  if (!gameID) throw new Error("A game is required for this request.");
  switch (method) {
    case "getGameData":
      return Host.GetGameData(gameID);
    case "addGameData":
      return Host.AddGameData(gameID, (data.update ?? {}) as GameDataUpdate);
    case "getGameLaunch":
      return Host.GetGameLaunch(gameID);
    case "addGameLaunch":
      return Host.AddGameLaunch(gameID, (data.update ?? {}) as GameLaunchUpdate);
    default:
      throw new Error(`Unknown page request: ${String(data.method)}`);
  }
}

function openResultURL(result: unknown): void {
  let parsed: unknown = result;
  if (typeof result === "string") {
    try { parsed = JSON.parse(result); } catch { return; }
  }
  if (!parsed || typeof parsed !== "object") return;
  const url = (parsed as { url?: unknown }).url;
  if (typeof url !== "string") return;
  try {
    const protocol = new URL(url).protocol;
    if (protocol === "steam:" || protocol === "https:" || protocol === "http:") void Browser.OpenURL(url).catch(() => undefined);
  } catch { /* ignore malformed URL */ }
}
