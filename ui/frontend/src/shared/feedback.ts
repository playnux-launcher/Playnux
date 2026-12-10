/**
 * User-facing feedback shared by every screen.
 *
 * `messageOf` turns anything the Wails bridge rejects with into one readable
 * sentence, and `showToast` owns the single transient status line. Screens never
 * build their own error strings or timers.
 */

import { t } from "../i18n";
import { byId } from "../components/ui";

const toast = byId<HTMLElement>("toast");
let toastTimer = 0;

/**
 * Normalizes a thrown value or bridge rejection into a displayable message.
 * `fallback` is used when the error carries no text of its own, so a caller can
 * say what failed instead of showing a generic sentence.
 */
export function messageOf(error: unknown, fallback = t("Could not complete the operation.")): string {
  let message = "";
  if (typeof error === "string") {
    message = error;
  } else if (error instanceof Error) {
    message = error.message;
  } else if (error && typeof error === "object" && "message" in error) {
    message = String((error as { message: unknown }).message);
  }
  const cleaned = message.replace(/^(RuntimeError|Error):\s*/i, "").trim();
  return cleaned || fallback;
}

/**
 * Shows the status line for a few seconds. Errors stay longer and keep the error
 * styling; a second call replaces the first one instead of stacking.
 */
export function showToast(message: string, isError = false): void {
  toast.textContent = message;
  toast.classList.toggle("is-error", isError);
  toast.classList.add("is-visible");
  window.clearTimeout(toastTimer);
  toastTimer = window.setTimeout(() => {
    toast.classList.remove("is-visible");
  }, isError ? 7000 : 4200);
}
