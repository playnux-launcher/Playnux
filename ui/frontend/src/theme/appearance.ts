import { resolveSelectedTheme, selectedThemeEntry } from "./theme-selection.js";

export interface UISettingsLike {
  language: string;
  theme: string;
  big_picture_theme: string;
  view_mode: string;
  font_scale: number;
  gpu_acceleration: boolean;
  transitions: boolean;
  background_trailer: boolean;
  big_picture_trailer: boolean;
}

export const DEFAULT_UI_SETTINGS: UISettingsLike = {
  language: "",
  theme: "theme-playnite-dark",
  big_picture_theme: "",
  view_mode: "details",
  font_scale: 100,
  gpu_acceleration: true,
  transitions: true,
  background_trailer: true,
  big_picture_trailer: true,
};

/** One entry of a theme picker. The builtin theme ships with the app. */
export interface ThemeInfo {
  id: string;
  name: string;
  version?: string;
  description?: string;
  /** app, big-picture, or both. */
  surface?: string;
  stylesheet?: string;
  entry?: string;
  builtin: boolean;
}

let knownThemes: ThemeInfo[] = [];

export const MIN_FONT_SCALE = 80;
export const MAX_FONT_SCALE = 160;

/** setThemes stores the list the next stylesheet lookup reads. */
export function setThemes(themes: ThemeInfo[]): void {
  knownThemes = themes;
}

export function themeFrontendSelection(settings: UISettingsLike, bigPicture: boolean) {
  return resolveSelectedTheme(knownThemes, settings.theme, settings.big_picture_theme, bigPicture);
}

export function themeFrontendURL(settings: UISettingsLike, bigPicture: boolean): string | undefined {
  return selectedThemeEntry(knownThemes, settings.theme, settings.big_picture_theme, bigPicture);
}

function isBigPictureSurface(surface: string | undefined): boolean {
  return surface === "big-picture" || surface === "both";
}

/** themeStylesheet returns the URL of an installed theme, if it has one. */
export function themeStylesheet(theme: string): string | null {
  const entry = knownThemes.find((item) => item.id === theme && !item.builtin);
  return entry?.stylesheet || null;
}

/** bigPictureThemeStylesheet returns the URL of an installed theme that may
 *  restyle Big Picture. An empty choice follows the library theme. */
export function bigPictureThemeStylesheet(theme: string): string | null {
  if (!theme) return null;
  const entry = knownThemes.find(
    (item) => item.id === theme && !item.builtin && isBigPictureSurface(item.surface),
  );
  return entry?.stylesheet || null;
}

const systemColors = [
  "--bg", "--panel-soft", "--border", "--border-soft", "--text", "--bright", "--muted", "--muted-strong",
  "--control-bg", "--control-bg-hover", "--control-border", "--control-border-hover",
  "--field-bg", "--field-border", "--primary-bg", "--primary-bg-hover", "--primary-text",
  "--overlay", "--success", "--success-text", "--success-soft", "--success-border",
  "--warning-text", "--warning-soft", "--warning-border",
  "--danger-text", "--danger-soft", "--danger-border",
];

const systemTokens: Record<string, string> = {
  ...Object.fromEntries(systemColors.map((name) => [name, "color"])),
  "color-scheme": "color-scheme",
  "--system-surface": "color",
  "--system-surface-raised": "color",
  "--system-surface-soft": "color",
  "--system-text": "color",
  "--system-text-strong": "color",
  "--system-muted": "color",
  "--system-border": "color",
  "--system-accent": "color",
  "--system-font": "font-family",
  "--system-font-size": "font-size",
  "--system-label-weight": "font-weight",
};

// Theme selectors run inside the views they can rearrange. System dialogs
// receive only the appearance tokens declared on the theme root.
function themeRules(rules: CSSRuleList, paletteOnly = false): string {
  return Array.from(rules, (rule) => {
    if (rule instanceof CSSStyleRule) {
      if (/^(?::root|html|body)$/.test(rule.selectorText)) {
        if (!paletteOnly) return `:scope { ${rule.style.cssText} }`;
        const declarations = Object.entries(systemTokens).flatMap(([name, property]) => {
          const value = rule.style.getPropertyValue(name).trim();
          if (!value) return [];
          // The bundled palettes use simple color aliases (e.g. var(--text)).
          const alias = /^var\((--[\w-]+)\)$/.exec(value);
          const resolved = alias ? rule.style.getPropertyValue(alias[1]).trim() || `var(${alias[1]})` : value;
          const builtinColorAlias = property === "color" && /^var\(--border(?:-soft)?\)$/.test(resolved);
          return resolved && (!/var\(/i.test(resolved) || builtinColorAlias) && CSS.supports(property, resolved)
            ? [`${name}: ${resolved};`] : [];
        });
        return `:scope { ${declarations.join(" ")} }`;
      }
      return paletteOnly ? "" : rule.cssText;
    }
    if (rule instanceof CSSMediaRule || rule instanceof CSSSupportsRule || rule.constructor.name === "CSSContainerRule") {
      const group = rule as CSSGroupingRule;
      return `${rule.cssText.slice(0, rule.cssText.indexOf("{"))}{ ${themeRules(group.cssRules, paletteOnly)} }`;
    }
    if (!paletteOnly && rule instanceof CSSKeyframesRule) return rule.cssText;
    return "";
  }).join("\n");
}

async function readTheme(url: string | null): Promise<CSSStyleSheet | null> {
  if (!url) return null;
  try {
    const response = await fetch(url);
    if (!response.ok) return null;
    const sheet = new CSSStyleSheet();
    sheet.replaceSync(await response.text());
    return sheet;
  } catch {
    return null;
  }
}

let themeRequest = 0;
let requestedThemes = "";

export function applyThemeStylesheets(settings: UISettingsLike): void {
  const libraryURL = themeStylesheet(settings.theme);
  const bigURL = bigPictureThemeStylesheet(settings.big_picture_theme);
  const key = JSON.stringify([libraryURL, settings.big_picture_theme, bigURL]);
  if (key === requestedThemes) return;
  requestedThemes = key;
  const request = ++themeRequest;
  const library = readTheme(libraryURL);
  const bigPicture = settings.big_picture_theme === "theme-playnite-dark"
    ? Promise.resolve(null)
    : bigURL && bigURL !== libraryURL ? readTheme(bigURL) : library;
  void Promise.all([library, bigPicture]).then(([appTheme, bigTheme]) => {
    if (request !== themeRequest) return;
    const style = document.getElementById("playnux-theme") || document.createElement("style");
    style.id = "playnux-theme";
    style.textContent = [
      appTheme && `@scope (.shell, .drawer, .notifications-dialog) { ${themeRules(appTheme.cssRules)} }`,
      appTheme && `@scope (.dialog:not(.notifications-dialog), .onboarding-card, .language-prompt) { ${themeRules(appTheme.cssRules, true)} }`,
      bigTheme && `@scope (.big-picture) { ${themeRules(bigTheme.cssRules)} }`,
    ].filter(Boolean).join("\n");
    if (!style.isConnected) document.head.append(style);
  });
}

export function applyFontScale(scale: number): number {
  const value = Number.isFinite(scale) && scale > 0
    ? Math.min(MAX_FONT_SCALE, Math.max(MIN_FONT_SCALE, Math.round(scale)))
    : DEFAULT_UI_SETTINGS.font_scale;
  document.documentElement.style.setProperty("--ui-text-scale", String(value / 100));
  return value;
}

export function applyUISettings(settings: UISettingsLike | null | undefined): UISettingsLike {
  const value: UISettingsLike = { ...DEFAULT_UI_SETTINGS, ...(settings || {}) };
  const body = document.body;
  // The builtin theme carries the base tokens; a theme package adds its own
  // stylesheet on top, so the dataset never switches away from it.
  body.dataset.theme = "theme-playnite-dark";
  value.font_scale = applyFontScale(value.font_scale);
  body.classList.toggle("no-transitions", !value.transitions);
  body.classList.toggle("no-gpu", !value.gpu_acceleration);
  setReducedEffects(value.transitions);
  return value;
}

/** Apply the same expensive-effect policy for the app preference and OS
 * accessibility preference. `no-transitions` remains an app-only class; the
 * data attribute also disables blur/translucent surfaces. */
function setReducedEffects(transitionsEnabled: boolean): void {
  const osRequestsReduction = typeof window.matchMedia === "function"
    && window.matchMedia("(prefers-reduced-motion: reduce)").matches;
  document.documentElement.toggleAttribute("data-reduced-effects", !transitionsEnabled || osRequestsReduction);
}

if (typeof window !== "undefined" && typeof window.matchMedia === "function") {
  const reducedMotion = window.matchMedia("(prefers-reduced-motion: reduce)");
  reducedMotion.addEventListener("change", () => {
    const transitionsEnabled = !document.body.classList.contains("no-transitions");
    setReducedEffects(transitionsEnabled);
  });
}
