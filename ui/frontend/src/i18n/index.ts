import common from "./locales/pt-BR/common.json";
import library from "./locales/pt-BR/library.json";
import properties from "./locales/pt-BR/properties.json";
import settings from "./locales/pt-BR/settings.json";
import plugins from "./locales/pt-BR/plugins.json";
import onboarding from "./locales/pt-BR/onboarding.json";
import system from "./locales/pt-BR/system.json";

const key = "playnux:language";
export const language = localStorage.getItem(key) === "pt-BR" ? "pt-BR" : "en";

// One dictionary per screen, merged here so a key can be found no matter which
// screen owns it. Keep new keys in the file named after the screen that uses
// them; shared wording belongs in common.json.
const messages: Record<string, string> = {
  ...common,
  ...library,
  ...properties,
  ...settings,
  ...plugins,
  ...onboarding,
  ...system,
};

export function setLanguage(value: string): void {
  localStorage.setItem(key, value === "pt-BR" ? "pt-BR" : "en");
}

export function t(english: string, ...values: unknown[]): string {
  const message = language === "pt-BR" && Object.hasOwn(messages, english) ? messages[english] : english;
  return message.replace(/\{(\d+)\}/g, (placeholder, index: string) =>
    Number(index) < values.length ? String(values[Number(index)]) : placeholder);
}

export function translateStatic(root: ParentNode & Node): void {
  if (language === "en") return;
  const walker = document.createTreeWalker(root, NodeFilter.SHOW_TEXT);
  for (let node = walker.nextNode(); node; node = walker.nextNode()) {
    const raw = node.nodeValue || "";
    const label = raw.trim().replace(/\s+/g, " ");
    if (label && Object.hasOwn(messages, label)) node.nodeValue = raw.replace(raw.trim(), () => t(label));
  }
  for (const element of root.querySelectorAll("[aria-label], [alt], [placeholder], [title]")) {
    for (const attribute of ["aria-label", "alt", "placeholder", "title"]) {
      const value = element.getAttribute(attribute);
      if (value && Object.hasOwn(messages, value)) element.setAttribute(attribute, t(value));
    }
  }
}
