/**
 * Schema-driven theme settings drawer.
 *
 * A theme describes its rows and the runtime draws the panel, keeps focus, and
 * handles the controller/keyboard walk inside it. The row shapes cover what
 * most themes need: a choice between named options, a switch, and an action
 * that opens a host screen or another surface.
 *
 * The markup keeps `pn-*` classes (default skin) and repeats the theme's class
 * names so an existing stylesheet keeps working unchanged.
 */
import { t } from "./i18n";
import { moveFocus, reveal } from "./nav";
import { fill } from "./glyphs";

export interface SettingsChoice {
  value: string;
  label: string;
  /** Secondary text, such as the button letters of a controller scheme. */
  note?: string;
}

export type SettingsRow =
  | {
    type: "segmented";
    label: string;
    /** Inline SVG markup for the row icon. */
    icon?: string;
    value: string;
    choices: SettingsChoice[];
    onChange(value: string): void;
  }
  | {
    type: "toggle";
    label: string;
    icon?: string;
    value: boolean;
    onChange(value: boolean): void;
  }
  | {
    type: "action";
    label: string;
    icon?: string;
    onClick(): void;
  };

export interface SettingsClasses {
  panel: string;
  list: string;
  header: string;
  group: string;
  row: string;
  icon: string;
  label: string;
  value: string;
  chevron: string;
  choices: string;
  switch: string;
}

const DEFAULT_CLASSES: SettingsClasses = {
  panel: "pn-settings-panel",
  list: "pn-settings-list",
  header: "pn-settings-header",
  group: "pn-settings-group",
  row: "pn-settings-row",
  icon: "pn-settings-icon",
  label: "pn-settings-label",
  value: "pn-settings-value",
  chevron: "pn-settings-chevron",
  choices: "pn-settings-choices",
  switch: "pn-switch",
};

export interface SettingsOptions {
  /** The drawer element the theme already has in its markup. */
  root: HTMLElement;
  /** Rows, or a factory re-read on every render so values stay current. */
  rows: SettingsRow[] | (() => SettingsRow[]);
  /** Header text, or a factory so a language change reaches the drawer. */
  title?: string | (() => string);
  description?: string | (() => string);
  classes?: Partial<SettingsClasses>;
  /** Called after the panel opens or closes, for focus bookkeeping. */
  onOpen?(): void;
  onClose?(): void;
}

export interface SettingsPanel {
  render(): void;
  open(): void;
  close(): void;
  toggle(): void;
  isOpen(): boolean;
  /** handleAction consumes a pad action while the drawer is open. */
  handleAction(action: string): boolean;
  focus(): void;
}

function iconNode(markup: string | undefined, className: string): SVGSVGElement | null {
  if (!markup) return null;
  const template = document.createElement("template");
  template.innerHTML = `<svg xmlns="http://www.w3.org/2000/svg" class="${className}" viewBox="0 0 24 24" aria-hidden="true">${markup}</svg>`;
  return template.content.firstElementChild as SVGSVGElement;
}

export function createSettings(options: SettingsOptions): SettingsPanel {
  const classes = { ...DEFAULT_CLASSES, ...options.classes };
  const { root } = options;
  const rows = (): SettingsRow[] => (typeof options.rows === "function" ? options.rows() : options.rows);

  function rowButton(): HTMLButtonElement {
    const node = document.createElement("button");
    node.type = "button";
    node.className = classes.row;
    return node;
  }

  function renderToggle(row: Extract<SettingsRow, { type: "toggle" }>): HTMLElement {
    const node = rowButton();
    node.dataset.pnRow = "toggle";
    const icon = iconNode(row.icon, classes.icon);
    if (icon) node.append(icon);
    const label = document.createElement("span");
    label.className = classes.label;
    label.textContent = row.label;
    node.append(label);
    node.setAttribute("role", "switch");
    node.setAttribute("aria-checked", String(row.value));
    const track = document.createElement("span");
    track.className = classes.switch;
    track.setAttribute("aria-hidden", "true");
    track.append(document.createElement("span"));
    node.append(track);
    node.classList.toggle("on", row.value);
    node.addEventListener("click", () => {
      row.value = !row.value;
      row.onChange(row.value);
      render();
      node.focus({ preventScroll: true });
    });
    return node;
  }

  function renderSegmented(row: Extract<SettingsRow, { type: "segmented" }>): HTMLElement {
    const group = document.createElement("div");
    group.className = classes.group;
    const node = rowButton();
    node.classList.add("pn-settings-expander");
    node.setAttribute("aria-expanded", "false");
    const icon = iconNode(row.icon, classes.icon);
    if (icon) node.append(icon);
    const label = document.createElement("span");
    label.className = classes.label;
    label.textContent = row.label;
    const value = document.createElement("small");
    value.className = classes.value;
    value.textContent = row.choices.find((choice) => choice.value === row.value)?.label ?? "";
    const chevron = document.createElement("span");
    chevron.className = classes.chevron;
    chevron.setAttribute("aria-hidden", "true");
    chevron.textContent = "⌄";
    node.append(label, value, chevron);

    const choices = document.createElement("div");
    choices.className = classes.choices;
    choices.hidden = true;
    for (const choice of row.choices) {
      const choiceNode = rowButton();
      choiceNode.dataset.pnChoice = choice.value;
      const choiceIcon = iconNode(row.icon, classes.icon);
      if (choiceIcon) choiceNode.append(choiceIcon);
      const choiceLabel = document.createElement("span");
      choiceLabel.textContent = choice.label;
      choiceNode.append(choiceLabel);
      if (choice.note) {
        const note = document.createElement("small");
        note.textContent = choice.note;
        choiceNode.append(note);
      }
      choiceNode.classList.toggle("selected", choice.value === row.value);
      choiceNode.addEventListener("click", () => {
        row.value = choice.value;
        row.onChange(choice.value);
        render();
        group.querySelector<HTMLElement>(`.${classes.row}`)?.focus({ preventScroll: true });
      });
      choices.append(choiceNode);
    }
    node.addEventListener("click", () => {
      const expanded = node.getAttribute("aria-expanded") === "true";
      node.setAttribute("aria-expanded", String(!expanded));
      choices.hidden = expanded;
    });
    group.append(node, choices);
    return group;
  }

  function renderAction(row: Extract<SettingsRow, { type: "action" }>): HTMLElement {
    const node = rowButton();
    node.dataset.pnRow = "action";
    const icon = iconNode(row.icon, classes.icon);
    if (icon) node.append(icon);
    const label = document.createElement("span");
    label.className = classes.label;
    label.textContent = row.label;
    node.append(label);
    node.addEventListener("click", () => row.onClick());
    return node;
  }

  function render(): void {
    const list = document.createElement("div");
    list.className = classes.list;
    const title = typeof options.title === "function" ? options.title() : options.title;
    const description = typeof options.description === "function" ? options.description() : options.description;
    if (title || description) {
      const header = document.createElement("div");
      header.className = classes.header;
      if (title) {
        const heading = document.createElement("h2");
        heading.textContent = title;
        header.append(heading);
      }
      if (description) {
        const paragraph = document.createElement("p");
        paragraph.textContent = description;
        header.append(paragraph);
      }
      list.append(header);
    }
    for (const row of rows()) {
      if (row.type === "toggle") list.append(renderToggle(row));
      else if (row.type === "action") list.append(renderAction(row));
      else list.append(renderSegmented(row));
    }
    const panel = document.createElement("div");
    panel.className = classes.panel;
    panel.append(list);
    root.replaceChildren(panel);
    root.setAttribute("aria-label", t("settings"));
    fill(root);
  }

  function controls(): HTMLButtonElement[] {
    return [...root.querySelectorAll<HTMLButtonElement>("button")]
      .filter((node) => node.offsetParent !== null && !node.disabled);
  }

  function step(direction: number): void {
    const list = controls();
    moveFocus(list, direction);
  }

  /** flip turns the focused row left or right: a choice rotates, a switch
   *  toggles, an action is left alone. */
  function flip(): void {
    const active = document.activeElement as HTMLElement | null;
    if (!active) return;
    if (active.dataset.pnChoice) {
      // Inside an expanded choice list, move between choices instead.
      const group = active.closest<HTMLElement>(`.${classes.group}`);
      const nodes = group ? [...group.querySelectorAll<HTMLElement>("[data-pn-choice]")] : [];
      moveFocus(nodes, 1);
      return;
    }
    if (active.getAttribute("role") === "switch") {
      active.click();
      return;
    }
    const group = active.closest<HTMLElement>(`.${classes.group}`);
    const nodes = group ? [...group.querySelectorAll<HTMLElement>("[data-pn-choice]")] : [];
    if (nodes.length) {
      const checked = nodes.findIndex((node) => node.classList.contains("selected"));
      nodes[(checked + 1) % nodes.length]?.click();
    }
  }

  function open(): void {
    if (isOpen()) return;
    render();
    root.classList.add("open");
    root.setAttribute("aria-hidden", "false");
    // The first row is the entry point for controllers; keyboard users keep
    // whatever they had focused if it is inside the drawer.
    requestAnimationFrame(() => {
      const first = controls()[0];
      first?.focus({ preventScroll: true });
      reveal(first);
    });
    options.onOpen?.();
  }

  function close(): void {
    if (!isOpen()) return;
    root.classList.remove("open");
    root.setAttribute("aria-hidden", "true");
    options.onClose?.();
  }

  function isOpen(): boolean {
    return root.classList.contains("open");
  }

  return {
    render,
    open,
    close,
    isOpen,
    toggle() {
      if (isOpen()) close();
      else open();
    },
    focus() {
      const first = controls()[0];
      first?.focus({ preventScroll: true });
    },
    handleAction(action) {
      if (!isOpen()) return false;
      const active = document.activeElement as HTMLElement | null;
      switch (action) {
        case "back":
        case "cancel": {
          const group = active?.closest<HTMLElement>(`.${classes.group}`);
          const expanded = group?.querySelector<HTMLElement>('[aria-expanded="true"]');
          if (expanded) {
            expanded.setAttribute("aria-expanded", "false");
            const list = group?.querySelector<HTMLElement>(`.${classes.choices}`);
            if (list) list.hidden = true;
            expanded.focus({ preventScroll: true });
          } else {
            close();
          }
          return true;
        }
        case "up": step(-1); return true;
        case "down": step(1); return true;
        case "left":
        case "right": flip(); return true;
        case "accept":
          if (active) active.click();
          return true;
        default:
          return false;
      }
    },
  };
}
