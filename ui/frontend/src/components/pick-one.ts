import { t } from "../i18n";
import { optimizedArtworkURL } from "../shared/artwork-images";

export type PickMode = "img" | "details";

export interface PickOption {
  id: string;
  title: string;
  subtitle?: string;
  thumbnailUrl?: string;
  value?: unknown;
}

/** Shows the shared candidate picker used by artwork and plugin game linking. */
export function pickOne(mode: PickMode, options: PickOption[]): Promise<PickOption | null> {
  if (!options.length) return Promise.resolve(null);

  const dialog = document.createElement("dialog");
  dialog.className = `pick-one-dialog pick-one-${mode}`;
  dialog.setAttribute("aria-label", t(mode === "img" ? "Choose an image" : "Choose an option"));

  const heading = document.createElement("h2");
  heading.textContent = t(mode === "img" ? "Choose an image" : "Choose an option");
  const list = document.createElement("div");
  list.className = "pick-one-list";
  const cancel = document.createElement("button");
  cancel.type = "button";
  cancel.className = "ghost-button pick-one-cancel";
  cancel.textContent = t("Cancel");

  let finish!: (option: PickOption | null) => void;
  const result = new Promise<PickOption | null>((resolve) => { finish = resolve; });
  let resolved = false;
  const settle = (option: PickOption | null) => {
    if (resolved) return;
    resolved = true;
    finish(option);
    if (dialog.open) dialog.close();
    dialog.remove();
  };

  for (const option of options) {
    const button = document.createElement("button");
    button.type = "button";
    button.className = "pick-one-option";
    button.setAttribute("aria-label", [option.title, option.subtitle].filter(Boolean).join(". "));
    if (option.thumbnailUrl) {
      const image = document.createElement("img");
      image.alt = "";
      image.loading = "lazy";
      image.referrerPolicy = "no-referrer";
      const fitAndPixels = () => {
        const bounds = image.getBoundingClientRect();
        if (!bounds.width || !bounds.height) return;
        const fit = bounds.width >= bounds.height ? "width" : "height";
        const pixels = Math.round((fit === "width" ? bounds.width : bounds.height) * Math.max(1, window.devicePixelRatio || 1));
        const source = option.thumbnailUrl!;
        const optimized = /^(https:\/\/|\/artwork\/)/i.test(source)
          ? optimizedArtworkURL(source, fit, pixels)
          : source;
        if (image.src !== new URL(optimized, document.baseURI).href) image.src = optimized;
      };
      image.addEventListener("error", () => { image.hidden = true; }, { once: true });
      image.addEventListener("load", () => { image.hidden = false; }, { once: true });
      image.dataset.pickSource = option.thumbnailUrl;
      image.onload = fitAndPixels;
      button.append(image);
    }
    if (mode === "details") {
      const text = document.createElement("span");
      text.className = "pick-one-option-text";
      const title = document.createElement("strong");
      title.textContent = option.title;
      text.append(title);
      if (option.subtitle) {
        const subtitle = document.createElement("small");
        subtitle.textContent = option.subtitle;
        text.append(subtitle);
      }
      button.append(text);
    }
    button.addEventListener("click", () => settle(option));
    list.append(button);
  }

  cancel.addEventListener("click", () => settle(null));
  dialog.addEventListener("cancel", (event) => {
    event.preventDefault();
    settle(null);
  });
  dialog.addEventListener("close", () => settle(null), { once: true });
  dialog.append(heading, list, cancel);
  document.body.append(dialog);
  dialog.showModal();
  dialog.querySelectorAll<HTMLImageElement>("img[data-pick-source]").forEach((image) => {
    const source = image.dataset.pickSource || "";
    const bounds = image.getBoundingClientRect();
    if (!source || !bounds.width || !bounds.height) return;
    const fit = bounds.width >= bounds.height ? "width" : "height";
    const pixels = Math.round((fit === "width" ? bounds.width : bounds.height) * Math.max(1, window.devicePixelRatio || 1));
    image.src = /^(https:\/\/|\/artwork\/)/i.test(source) ? optimizedArtworkURL(source, fit, pixels) : source;
  });
  dialog.querySelector<HTMLButtonElement>(".pick-one-option")?.focus();
  return result;
}
