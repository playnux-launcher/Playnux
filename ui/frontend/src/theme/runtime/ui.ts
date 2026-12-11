/**
 * Small page chrome: the transient status line and the top-bar clock.
 *
 * Both were repeated in themes; the runtime creates the element when the theme
 * does not provide one, and keeps the theme's classes so its skin still applies.
 */
import { locale as currentLocale } from "./i18n";

export interface Toast {
  show(message: string, durationMs?: number): void;
  hide(): void;
}

export interface ToastOptions {
  /** Existing element to reuse; otherwise the runtime creates one. */
  root?: HTMLElement | null;
  /** Where a created element is appended. Defaults to body. */
  parent?: HTMLElement;
  className?: string;
  durationMs?: number;
}

export function createToast(options: ToastOptions = {}): Toast {
  let node = options.root ?? null;
  let timer = 0;
  const duration = options.durationMs ?? 3200;

  function element(): HTMLElement {
    if (node) return node;
    const created = document.createElement("p");
    created.className = `${options.className || "pn-toast"} theme-status`;
    created.setAttribute("role", "status");
    created.setAttribute("aria-live", "polite");
    (options.parent || document.body).append(created);
    node = created;
    return created;
  }

  return {
    show(message: string, durationMs?: number) {
      const target = element();
      target.textContent = message;
      target.classList.add("is-visible");
      window.clearTimeout(timer);
      timer = window.setTimeout(() => target.classList.remove("is-visible"), durationMs ?? duration);
    },
    hide() {
      window.clearTimeout(timer);
      node?.classList.remove("is-visible");
    },
  };
}

/** startClock keeps a node updated with the current time. It returns a stop
 *  function so a theme can dispose it when its surface closes. */
export function startClock(
  node: HTMLElement | null,
  options: { intervalMs?: number; locale?: string } = {},
): () => void {
  if (!node) return () => {};
  const tick = (): void => {
    node.textContent = new Date().toLocaleTimeString(options.locale || currentLocale(), {
      hour: "2-digit",
      minute: "2-digit",
    });
  };
  tick();
  const timer = window.setInterval(tick, options.intervalMs ?? 15000);
  return () => window.clearInterval(timer);
}
