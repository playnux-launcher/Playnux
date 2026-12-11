/**
 * On-screen keyboard for controller and keyboard search.
 *
 * The runtime owns the key layout, the shift/caps state, the caret moves, and
 * the focus walk while the pads is used. The theme owns where the keyboard sits
 * and what a keystroke triggers: it passes its input element and reacts to
 * `onChange` / `onSubmit`.
 *
 * Markup carries `pn-*` classes (runtime default skin) plus the theme's class
 * names through `classes`, so an existing stylesheet keeps styling it.
 */
import { fill } from "./glyphs";
import { t } from "./i18n";

export interface KeyboardClasses {
  row: string;
  key: string;
  label: string;
  symbol: string;
  hint: string;
  /** Second glyph on the same key, used for the keyboard/back pair. */
  hintAlt: string;
}

const DEFAULT_CLASSES: KeyboardClasses = {
  row: "pn-key-row",
  key: "pn-key",
  label: "pn-key-label",
  symbol: "pn-key-symbol",
  hint: "pn-key-hint",
  hintAlt: "pn-key-hint-alt",
};

interface KeyPart {
  keys?: string;
  shift?: string;
  action?: string;
  label?: string;
  className?: string;
  /** Which pad button hints this key, as a logical glyph or `keyboard`. */
  hint?: string;
  /** A second glyph on the same key, e.g. the B that closes the keyboard. */
  hintAlt?: string;
  /** Raw pad value advertised next to the key: LT, RT, LS. */
  hintType?: string;
}

const ROWS: KeyPart[][] = [
  [{ keys: "1234567890-=", shift: "!@#$%^&*()_+" }, { action: "backspace", label: "←", className: "wide", hint: "options" }],
  [{ action: "tab", label: "Tab", className: "medium" }, { keys: "qwertyuiop[]\\", shift: "QWERTYUIOP{}|" }],
  [{ action: "caps", label: "Caps", className: "medium", hintType: "leftStick" }, { keys: "asdfghjkl;'`", shift: "ASDFGHJKL:\"~" }, { action: "enter", label: "Enter", className: "medium", hintType: "rightTrigger" }],
  [{ action: "shift", label: "Shift", className: "wide", hintType: "leftTrigger" }, { keys: "zxcvbnm,./", shift: "ZXCVBNM<>?" }, { action: "shift", label: "Shift", className: "wide", hintType: "leftTrigger" }],
  [{ action: "space", label: "", className: "key-space", hint: "view" }, { action: "left", label: "←", className: "medium" }, { action: "right", label: "→", className: "medium" }, { action: "close", label: "", className: "medium keyboard-close", hint: "keyboard", hintAlt: "back" }],
];

export interface VirtualKeyboardOptions {
  /** Container the rows are rendered into. */
  root: HTMLElement;
  input: HTMLInputElement;
  /** Button that reopens the keyboard; hidden while it is visible. */
  toggle?: HTMLElement | null;
  classes?: Partial<KeyboardClasses>;
  onChange?(value: string): void;
  onSubmit?(): void;
  onClose?(): void;
}

export interface VirtualKeyboard {
  show(): void;
  /** hide folds the keyboard away. `silent` skips `onClose`, for callers that
   *  only want the keys hidden (Enter) and not the whole search closed. */
  hide(silent?: boolean): void;
  toggle(): void;
  visible(): boolean;
  /** handleAction consumes a pad action while the keyboard is open. */
  handleAction(action: string): boolean;
  /** focusFirst puts focus on the first key. */
  focusFirst(): void;
  /** refresh re-reads glyphs and the input value. */
  refresh(): void;
}

export function createKeyboard(options: VirtualKeyboardOptions): VirtualKeyboard {
  const classes = { ...DEFAULT_CLASSES, ...options.classes };
  const { root, input } = options;
  let shift = false;
  let caps = false;
  let built = false;

  function button(part: KeyPart): HTMLButtonElement {
    const node = document.createElement("button");
    node.type = "button";
    node.className = part.className ? `${classes.key} ${part.className}` : classes.key;
    node.dataset.pnKeyAction = part.action || "";
    if (part.action === "backspace") {
      node.setAttribute("aria-label", t("backspace"));
      node.title = t("backspace");
    }
    if (part.action === "close") {
      node.setAttribute("aria-label", t("closeKeyboard"));
      node.title = t("closeKeyboard");
    }
    if (part.label !== undefined) {
      const label = document.createElement("span");
      label.className = classes.label;
      label.textContent = part.label;
      node.append(label);
    }
    if (part.hint || part.hintType) {
      const hint = document.createElement("small");
      hint.className = classes.hint;
      if (part.hint) hint.dataset.pnIcon = part.hint;
      if (part.hintType) hint.dataset.pnKeyHint = part.hintType;
      node.append(hint);
    }
    if (part.hintAlt) {
      const alt = document.createElement("small");
      alt.className = `${classes.hint} ${classes.hintAlt}`;
      alt.dataset.pnIcon = part.hintAlt;
      node.append(alt);
    }
    return node;
  }

  function build(): void {
    if (built) return;
    built = true;
    const rows = ROWS.map((parts) => {
      const row = document.createElement("div");
      row.className = classes.row;
      for (const part of parts) {
        if (part.keys) {
          const shifted = [...(part.shift || "")];
          [...part.keys].forEach((key, index) => {
            // No label here: the key gets a symbol (shifted glyph) and one label.
            const node = button({});
            node.dataset.pnKey = key;
            node.dataset.pnUnshifted = key;
            node.dataset.pnShifted = shifted[index] ?? key;
            if (shifted[index] && shifted[index] !== key && !/^[a-z]$/i.test(key)) {
              const symbol = document.createElement("small");
              symbol.className = classes.symbol;
              symbol.textContent = shifted[index];
              node.append(symbol);
            }
            const label = document.createElement("span");
            label.className = classes.label;
            label.textContent = key;
            node.append(label);
            row.append(node);
          });
          continue;
        }
        row.append(button(part));
      }
      return row;
    });
    root.replaceChildren(...rows);
    root.setAttribute("role", "group");
    root.setAttribute("aria-label", t("onScreenKeyboard"));
    fill(root);
  }

  function setValue(value: string): void {
    input.value = value;
    const end = value.length;
    input.setSelectionRange(end, end);
    options.onChange?.(value);
  }

  function submit(): void {
    options.onSubmit?.();
  }

  function updateLabels(): void {
    root.querySelectorAll<HTMLElement>("[data-pn-key]").forEach((key) => {
      const base = key.dataset.pnUnshifted || "";
      const shifted = key.dataset.pnShifted || base;
      const letter = /^[a-z]$/i.test(base);
      const upper = letter && (shift !== caps);
      const value = letter
        ? (upper ? base.toUpperCase() : base.toLowerCase())
        : (shift ? shifted : base);
      key.dataset.pnKey = value;
      const label = key.querySelector<HTMLElement>(`.${classes.label}`);
      if (label) label.textContent = value;
      const symbol = key.querySelector<HTMLElement>(`.${classes.symbol}`);
      if (symbol) {
        symbol.textContent = letter ? (upper ? base.toLowerCase() : base.toUpperCase()) : (shift ? base : shifted);
      }
    });
    root.querySelectorAll('[data-pn-key-action="shift"]').forEach((key) => key.classList.toggle("active", shift));
    root.querySelector('[data-pn-key-action="caps"]')?.classList.toggle("active", caps);
    root.querySelectorAll('[data-pn-key-action="left"]').forEach((key) => {
      key.textContent = shift ? "↑" : "←";
    });
    root.querySelectorAll('[data-pn-key-action="right"]').forEach((key) => {
      key.textContent = shift ? "↓" : "→";
    });
  }

  function move(direction: string): void {
    const rows = [...root.querySelectorAll<HTMLElement>(`.${classes.row}`)];
    const active = document.activeElement as HTMLElement | null;
    const row = active?.closest<HTMLElement>(`.${classes.row}`) ?? null;
    const nearest = (choices: HTMLElement[], x: number | null): void => {
      const visible = choices.filter((node) => node.offsetParent !== null);
      if (!visible.length) return;
      const target = x === null
        ? visible[0]
        : visible.sort((left, right) => {
          const a = left.getBoundingClientRect();
          const b = right.getBoundingClientRect();
          return Math.abs(a.left + a.width / 2 - x) - Math.abs(b.left + b.width / 2 - x);
        })[0];
      target?.focus({ preventScroll: true });
    };
    if (!row) {
      nearest(rows[0] ? [...rows[0].querySelectorAll<HTMLElement>("button")] : [], null);
      return;
    }
    const keys = [...row.querySelectorAll<HTMLElement>("button")];
    const index = active ? keys.indexOf(active) : -1;
    if (direction === "left" || direction === "right") {
      const step = direction === "right" ? 1 : -1;
      keys[(index + step + keys.length) % keys.length]?.focus({ preventScroll: true });
      return;
    }
    const rowIndex = rows.indexOf(row);
    const rect = active?.getBoundingClientRect();
    const centerX = rect ? rect.left + rect.width / 2 : null;
    if (direction === "up" && rowIndex === 0) return;
    const nextRow = rows[rowIndex + (direction === "down" ? 1 : -1)];
    if (nextRow) nearest([...nextRow.querySelectorAll<HTMLElement>("button")], centerX);
  }

  function keyClick(target: HTMLElement): void {
    const key = target.closest<HTMLElement>("[data-pn-key]");
    if (key) {
      setValue(`${input.value}${key.dataset.pnKey || ""}`);
      if (shift) {
        shift = false;
        updateLabels();
      }
      return;
    }
    const action = target.closest<HTMLElement>("[data-pn-key-action]")?.dataset.pnKeyAction || "";
    switch (action) {
      case "space": setValue(`${input.value} `); break;
      case "tab": setValue(`${input.value}  `); break;
      case "backspace": setValue(input.value.slice(0, -1)); break;
      case "enter": submit(); break;
      case "close": hide(); break;
      case "shift": shift = !shift; updateLabels(); break;
      case "caps": caps = !caps; updateLabels(); break;
      case "left": {
        const position = Math.max(0, (input.selectionStart ?? input.value.length) - 1);
        input.setSelectionRange(position, position);
        options.onChange?.(input.value);
        break;
      }
      case "right": {
        const position = Math.min(input.value.length, (input.selectionStart ?? input.value.length) + 1);
        input.setSelectionRange(position, position);
        options.onChange?.(input.value);
        break;
      }
    }
  }

  root.addEventListener("click", (event) => {
    if (event.target instanceof HTMLElement) keyClick(event.target);
  });

  function show(): void {
    build();
    root.hidden = false;
    if (options.toggle) options.toggle.hidden = true;
    updateLabels();
    root.querySelector<HTMLElement>("button")?.focus({ preventScroll: true });
  }

  function hide(silent = false): void {
    root.hidden = true;
    if (options.toggle) options.toggle.hidden = false;
    options.toggle?.focus({ preventScroll: true });
    if (!silent) options.onClose?.();
  }

  return {
    show,
    hide,
    toggle() {
      if (root.hidden) show();
      else hide();
    },
    visible: () => !root.hidden,
    focusFirst() {
      root.querySelector<HTMLElement>("button")?.focus({ preventScroll: true });
    },
    refresh() {
      build();
      updateLabels();
      fill(root);
    },
    handleAction(action) {
      switch (action) {
        case "back":
        case "cancel": hide(); return true;
        case "left":
        case "right":
        case "up":
        case "down": move(action); return true;
        case "accept": {
          const active = document.activeElement as HTMLElement | null;
          if (active?.closest(`.${classes.row}`)) active.click();
          else this.focusFirst();
          return true;
        }
        case "options":
          root.querySelector<HTMLElement>('[data-pn-key-action="backspace"]')?.click();
          return true;
        case "view":
          root.querySelector<HTMLElement>('[data-pn-key-action="space"]')?.click();
          return true;
        case "leftTrigger":
          root.querySelector<HTMLElement>('[data-pn-key-action="shift"]')?.click();
          return true;
        case "rightTrigger":
          root.querySelector<HTMLElement>('[data-pn-key-action="enter"]')?.click();
          return true;
        case "leftStick":
          root.querySelector<HTMLElement>('[data-pn-key-action="caps"]')?.click();
          return true;
        default:
          return false;
      }
    },
  } as VirtualKeyboard;
}
