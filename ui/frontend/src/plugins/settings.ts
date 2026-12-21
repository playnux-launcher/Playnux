import * as Host from "../../bindings/github.com/playnux/ui/host/host.js";
import type { StoreInfo } from "../../bindings/github.com/playnux/core/api/system/models.js";
import type { Manifest } from "../../bindings/github.com/playnux/core/plugins/api/models.js";

import type { SettingState } from "../components/ui";

export { button, setSettingState, type SettingState } from "../components/ui";

export interface SettingsOperations {
  status: HTMLElement;
  run: (task: () => Promise<void>, feedback?: HTMLElement) => Promise<void>;
  error: (error: unknown) => string;
  report: (message: string, error?: boolean) => void;
  reload?: (discoverNew?: boolean) => Promise<void>;
}

export interface SettingsContext extends SettingsOperations {
  store: StoreInfo;
  manifest?: Manifest;
  reload: (discoverNew?: boolean) => Promise<void>;
  sync: () => void;
}

export interface SettingsProperty {
  label: string;
  value: string;
  state?: SettingState;
}

export function bindDirectoryPicker(control: HTMLButtonElement, path: HTMLInputElement, context: SettingsOperations): void {
  control.addEventListener("click", () => void context.run(async () => {
    const selected = await Host.PickDirectory();
    if (selected) path.value = selected;
  }));
}
