/**
 * Playnux theme runtime — public entry point.
 *
 * Classic script, one global. A theme loads it before its own bundle:
 *
 *   <link rel="stylesheet" href="/theme-runtime/v1/playnux-theme.css">
 *   <script src="/theme-runtime/v1/playnux-theme.js"></script>
 *
 * The runtime is additive to the theme bridge in API v1: a theme that ignores
 * it keeps using the raw messages.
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

export const version = 1;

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
