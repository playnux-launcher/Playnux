/**
 * Language and vocabulary for the shared theme runtime.
 *
 * Only the runtime's own chrome lives here (hints, on-screen keyboard, the
 * settings drawer). A theme keeps its library labels in its own strings and
 * reads the host language through `language()`.
 */

export type Language = "en" | "pt-BR";

const strings: Record<Language, Record<string, string>> = {
  en: {
    select: "Select",
    back: "Back",
    options: "Options",
    views: "Views",
    settings: "Theme settings",
    settingsDescription: "Adjust how this theme behaves.",
    done: "Done",
    backspace: "Backspace",
    closeKeyboard: "Close keyboard",
    openKeyboard: "Open keyboard",
    onScreenKeyboard: "On-screen keyboard",
    searchGames: "Search games",
    controls: "Controls",
    controllerXbox: "Xbox",
    controllerPlayStation: "PlayStation",
    page: "Page",
  },
  "pt-BR": {
    select: "Selecionar",
    back: "Voltar",
    options: "Opções",
    views: "Visões",
    settings: "Configurações do tema",
    settingsDescription: "Ajuste o comportamento deste tema.",
    done: "Concluído",
    backspace: "Apagar",
    closeKeyboard: "Fechar teclado",
    openKeyboard: "Abrir teclado",
    onScreenKeyboard: "Teclado na tela",
    searchGames: "Buscar jogos",
    controls: "Controles",
    controllerXbox: "Xbox",
    controllerPlayStation: "PlayStation",
    page: "Página",
  },
};

/** normalize turns any host value into a language the runtime ships. */
export function normalizeLanguage(raw: string | null | undefined): Language {
  const value = String(raw || "").trim().toLowerCase();
  return value.startsWith("pt") ? "pt-BR" : "en";
}

function detect(): Language {
  try {
    return normalizeLanguage(navigator.language);
  } catch {
    return "en";
  }
}

let current: Language = detect();

export function language(): Language {
  return current;
}

/** locale is the Intl locale for the current language. */
export function locale(): string {
  return current === "pt-BR" ? "pt-BR" : "en";
}

/** setLanguage is called by the bridge when the host publishes its language. */
export function setLanguage(raw: string | null | undefined): Language {
  current = normalizeLanguage(raw);
  document.documentElement.lang = current;
  return current;
}

export function t(key: string, values?: Record<string, unknown>): string {
  const template = strings[current][key] ?? strings.en[key] ?? key;
  if (!values) return template;
  return template.replace(/\{(\w+)\}/g, (match, name: string) =>
    Object.hasOwn(values, name) ? String(values[name]) : match);
}
