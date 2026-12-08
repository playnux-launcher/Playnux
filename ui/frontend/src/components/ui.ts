/**
 * Shared DOM builders for Playnux screens.
 *
 * Screens describe their structure with these helpers instead of repeating
 * markup by hand. The helpers only emit semantic class names: colors, fonts,
 * and field shapes come from the theme tokens, never from a screen.
 */

import { t } from "../i18n";

type Child = Node | string | number | null | undefined | false;

export interface Attributes {
  class?: string;
  id?: string;
  text?: string;
  title?: string;
  type?: string;
  role?: string;
  hidden?: boolean;
  disabled?: boolean;
  dataset?: Record<string, string>;
  [name: string]: string | number | boolean | Record<string, string> | undefined;
}

function appendable(children: Child[]): (Node | string)[] {
  const nodes: (Node | string)[] = [];
  for (const child of children) {
    if (child === null || child === undefined || child === false) continue;
    nodes.push(typeof child === "number" ? String(child) : child);
  }
  return nodes;
}

export function el(tag: string, attributes: Attributes = {}, ...children: Child[]): HTMLElement {
  const node = document.createElement(tag);
  for (const [name, value] of Object.entries(attributes)) {
    if (value === undefined || value === false) continue;
    if (name === "text") {
      node.textContent = String(value);
      continue;
    }
    if (name === "class") {
      node.className = String(value);
      continue;
    }
    if (name === "dataset") {
      Object.assign(node.dataset, value as Record<string, string>);
      continue;
    }
    node.setAttribute(name, value === true ? "" : String(value));
  }
  node.append(...appendable(children));
  return node;
}

export function mount(root: Element, ...children: Child[]): void {
  root.replaceChildren(...appendable(children));
}

/** Looks up an element the screen owns; the message names the missing ID. */
export function byId<T extends HTMLElement = HTMLElement>(id: string): T {
  const node = document.getElementById(id);
  if (!node) throw new Error(t("Missing element {0}", id));
  return node as T;
}

export type SettingState = "ready" | "pending" | "local" | "unavailable";

/** Colors a value that reports a connection, install, or loading state. */
export function setSettingState(target: HTMLElement, label: string, state: SettingState): void {
  target.classList.add("settings-state");
  target.dataset.state = state;
  target.textContent = label;
}

export interface Fact {
  label: string;
  value: string;
  state?: SettingState;
}

/**
 * Fills a <dl class="desktop-properties"> with label/value rows. Empty rows
 * are skipped and the list hides itself, so callers do not test every field.
 */
export function facts(target: HTMLElement, rows: Array<Fact | null | false>): void {
  const nodes: HTMLElement[] = [];
  for (const row of rows) {
    if (!row || !row.label || !row.value) continue;
    const definition = el("dd");
    if (row.state) setSettingState(definition, row.value, row.state);
    else definition.textContent = row.value;
    nodes.push(el("dt", { text: row.label }), definition);
  }
  target.replaceChildren(...nodes);
  target.hidden = nodes.length === 0;
}

export type ButtonVariant = "primary" | "ghost" | "danger";

export function button(
  label: string,
  action: () => void,
  variant: ButtonVariant = "ghost",
  attributes: Attributes = {},
): HTMLButtonElement {
  const style = variant === "primary" ? "primary-button"
    : variant === "danger" ? "ghost-button danger-button"
    : "ghost-button";
  const control = el("button", { type: "button", class: style, text: label, ...attributes }) as HTMLButtonElement;
  control.addEventListener("click", action);
  return control;
}

export function group(legend: string, ...children: Child[]): HTMLFieldSetElement {
  return el("fieldset", { class: "desktop-group" },
    el("legend", { text: legend }),
    ...children,
  ) as HTMLFieldSetElement;
}

export function panelHeader(title: string, description?: string, ...actions: Child[]): HTMLElement {
  return el("div", { class: "settings-panel-header" },
    el("div", {},
      el("h3", { text: title }),
      description ? el("p", { text: description }) : null,
    ),
    actions.length ? el("div", { class: "settings-panel-actions" }, ...actions) : null,
  );
}

export function select(
  options: Array<{ value: string; label: string }>,
  attributes: Attributes = {},
): HTMLSelectElement {
  const control = el("select", attributes) as HTMLSelectElement;
  mount(control, ...options.map((option) => el("option", { value: option.value, text: option.label })));
  return control;
}

export function field(
  label: string,
  control: HTMLInputElement | HTMLSelectElement | HTMLTextAreaElement,
  hint?: string,
): HTMLLabelElement {
  return el("label", { class: "field" },
    el("span", { text: label }),
    control,
    hint ? el("small", { class: "settings-note", text: hint }) : null,
  ) as HTMLLabelElement;
}

export function toggleRow(label: string, control: HTMLInputElement, help?: string): HTMLLabelElement {
  return el("label", { class: "settings-toggle" },
    el("span", {}, label, help ? el("small", { text: help }) : null),
    control,
  ) as HTMLLabelElement;
}

export function checkboxRow(label: string, control: HTMLInputElement): HTMLLabelElement {
  return el("label", { class: "plugin-checkbox" }, control, label) as HTMLLabelElement;
}

export function statusLine(attributes: Attributes = {}): HTMLParagraphElement {
  return el("p", { class: "properties-status", role: "status", ...attributes }) as HTMLParagraphElement;
}

export function note(text: string, className = "settings-note"): HTMLParagraphElement {
  return el("p", { class: className, text }) as HTMLParagraphElement;
}

export function emptyState(message: string, ...actions: Child[]): HTMLElement {
  return el("div", { class: "plugin-catalog-empty" },
    el("p", { text: message }),
    actions.length ? el("div", { class: "desktop-actions" }, ...actions) : null,
  );
}


