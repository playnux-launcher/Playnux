import type { Manifest } from "../../bindings/github.com/playnux/core/plugins/api/models.js";
import type { Game } from "../../bindings/github.com/playnux/core/game/models.js";
import { language, t } from "../i18n";
import { createPluginFrame } from "./plugin-frame";

/** Open a plugin-owned page in a sandboxed System dialog with active theme tokens. */
export async function openPluginPage(
  manifest: Manifest,
  screenID: string,
  game?: Game,
  onClose?: () => void,
): Promise<void> {
  const screen = manifest.screens?.find((item) => item.id === screenID && item.page);
  if (!screen?.page) throw new Error(`Unknown plugin page: ${manifest.id}.${screenID}`);
  const dialog = document.createElement("dialog");
  dialog.className = "dialog plugin-page-dialog";
  const heading = document.createElement("header");
  heading.className = "dialog-header";
  const title = document.createElement("h2");
  title.textContent = translated(manifest, screen.title);
  const close = document.createElement("button");
  close.type = "button";
  close.className = "ghost-button";
  close.textContent = t("Close");
  close.addEventListener("click", () => dialog.close());
  heading.append(title, close);
  let currentGame: Game | null = game ?? null;
  const page = createPluginFrame({
    manifest,
    screenID: screen.id,
    page: screen.page,
    title: title.textContent,
    game: () => currentGame,
    className: "plugin-page-frame",
  });
  dialog.append(heading, page.element);
  document.body.append(dialog);

  dialog.addEventListener("close", () => {
    page.destroy();
    dialog.remove();
    onClose?.();
  }, { once: true });
  dialog.addEventListener("click", (event) => {
    if (event.target === dialog) dialog.close();
  });
  dialog.showModal();
}

function translated(manifest: Manifest, source: string): string {
  return manifest.translations?.[language]?.[source] ?? source;
}
