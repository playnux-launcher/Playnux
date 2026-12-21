import { t } from "./big-picture/i18n";
let toast: HTMLElement | null = null;
let timer = 0;
export function messageOf(error: unknown, fallback = t("Could not complete the operation.")): string {
  if (error instanceof Error && error.message.trim()) return error.message.trim();
  if (typeof error === "string" && error.trim()) return error.trim();
  return fallback;
}
export function showToast(message: string, error = false): void {
  if (!toast) { toast = document.createElement("div"); toast.className="toast"; toast.setAttribute("role","status"); document.body.append(toast); }
  toast.textContent=message; toast.dataset.error=String(error); toast.hidden=false; clearTimeout(timer); timer=window.setTimeout(()=>{if(toast)toast.hidden=true;},3500);
}
