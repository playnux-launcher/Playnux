/**
 * Shared runtime injected into plugin HTML pages by the System asset handler.
 *
 * The page runs in a sandboxed iframe without same-origin access. This runtime
 * exposes `window.Playnux`: context, language, translated strings, theme CSS
 * tokens, declared plugin actions, and the game data/launch bridge typed with
 * the same pluginapi structures used by the Go and theme contracts.
 */
import type { GameData, GameDataUpdate, GameLaunch, GameLaunchUpdate } from "../../../bindings/github.com/playnux/core/plugins/api/models.js";
import { PLUGIN_PAGE_CHANNEL, type PluginPageContext, type PluginPageRequestMethod } from "../page-contract.js";
import * as ui from "./ui.js";

const CHANNEL = PLUGIN_PAGE_CHANNEL;

export interface PlaynuxPluginRuntime {
  context: PluginPageContext | null;
  language: string;
  translations: Record<string, string>;
  tokens: Record<string, string>;
  t(key: string, fallback?: string): string;
  run(actionID: string, args?: unknown): Promise<unknown>;
  getGameData(gameID?: string): Promise<GameData>;
  addGameData(update: GameDataUpdate, gameID?: string): Promise<GameData>;
  getGameLaunch(gameID?: string): Promise<GameLaunch>;
  addGameLaunch(update: GameLaunchUpdate, gameID?: string): Promise<GameLaunch>;
  getPluginSettings(): Promise<PluginSettings>;
  savePluginSettings(values: Record<string, string>): Promise<void>;
  clearPluginSettings(): Promise<void>;
  pickGameExecutable(): Promise<string>;
  pickDirectory(): Promise<string>;
  /** Token-based SDK components; a plugin can ignore them and write its own DOM/CSS. */
  ui: typeof ui;
  /** Token-based option picker (alias of Playnux.ui.pickOne). */
  pickOne: typeof ui.pickOne;
}

export interface PluginSettings {
  configured: boolean;
  values?: Record<string, string>;
  saved?: Record<string, boolean>;
}

type Outgoing =
  | { type: "action"; actionID: string; args: unknown }
  | { type: "request"; method: PluginPageRequestMethod; gameID?: string; update?: GameDataUpdate | GameLaunchUpdate; values?: Record<string, string> };

const runtime: PlaynuxPluginRuntime = {
  context: null,
  language: "en",
  translations: {},
  tokens: {},
  t(key, fallback) {
    return runtime.translations[key] ?? fallback ?? key;
  },
  run(actionID, args = {}) {
    return send({ type: "action", actionID, args });
  },
  getGameData(gameID) {
    return send({ type: "request", method: "getGameData", gameID: gameID || runtime.context?.gameID || "" }) as Promise<GameData>;
  },
  addGameData(update, gameID) {
    return send({ type: "request", method: "addGameData", gameID: gameID || runtime.context?.gameID || "", update }) as Promise<GameData>;
  },
  getGameLaunch(gameID) {
    return send({ type: "request", method: "getGameLaunch", gameID: gameID || runtime.context?.gameID || "" }) as Promise<GameLaunch>;
  },
  addGameLaunch(update, gameID) {
    return send({ type: "request", method: "addGameLaunch", gameID: gameID || runtime.context?.gameID || "", update }) as Promise<GameLaunch>;
  },
  getPluginSettings() {
    return send({ type: "request", method: "getPluginSettings" }) as Promise<PluginSettings>;
  },
  savePluginSettings(values) {
    return send({ type: "request", method: "savePluginSettings", values }) as Promise<void>;
  },
  clearPluginSettings() {
    return send({ type: "request", method: "clearPluginSettings" }) as Promise<void>;
  },
  pickGameExecutable() {
    return send({ type: "request", method: "pickGameExecutable" }) as Promise<string>;
  },
  pickDirectory() {
    return send({ type: "request", method: "pickDirectory" }) as Promise<string>;
  },
  ui,
  pickOne: ui.pickOne,
};

function send(payload: Outgoing): Promise<unknown> {
  const requestID = typeof crypto !== "undefined" && typeof crypto.randomUUID === "function"
    ? crypto.randomUUID()
    : `${Date.now()}-${Math.random().toString(36).slice(2)}`;
  parent.postMessage({ channel: CHANNEL, ...payload, requestID }, "*");
  return new Promise((resolve, reject) => {
    const listener = (event: MessageEvent): void => {
      if (event.source !== parent || !event.data || event.data.channel !== CHANNEL) return;
      if (event.data.requestID !== requestID) return;
      if (event.data.type !== "action_result" && event.data.type !== "request_result" &&
          event.data.type !== "action_error" && event.data.type !== "request_error") return;
      removeEventListener("message", listener);
      if (event.data.type === "action_error" || event.data.type === "request_error") reject(new Error(String(event.data.error ?? "Request failed")));
      else resolve(event.data.result);
    };
    addEventListener("message", listener);
  });
}

/** Injects the active theme tokens as a CSS rule in the page head. */
function applyTokens(tokens: Record<string, string>): void {
  const css = Object.entries(tokens)
    .filter(([key, value]) => key.startsWith("--") && typeof value === "string")
    .map(([key, value]) => `${key}:${value.replace(/[<>]/g, "").replace(/[;{}]/g, "")};`)
    .join("");
  let style = document.getElementById("playnux-theme-tokens");
  if (!style) {
    style = document.createElement("style");
    style.id = "playnux-theme-tokens";
    document.head.append(style);
  }
  style.textContent = css ? `:root{${css}}` : "";
}

addEventListener("message", (event) => {
  if (event.source !== parent || !event.data || event.data.channel !== CHANNEL || event.data.type !== "init") return;
  runtime.context = event.data.context ?? null;
  runtime.language = typeof event.data.language === "string" ? event.data.language : "en";
  runtime.translations = event.data.translations ?? {};
  runtime.tokens = event.data.tokens ?? {};
  applyTokens(runtime.tokens);
  document.documentElement.lang = runtime.language;
  dispatchEvent(new CustomEvent("playnux-ready", { detail: event.data }));
  dispatchEvent(new CustomEvent("playnux-context", { detail: runtime.context }));
  reportSize();
});

/** Tells the host frame how tall the page content is, so it can size itself. */
function reportSize(): void {
  const sendSize = (): void => {
    const height = Math.ceil(document.body?.getBoundingClientRect().height ?? 0);
    parent.postMessage({ channel: CHANNEL, type: "resize", height }, "*");
  };
  requestAnimationFrame(sendSize);
}

if (typeof ResizeObserver !== "undefined") {
  addEventListener("DOMContentLoaded", () => {
    const observer = new ResizeObserver(() => {
      const height = Math.ceil(document.body?.getBoundingClientRect().height ?? 0);
      parent.postMessage({ channel: CHANNEL, type: "resize", height }, "*");
    });
    if (document.body) observer.observe(document.body);
  });
}

declare global {
  interface Window {
    Playnux: PlaynuxPluginRuntime;
  }
}

window.Playnux = runtime;
parent.postMessage({ channel: CHANNEL, type: "ready" }, "*");
