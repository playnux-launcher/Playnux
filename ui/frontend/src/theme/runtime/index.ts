/**
 * Playnux theme runtime — public entry point.
 *
 * Classic script, one global. A theme loads it before its own bundle:
 *
 *   <link rel="stylesheet" href="/theme-runtime/v3/playnux-theme.css">
 *   <script src="/theme-runtime/v3/playnux-theme.js"></script>
 *
 * The runtime wraps the v3 theme bridge and exposes the same public data request.
 */
import * as bridge from "./bridge";
import * as data from "./data";
import * as glyphs from "./glyphs";
import * as i18n from "./i18n";
import * as input from "./input";
import * as keyboard from "./keyboard";
import * as nav from "./nav";
import * as preferences from "./preferences";
import * as search from "./search";
import * as settings from "./settings";
import * as ui from "./ui";
import { hideBrowserContextMenu } from "../../shared/browser-context-menu";
import { CHANNEL, VERSION } from "./contract";

hideBrowserContextMenu();

function reportThemeRuntimeError(message: string): void {
  window.parent.postMessage({
    channel: CHANNEL,
    version: VERSION,
    type: "runtimeError",
    error: message.slice(0, 3000),
  }, "*");
}

window.addEventListener("error", (event) => {
  const location = event.filename ? ` (${event.filename}:${event.lineno}:${event.colno})` : "";
  reportThemeRuntimeError(`${event.message || "Uncaught theme script error"}${location}${event.error?.stack ? `\n${event.error.stack}` : ""}`);
});
window.addEventListener("unhandledrejection", (event) => {
  const reason = event.reason;
  const detail = reason instanceof Error ? reason.stack || reason.message : String(reason ?? "Unhandled theme promise rejection");
  reportThemeRuntimeError(detail);
});

export const version = 3;

const PlaynuxTheme = {
  version,
  bridge,
  data,
  glyphs,
  i18n,
  input,
  keyboard,
  nav,
  preferences,
  search,
  settings,
  ui,
};

export type PlaynuxThemeRuntime = typeof PlaynuxTheme;

declare global {
  interface Window {
    PlaynuxTheme: PlaynuxThemeRuntime;
  }
}

window.PlaynuxTheme = PlaynuxTheme;
