import { bridge } from "../host";
import { t } from "./i18n";
import { scheme, setScheme, type ControllerScheme } from "../../../runtime/glyphs";

const MENU_ICONS = {
  controller: '<path d="M6.5 8h11l3 4v5h-4l-2-2h-5l-2 2h-4v-5l3-4Z"/><path d="M8 11v4m-2-2h4m6-1h.01M18 14h.01"/>',
  trailer: '<path d="M4 6h16v12H4z"/><path d="m10 9 5 3-5 3V9Z"/>',
  system: '<path d="M12 3v2m0 14v2M3 12h2m14 0h2M5.6 5.6 7 7m10 10 1.4 1.4m0-12.8L17 7M7 17l-1.4 1.4"/><circle cx="12" cy="12" r="4"/>',
  exit: '<path d="M12 3v9m-5.2-6a8 8 0 1 0 10.4 0"/>',
};

export interface BigPictureMenuOptions {
  panel: HTMLElement;
  actions: HTMLElement;
  button: HTMLButtonElement;
  isScreenActive: () => boolean;
  trailersEnabled: () => boolean;
  onTrailerToggle: () => void;
  onHintsChanged: () => void;
  onSettings: () => void;
  onExit: () => void;
}

export interface BigPictureMenu {
  open(): void;
  close(restoreFocus?: boolean): void;
  render(): void;
  isOpen(): boolean;
  items(): HTMLButtonElement[];
}

function row(icon: string, label: string, value = ""): HTMLButtonElement {
  const button = document.createElement("button");
  button.type = "button";
  button.className = "big-menu-item";
  button.setAttribute("role", "menuitem");
  const svg = document.createElementNS("http://www.w3.org/2000/svg", "svg");
  svg.setAttribute("viewBox", "0 0 24 24");
  svg.setAttribute("aria-hidden", "true");
  svg.innerHTML = icon;
  const text = document.createElement("span");
  text.className = "big-menu-name";
  text.textContent = label;
  button.append(svg, text);
  if (value) {
    const node = document.createElement("small");
    node.className = "big-menu-value";
    node.textContent = value;
    button.append(node);
  }
  return button;
}

/** Owns the Big Picture side drawer, including its controller and trailer options. */
export function createBigPictureMenu(options: BigPictureMenuOptions): BigPictureMenu {
  const { panel, actions, button, isScreenActive, trailersEnabled, onTrailerToggle, onHintsChanged, onSettings, onExit } = options;
  let visible = false;
  let controlsOpen = false;

  function items(): HTMLButtonElement[] {
    return [...actions.querySelectorAll<HTMLButtonElement>("button")];
  }

  function focusRow(name: string): void {
    actions.querySelector<HTMLElement>(`[data-row="${name}"]`)?.focus({ preventScroll: true });
  }

  function close(restoreFocus = true): void {
    if (!visible) return;
    visible = false;
    panel.hidden = true;
    button.setAttribute("aria-expanded", "false");
    if (restoreFocus && isScreenActive()) button.focus({ preventScroll: true });
  }

  function render(): void {
    const focused = document.activeElement instanceof HTMLElement && actions.contains(document.activeElement)
      ? document.activeElement
      : null;
    const focusedRow = focused?.dataset.row;
    const focusedScheme = focused?.dataset.scheme;
    const nextItems: HTMLElement[] = [];

    const controls = row(MENU_ICONS.controller, t("Controls"), scheme() === "playstation" ? "PlayStation" : "Xbox");
    controls.dataset.row = "controls";
    controls.setAttribute("aria-expanded", String(controlsOpen));
    controls.addEventListener("click", () => {
      controlsOpen = !controlsOpen;
      render();
      focusRow("controls");
    });
    nextItems.push(controls);

    if (controlsOpen) {
      const choices = document.createElement("div");
      choices.className = "big-menu-choices";
      const schemes: [ControllerScheme, string, string][] = [
        ["xbox", "Xbox", "A · B · X · Y"],
        ["playstation", "PlayStation", "× · ○ · □ · △"],
      ];
      for (const [value, label, note] of schemes) {
        const choice = document.createElement("button");
        choice.type = "button";
        choice.className = "big-menu-choice";
        choice.dataset.scheme = value;
        choice.setAttribute("aria-pressed", String(scheme() === value));
        const name = document.createElement("span");
        name.textContent = label;
        const hint = document.createElement("small");
        hint.textContent = note;
        choice.append(name, hint);
        choice.addEventListener("click", () => {
          setScheme(value);
          bridge().preferences.set("bp_controller", value);
          onHintsChanged();
          render();
          actions.querySelector<HTMLElement>(`[data-scheme="${value}"]`)?.focus({ preventScroll: true });
        });
        choices.append(choice);
      }
      nextItems.push(choices);
    }

    const trailer = row(MENU_ICONS.trailer, t("Trailer"), trailersEnabled() ? t("On") : t("Off"));
    trailer.dataset.row = "trailer";
    trailer.setAttribute("aria-pressed", String(trailersEnabled()));
    trailer.addEventListener("click", () => {
      onTrailerToggle();
      render();
      focusRow("trailer");
    });
    nextItems.push(trailer);

    const settings = row(MENU_ICONS.system, t("System settings"));
    settings.dataset.row = "settings";
    settings.addEventListener("click", () => {
      close(false);
      onSettings();
    });
    nextItems.push(settings);

    const exit = row(MENU_ICONS.exit, t("Exit Big Picture"));
    exit.dataset.row = "exit";
    exit.addEventListener("click", () => {
      close(false);
      onExit();
    });
    nextItems.push(exit);
    actions.replaceChildren(...nextItems);
    if (focusedRow) {
      actions.querySelector<HTMLElement>(`[data-row="${focusedRow}"]`)?.focus({ preventScroll: true });
    } else if (focusedScheme) {
      actions.querySelector<HTMLElement>(`[data-scheme="${focusedScheme}"]`)?.focus({ preventScroll: true });
    }
  }

  function open(): void {
    if (visible) return;
    visible = true;
    render();
    panel.hidden = false;
    button.setAttribute("aria-expanded", "true");
    items()[0]?.focus({ preventScroll: true });
  }

  return { open, close, render, isOpen: () => visible, items };
}
