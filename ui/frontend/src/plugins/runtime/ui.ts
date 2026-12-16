/**
 * Optional SDK UI helpers for plugin pages. Every component uses the --pnx-*
 * tokens from base.css, accepts extra classes/styles, and returns a plain DOM
 * element so a plugin can ignore the helpers or customise the result.
 */
export interface ComponentOptions {
  className?: string;
  style?: string;
}

export interface ButtonOptions extends ComponentOptions {
  label: string;
  variant?: "primary" | "ghost" | "danger";
  type?: "button" | "submit" | "reset";
  title?: string;
  disabled?: boolean;
  onClick?: (event: MouseEvent) => void;
}

export interface FieldOptions extends ComponentOptions {
  label?: string;
  hint?: string;
  error?: string;
  forId?: string;
  control: HTMLElement;
}

export interface InputOptions extends ComponentOptions {
  type?: string;
  value?: string;
  placeholder?: string;
  name?: string;
  id?: string;
  disabled?: boolean;
  required?: boolean;
}

export interface SelectOption {
  value: string;
  label: string;
}

export interface SelectOptions extends ComponentOptions {
  options: SelectOption[];
  value?: string;
  name?: string;
  id?: string;
  disabled?: boolean;
}

export interface CheckboxOptions extends ComponentOptions {
  label: string;
  checked?: boolean;
  name?: string;
  id?: string;
  disabled?: boolean;
}

export interface CardOptions extends ComponentOptions {
  title?: string;
  subtitle?: string;
  body?: string | Node;
  image?: string;
  interactive?: boolean;
  selected?: boolean;
  onClick?: (event: MouseEvent) => void;
}

export interface PickOption {
  id?: string;
  title: string;
  subtitle?: string;
  thumbnail?: string;
  thumbnailUrl?: string;
  meta?: string;
  value?: unknown;
  [key: string]: unknown;
}

export interface ListOptions extends ComponentOptions {
  items: PickOption[];
  onSelect?: (item: PickOption, index: number) => void;
  selectedId?: string;
}

export interface PickOneOptions extends ComponentOptions {
  title?: string;
  options: PickOption[];
  cancelLabel?: string;
}

function applyBase(element: HTMLElement, base: string, options: ComponentOptions): void {
  element.className = options.className ? `${base} ${options.className}` : base;
  if (options.style) element.style.cssText = options.style;
}

export function button(options: ButtonOptions): HTMLButtonElement {
  const element = document.createElement("button");
  applyBase(element, "pnx-button", options);
  if (options.variant === "primary") element.classList.add("pnx-button--primary");
  if (options.variant === "ghost") element.classList.add("pnx-button--ghost");
  if (options.variant === "danger") element.classList.add("pnx-button--danger");
  element.type = options.type ?? "button";
  element.textContent = options.label;
  if (options.title) element.title = options.title;
  element.disabled = options.disabled === true;
  if (options.onClick) element.addEventListener("click", options.onClick);
  return element;
}

export function field(options: FieldOptions): HTMLElement {
  const wrapper = document.createElement("div");
  applyBase(wrapper, "pnx-field", options);
  if (options.label) {
    const label = document.createElement(options.forId || options.control.id ? "label" : "span");
    label.className = "pnx-field__label";
    label.textContent = options.label;
    const target = options.forId || options.control.id;
    if (label instanceof HTMLLabelElement && target) label.htmlFor = target;
    wrapper.append(label);
  }
  wrapper.append(options.control);
  if (options.error) {
    const error = document.createElement("span");
    error.className = "pnx-field__error";
    error.setAttribute("role", "alert");
    error.textContent = options.error;
    wrapper.append(error);
  } else if (options.hint) {
    const hint = document.createElement("span");
    hint.className = "pnx-field__hint";
    hint.textContent = options.hint;
    wrapper.append(hint);
  }
  return wrapper;
}

export function input(options: InputOptions = {}): HTMLInputElement {
  const element = document.createElement("input");
  applyBase(element, "pnx-input", options);
  element.type = options.type ?? "text";
  if (options.value !== undefined) element.value = options.value;
  if (options.placeholder) element.placeholder = options.placeholder;
  if (options.name) element.name = options.name;
  if (options.id) element.id = options.id;
  element.disabled = options.disabled === true;
  element.required = options.required === true;
  return element;
}

export function textarea(options: InputOptions = {}): HTMLTextAreaElement {
  const element = document.createElement("textarea");
  applyBase(element, "pnx-textarea", options);
  if (options.value !== undefined) element.value = options.value;
  if (options.placeholder) element.placeholder = options.placeholder;
  if (options.name) element.name = options.name;
  if (options.id) element.id = options.id;
  element.disabled = options.disabled === true;
  element.required = options.required === true;
  return element;
}

export function select(options: SelectOptions): HTMLSelectElement {
  const element = document.createElement("select");
  applyBase(element, "pnx-select", options);
  for (const item of options.options) {
    const option = document.createElement("option");
    option.value = item.value;
    option.textContent = item.label;
    element.append(option);
  }
  if (options.value !== undefined) element.value = options.value;
  if (options.name) element.name = options.name;
  if (options.id) element.id = options.id;
  element.disabled = options.disabled === true;
  return element;
}

export function checkbox(options: CheckboxOptions): HTMLElement {
  const wrapper = document.createElement("label");
  applyBase(wrapper, "pnx-checkbox", options);
  const control = document.createElement("input");
  control.type = "checkbox";
  control.checked = options.checked === true;
  if (options.name) control.name = options.name;
  if (options.id) control.id = options.id;
  control.disabled = options.disabled === true;
  const text = document.createElement("span");
  text.textContent = options.label;
  wrapper.append(control, text);
  return wrapper;
}

export function card(options: CardOptions): HTMLElement {
  const element = document.createElement("article");
  applyBase(element, "pnx-card", options);
  if (options.interactive || options.onClick) element.classList.add("pnx-card--interactive");
  if (options.selected) element.classList.add("pnx-card--selected");
  if (options.image) {
    const image = document.createElement("img");
    image.className = "pnx-card__image";
    image.src = options.image;
    image.alt = "";
    image.loading = "lazy";
    image.referrerPolicy = "no-referrer";
    element.append(image);
  }
  if (options.title) {
    const title = document.createElement("strong");
    title.className = "pnx-card__title";
    title.textContent = options.title;
    element.append(title);
  }
  if (options.subtitle) {
    const subtitle = document.createElement("span");
    subtitle.className = "pnx-card__subtitle";
    subtitle.textContent = options.subtitle;
    element.append(subtitle);
  }
  if (options.body !== undefined) {
    const body = document.createElement("div");
    body.className = "pnx-card__body";
    if (typeof options.body === "string") body.textContent = options.body;
    else body.append(options.body);
    element.append(body);
  }
  if (options.onClick) {
    element.tabIndex = 0;
    element.setAttribute("role", "button");
    element.addEventListener("click", options.onClick);
    element.addEventListener("keydown", (event) => {
      if (event.key === "Enter" || event.key === " ") {
        event.preventDefault();
        element.click();
      }
    });
  }
  return element;
}

export function list(options: ListOptions): HTMLUListElement {
  const root = document.createElement("ul");
  applyBase(root, "pnx-list", options);
  options.items.forEach((item, index) => {
    const entry = document.createElement("li");
    const content = card({
      title: item.title,
      subtitle: [item.subtitle, item.meta].filter(Boolean).join(" · ") || undefined,
      image: item.thumbnail ?? item.thumbnailUrl,
      interactive: Boolean(options.onSelect),
      selected: options.selectedId !== undefined && (item.id ?? String(index)) === options.selectedId,
      onClick: options.onSelect ? (event) => options.onSelect?.(item, index) : undefined,
    });
    entry.append(content);
    root.append(entry);
  });
  return root;
}

/** Token-based modal selector. Returns null when the user cancels. */
export function pickOne<T extends PickOption>(options: PickOneOptions & { options: T[] }): Promise<T | null> {
  if (!options.options.length) return Promise.resolve(null);
  const dialog = document.createElement("dialog");
  dialog.className = options.className ? `pnx-picker ${options.className}` : "pnx-picker";
  if (options.style) dialog.style.cssText = options.style;
  const title = document.createElement("h2");
  title.className = "pnx-picker__title";
  title.textContent = options.title ?? "Choose an option";
  const listRoot = document.createElement("div");
  listRoot.className = "pnx-picker__list";
  listRoot.setAttribute("role", "listbox");
  const footer = document.createElement("div");
  footer.className = "pnx-picker__footer";
  const cancel = button({
    label: options.cancelLabel ?? "Cancel",
    variant: "ghost",
    onClick: () => settle(null),
  });

  let finish!: (selected: T | null) => void;
  const result = new Promise<T | null>((resolve) => { finish = resolve; });
  let resolved = false;
  function settle(selected: T | null): void {
    if (resolved) return;
    resolved = true;
    finish(selected);
    if (dialog.open) dialog.close();
    dialog.remove();
  }

  for (const option of options.options) {
    const item = document.createElement("button");
    item.type = "button";
    item.className = "pnx-picker__option";
    item.setAttribute("role", "option");
    item.setAttribute("aria-label", [option.title, option.subtitle].filter(Boolean).join(". "));
    const thumbnail = option.thumbnail ?? option.thumbnailUrl;
    if (thumbnail) {
      const image = document.createElement("img");
      image.src = thumbnail;
      image.alt = "";
      image.loading = "lazy";
      image.referrerPolicy = "no-referrer";
      image.addEventListener("error", () => { image.hidden = true; }, { once: true });
      item.append(image);
    }
    const text = document.createElement("span");
    text.className = "pnx-picker__text";
    const strong = document.createElement("strong");
    strong.textContent = option.title;
    text.append(strong);
    if (option.subtitle) {
      const small = document.createElement("small");
      small.textContent = option.subtitle;
      text.append(small);
    }
    item.append(text);
    item.addEventListener("click", () => settle(option));
    listRoot.append(item);
  }

  dialog.addEventListener("cancel", (event) => {
    event.preventDefault();
    settle(null);
  });
  dialog.addEventListener("close", () => settle(null), { once: true });
  dialog.addEventListener("click", (event) => {
    if (event.target === dialog) settle(null);
  });
  dialog.append(title, listRoot, footer);
  footer.append(cancel);
  document.body.append(dialog);
  dialog.showModal();
  dialog.querySelector<HTMLButtonElement>(".pnx-picker__option")?.focus();
  return result;
}
