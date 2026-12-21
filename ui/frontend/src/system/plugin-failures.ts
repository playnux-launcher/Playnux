/**
 * The "plugin was disabled after an error" notice shown in the library.
 *
 * It records one item per plugin, offers the report button (which the Settings
 * reports flow handles) and a re-enable action. The polling interval stays with
 * the caller, so this module is only the notice itself.
 */

import * as HostService from "../../bindings/github.com/playnux/ui/host/host.js";
import { byId } from "../components/ui";
import { t } from "../i18n";
import { messageOf, showToast } from "../shared/feedback";

export interface PluginFailureOptions {
  /** Opens the plugin report for the plugin that failed. */
  reportPlugin: (pluginID: string) => void;
  /** Adds the failure to the persistent notifications and report history. */
  notify: (name: string, message: string) => void;
  /** Opens the persistent System error log. */
  openLogs: () => void;
}

export interface PluginFailureNotice {
  show: (pluginID: string, name: string, message: string, canEnable?: boolean) => void;
  /** Loads the failures the Core knows about and shows any new ones. */
  refresh: () => Promise<void>;
}

export function setupPluginFailures(options: PluginFailureOptions): PluginFailureNotice {
  const notice = byId<HTMLElement>("plugin-failure-notice");
  const list = byId<HTMLElement>("plugin-failure-list");
  const announced = new Set<string>();

  function show(pluginID: string, name: string, message: string, canEnable = false): void {
    if (!pluginID || announced.has(pluginID)) return;
    announced.add(pluginID);
    const item = document.createElement("section");
    item.className = "plugin-failure-item";
    const summary = document.createElement("p");
    summary.textContent = t("{0} was disabled after an error: {1}", name, message);
    const dismiss = document.createElement("button");
    dismiss.type = "button";
    dismiss.className = "plugin-failure-close";
    dismiss.textContent = "×";
    dismiss.setAttribute("aria-label", t("Close"));
    dismiss.addEventListener("click", () => {
      item.remove();
      if (!list.childElementCount) notice.hidden = true;
    });
    const report = document.createElement("button");
    report.type = "button";
    report.className = "primary-button";
    report.textContent = t("Report plugin error");
    report.addEventListener("click", () => options.reportPlugin(pluginID));
    const logs = document.createElement("button");
    logs.type = "button";
    logs.className = "ghost-button";
    logs.textContent = t("Open logs");
    logs.addEventListener("click", options.openLogs);
    item.append(dismiss, summary, report, logs);
    if (canEnable) {
      const enable = document.createElement("button");
      enable.type = "button";
      enable.className = "ghost-button";
      enable.textContent = t("Enable plugin again");
      enable.addEventListener("click", () => {
        void HostService.SetPluginEnabled(pluginID, true).then(() => {
          announced.delete(pluginID);
          item.remove();
          if (!list.childElementCount) notice.hidden = true;
        }).catch((error) => showToast(messageOf(error), true));
      });
      item.append(enable);
    }
    list.append(item);
    notice.hidden = false;
    options.notify(name, message);
  }

  async function refresh(): Promise<void> {
    try {
      const notifications = await HostService.GetNotifications();
      for (const failure of notifications ?? []) {
        if (failure.kind !== "plugin_failure" || !failure.plugin_id) continue;
        show(failure.plugin_id, failure.name ?? failure.plugin_id, failure.message, failure.can_enable);
      }
    } catch { /* Failure reporting must never interrupt normal app use. */ }
  }

  return { show, refresh };
}
