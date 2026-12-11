import { t } from "../../i18n";

export type PropertiesTab = "general" | "details" | "artwork" | "launch";

export function createPropertiesDirtyState(
  dialog: HTMLDialogElement,
  tabs: HTMLButtonElement[],
) {
  const dirty = new Set<PropertiesTab>();

  function render(): void {
    for (const button of tabs) {
      const changed = dirty.has(button.dataset.propertiesTab as PropertiesTab);
      button.classList.toggle("is-dirty", changed);
      if (changed) button.title = t("Unsaved changes");
      else button.removeAttribute("title");
    }
  }

  function markClean(tab: PropertiesTab): void {
    if (dirty.delete(tab)) render();
  }

  function trackChange(event: Event): void {
    const control = event.target as HTMLElement;
    const panel = control.closest<HTMLElement>("[data-properties-panel]");
    const tab = panel?.dataset.propertiesPanel as PropertiesTab | undefined;
    // Searching or switching artwork slots does not alter a saved game field.
    if (!tab || (tab === "artwork" && !control.matches("#artwork-file, #artwork-url"))) return;
    dirty.add(tab);
    render();
  }

  dialog.addEventListener("input", trackChange);
  dialog.addEventListener("change", trackChange);

  return {
    markClean,
    clear(): void {
      dirty.clear();
      render();
    },
    hasChanges(): boolean {
      return dirty.size > 0;
    },
    confirmDiscard(): boolean {
      return dirty.size === 0 || window.confirm(t("Discard unsaved changes?"));
    },
  };
}
