import { language as currentLanguage } from "../../../runtime/i18n";
import library from "../../../../i18n/locales/pt-BR/library.json";
import common from "../../../../i18n/locales/pt-BR/common.json";
export let language = currentLanguage();
export function refreshLanguage() { language = currentLanguage(); }
const messages: Record<string,string> = {...common,...library};

const translations: Record<string, Record<string, string>> = {
  "Big Picture element {0} is missing": { "pt-BR": "O elemento Big Picture {0} não foi encontrado" },
  "Select": { "pt-BR": "Selecionar" }, "Menu": { "pt-BR": "Menu" },
  "View": { "pt-BR": "Visualizar" }, "Back": { "pt-BR": "Voltar" },
  "Search games": { "pt-BR": "Buscar jogos" }, "Recent": { "pt-BR": "Recentes" },
  "Library": { "pt-BR": "Biblioteca" }, "Installed": { "pt-BR": "Instalados" },
  "Favorites": { "pt-BR": "Favoritos" }, "Exit Big Picture": { "pt-BR": "Sair do Big Picture" },
};
export function t(message: string, ...args: unknown[]): string {
  const value = currentLanguage() === "pt-BR" ? (messages[message] ?? translations[message]?.["pt-BR"] ?? message) : message;
  return value.replace(/\{(\d+)\}/g, (_, index: string) => String(args[Number(index)] ?? ""));
}
