import * as Host from "../../bindings/github.com/playnux/ui/host/host.js";
import type { GameDataUpdate, GameLaunchUpdate, Manifest } from "../../bindings/github.com/playnux/core/plugins/api/models.js";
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
    if (!ready || destroyed) return;
    const game = options.game?.() ?? null;
    const translations = options.manifest.translations?.[language] ?? {};
    const tokens = collectThemeTokens();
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
    }, "*");
  };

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
    if (event.data.type === "action") {
      if (typeof event.data.actionID !== "string" || !declaresAction(options.manifest, event.data.actionID)) return;
      try {
        const result = await Host.RunPluginAction(event.data.actionID, event.data.args ?? {});
        reply("action_result", event.data.requestID, { result });
      } catch (error) {
        reply("action_error", event.data.requestID, { error: messageOf(error) });
      }
      return;
    }
    if (event.data.type === "request") {
      await handleRequest(event.data).then(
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
      window.removeEventListener("message", onMessage);
    },
  };
}

async function handleRequest(data: Record<string, unknown>): Promise<unknown> {
  const gameID = typeof data.gameID === "string" ? data.gameID : "";
  if (!gameID) throw new Error("A game is required for this request.");
  const method = data.method as PluginPageRequestMethod;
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

function declaresAction(manifest: Manifest, actionID: string): boolean {
  if (!actionID.startsWith(`${manifest.id}.`)) return false;
  const actions = [
    ...(manifest.screens ?? []).flatMap((screen) => [
      ...(screen.actions ?? []),
      ...(screen.tabs ?? []).flatMap((tab) => tab.actions ?? []),
    ]),
    ...(manifest.propertyTabs ?? []).flatMap((tab) => tab.actions ?? []),
  ];
  return actions.some((action) =>
    action.id === actionID && (action.type === "plugin" || action.type === "search"));
}
