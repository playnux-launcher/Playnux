import { Browser } from "@wailsio/runtime";
import * as Host from "../../bindings/github.com/playnux/ui/host/host.js";
import type { Manifest, SettingField } from "../../bindings/github.com/playnux/core/plugins/api/models.js";
import type { PluginSettings } from "../../bindings/github.com/playnux/core/api/system/models.js";
import { language, t } from "../i18n";
import { pickOne } from "../components/pick-one";
import { actionMessage, actionOptions } from "./action-result";
import { createPluginFrame } from "./plugin-frame";
import { setSettingState, type SettingsOperations } from "./settings";

type Control = HTMLInputElement | HTMLTextAreaElement | HTMLSelectElement;

export interface PluginPanel {
  section: HTMLElement;
  refresh: () => Promise<void>;
}

/**
 * Builds a plugin settings screen from its manifest. The plugin declares only
 * key, label, and type; the controls come from the theme's standard components,
 * so no plugin needs to send HTML.
 */
export function createPluginPanel(manifest: Manifest, context: SettingsOperations): PluginPanel {
  const section = document.createElement("section");
  section.dataset.integrationPanel = manifest.id;
  section.dataset.pluginPanel = manifest.id;
  section.hidden = true;

  const title = document.createElement("h3");
  title.textContent = pluginText(manifest, manifest.name);
  section.append(title);

  const screens = manifest.screens ?? [];
  const screenHasDescription = screens.some((screen) => screen.tabs?.some((tab) => tab.description));
  if (manifest.description && !screenHasDescription) {
    const description = document.createElement("p");
    description.className = "plugin-description";
    description.textContent = pluginText(manifest, manifest.description);
    section.append(description);
  }

  const state = document.createElement("div");
  state.className = "settings-credential";
  const stateLabel = document.createElement("span");
  stateLabel.setAttribute("role", "status");
  state.append(stateLabel);
  section.append(state);

  const pageFrames: ReturnType<typeof createPluginFrame>[] = [];
  for (const screen of screens.filter((item) => item.page && !item.gameScoped)) {
    const fieldset = document.createElement("fieldset");
    fieldset.className = "desktop-group plugin-settings-page";
    const legend = document.createElement("legend");
    legend.textContent = pluginText(manifest, screen.title);
    fieldset.append(legend);
    if (screen.description) {
      const description = document.createElement("p");
      description.className = "plugin-description";
      description.textContent = pluginText(manifest, screen.description);
      fieldset.append(description);
    }
    const page = createPluginFrame({
      manifest,
      screenID: screen.id,
      page: screen.page!,
      title: pluginText(manifest, screen.title),
      className: "plugin-settings-page-frame",
    });
    pageFrames.push(page);
    fieldset.append(page.element);
    section.append(fieldset);
  }
  const tabs = screens.flatMap((screen) => (screen.tabs ?? []).map((tab) => ({ screen, tab })));
  const fields = [...(manifest.settings ?? []), ...tabs.flatMap(({ tab }) => tab.fields ?? [])];
  const controls = new Map<string, Control>();
  const optionDisplays = new Map<string, HTMLInputElement>();
  const actionButtons = new Map<string, HTMLButtonElement>();
  const detectAccount = tabs.flatMap(({ tab }) => tab.actions ?? [])
    .find((action) => action.type === "detect_account");
  let accountDetectionAttempted = false;
  const form = document.createElement("form");
  form.className = "integration-provider";
  section.append(form);

  const tabBar = document.createElement("div");
  tabBar.className = "plugin-screen-tabs";
  const tabBodies = new Map<string, HTMLElement>();
  let activeTab = tabs[0] ? `${tabs[0].screen.id}.${tabs[0].tab.id}` : "";
  for (const { screen, tab } of tabs) {
    const key = `${screen.id}.${tab.id}`;
    const button = document.createElement("button");
    button.type = "button";
    button.className = "ghost-button";
    button.textContent = pluginText(manifest, tab.title);
    button.setAttribute("aria-selected", String(key === activeTab));
    button.addEventListener("click", () => {
      activeTab = key;
      for (const [tabKey, body] of tabBodies) body.hidden = tabKey !== key;
      for (const item of tabBar.querySelectorAll<HTMLButtonElement>("button")) {
        item.setAttribute("aria-selected", String(item === button));
      }
    });
    tabBar.append(button);

    const fieldset = document.createElement("fieldset");
    fieldset.className = "desktop-group plugin-screen-tab";
    fieldset.hidden = key !== activeTab;
    const actionRow = document.createElement("div");
    actionRow.className = "plugin-action-buttons";
    const legend = document.createElement("legend");
    legend.textContent = pluginText(manifest, screen.title === manifest.name ? tab.title : `${screen.title} · ${tab.title}`);
    fieldset.append(legend);
    if (tab.description) {
      const description = document.createElement("p");
      description.className = "plugin-description";
      description.textContent = pluginText(manifest, tab.description);
      fieldset.append(description);
    }
    const fieldList = document.createElement("div");
    fieldList.className = "desktop-fields plugin-settings-fields";
    for (const field of tab.fields ?? []) fieldList.append(createField(manifest, field, controls, optionDisplays, context));
    fieldset.append(fieldList);
    for (const action of tab.actions ?? []) {
      // Account discovery is automatic when the page opens; the detected ID
      // remains editable and is saved with the normal account action.
      if (action.type === "search" || action.type === "detect_account") continue;
      const actionButton = document.createElement("button");
      actionButton.type = "button";
      actionButton.className = action.type === "configure_account" && !action.clearKey ? "primary-button" : "ghost-button";
      actionButton.textContent = pluginText(manifest, action.label);
      actionButtons.set(action.id, actionButton);
      actionButton.addEventListener("click", () => {
        void context.run(async () => {
          const values = readValues(fields, controls);
          if (action.type === "login") {
            const games = await Host.LoginStore(manifest.id);
            await context.reload?.(true);
            await render(await Host.GetPluginSettings(manifest.id));
            context.status.textContent = t("Account connected. {0} games imported.", games?.length ?? 0);
          } else if (action.type === "configure_account") {
            await Host.ConfigureAccount(
              manifest.id,
              values[action.accountField ?? ""] ?? "",
              action.clearKey ? "" : values[action.apiKeyField ?? ""] ?? "",
              action.clearKey || values[action.clearKeyField ?? ""] === "true",
            );
            if (action.apiKeyField) {
              const secret = controls.get(action.apiKeyField);
              if (secret) secret.value = "";
            }
            await context.reload?.(true);
            await render(await Host.GetPluginSettings(manifest.id));
            context.status.textContent = action.clearKey
              ? t("Saved API key removed and library synchronized.")
              : t("Account settings saved and library synchronized.");
          } else if (action.type === "plugin") {
            const result = await Host.RunPluginAction(action.id, values);
            context.status.textContent = pluginText(manifest, actionMessage(result, t("Done.")));
          }
        });
      });
      actionRow.append(actionButton);
    }
    if (actionRow.childElementCount) fieldset.append(actionRow);
    form.append(fieldset);
    tabBodies.set(key, fieldset);
  }
  if (tabs.length > 0) form.prepend(tabBar);

  for (const field of manifest.settings ?? []) {
    form.append(createField(manifest, field, controls, optionDisplays, context));
  }

  const actions = document.createElement("div");
  actions.className = "desktop-actions";
  const save = document.createElement("button");
  save.type = "submit";
  save.className = "primary-button";
  save.textContent = t("Save settings");
  const coreManaged = new Set(tabs.flatMap(({ tab }) => (tab.actions ?? [])
    .filter((action) => action.type === "configure_account")
    .flatMap((action) => [action.accountField, action.apiKeyField, action.clearKeyField].filter(Boolean))));
  const genericFields = fields.filter((field) => !coreManaged.has(field.key));
  if (genericFields.length > 0) actions.append(save);
  const clear = document.createElement("button");
  clear.type = "button";
  clear.className = "ghost-button";
  clear.textContent = t("Remove credentials");
  clear.addEventListener("click", () => {
    void context.run(async () => {
      await Host.ClearPluginSettings(manifest.id);
      await render(await Host.GetPluginSettings(manifest.id));
      context.status.textContent = t("Saved credentials removed.");
    });
  });
  clear.hidden = !(manifest.settings?.length);
  if (!clear.hidden) actions.append(clear);
  form.append(actions);
  actions.hidden = genericFields.length === 0 && clear.hidden;

  async function render(settings: PluginSettings): Promise<void> {
    const configured = settings.configured;
    if (fields.length) {
      setSettingState(stateLabel, configured ? t("Configured") : t("Not configured"), configured ? "ready" : "pending");
    } else {
      setSettingState(stateLabel, t("No configuration required"), "ready");
    }
    for (const field of fields) {
      const control = controls.get(field.key);
      if (!control) continue;
      if (control instanceof HTMLInputElement || control instanceof HTMLTextAreaElement) {
        control.required = Boolean(field.required) && !(field.secret && settings.saved?.[field.key]);
      }
      if (field.type === "boolean") {
        const raw = settings.values?.[field.key] ?? field.default ?? "false";
        (control as HTMLInputElement).checked = raw === "true";
        continue;
      }
      if (field.type === "plugin_option") {
        const raw = settings.values?.[field.key] ?? "";
        control.value = raw;
        const display = optionDisplays.get(field.key);
        if (display) {
          try {
            const value = JSON.parse(raw) as { title?: string; name?: string; label?: string };
            display.value = value.title ?? value.name ?? value.label ?? "";
          } catch {
            display.value = raw;
          }
        }
        continue;
      }
      if (field.type === "multi_select") {
        const selected = new Set<string>();
        try { for (const item of JSON.parse(settings.values?.[field.key] ?? "[]") as string[]) selected.add(item); } catch { /* Empty selection. */ }
        control.value = JSON.stringify([...selected]);
        for (const checkbox of section.querySelectorAll<HTMLInputElement>(`[data-multi-select="${CSS.escape(field.key)}"]`)) {
          checkbox.checked = selected.has(checkbox.value);
        }
        continue;
      }
      if (field.type === "select" || field.type === "range" || field.type === "number") {
        control.value = settings.values?.[field.key] ?? field.default ?? "";
        continue;
      }
      control.value = field.secret ? "" : settings.values?.[field.key] ?? field.default ?? "";
      if (field.secret && (control instanceof HTMLInputElement || control instanceof HTMLTextAreaElement)) {
        const saved = Boolean(settings.saved?.[field.key]);
        control.placeholder = saved ? "••••••••" : field.placeholder ?? "";
        control.title = saved ? t("Saved — leave blank to keep") : "";
      }
    }
    for (const [actionID, actionButton] of actionButtons) {
      const action = tabs.flatMap(({ tab }) => tab.actions ?? []).find((item) => item.id === actionID);
      if (action?.clearKey) actionButton.hidden = !settings.saved?.[action.apiKeyField ?? ""];
    }
    if (detectAccount && !accountDetectionAttempted) {
      accountDetectionAttempted = true;
      const accountField = detectAccount.accountField ?? "";
      const accountControl = controls.get(accountField);
      if (accountControl && !accountControl.value.trim()) {
        try {
          const detected = await Host.DetectStoreAccountID(manifest.id);
          if (detected) accountControl.value = detected;
        } catch {
          // A missing local account is normal; the user can enter the ID.
        }
      }
    }
  }

  form.addEventListener("submit", (event) => {
    event.preventDefault();
    const values = readValues(genericFields, controls);
    void context.run(async () => {
      await Host.SavePluginSettings(manifest.id, values);
      if (manifest.kind === "store") await context.reload?.(true);
      await render(await Host.GetPluginSettings(manifest.id));
      context.status.textContent = manifest.kind === "store"
        ? t("Credentials saved and library synchronized.")
        : t("Credentials saved.");
    });
  });

  return {
    section,
    refresh: async () => {
      for (const page of pageFrames) page.refresh();
      render(await Host.GetPluginSettings(manifest.id));
    },
  };
}

function readValues(fields: SettingField[], controls: Map<string, Control>): Record<string, string> {
  const values: Record<string, string> = {};
  for (const field of fields) {
    const control = controls.get(field.key);
    if (!control) continue;
    values[field.key] = field.type === "boolean"
      ? String((control as HTMLInputElement).checked)
      : control.value;
  }
  return values;
}

function pluginText(manifest: Manifest, english: string): string {
  return manifest.translations?.[language]?.[english] ?? english;
}

function createField(
  manifest: Manifest,
  field: SettingField,
  controls: Map<string, Control>,
  optionDisplays: Map<string, HTMLInputElement>,
  context: SettingsOperations,
): HTMLElement {
  const pluginID = manifest.id;
  const wrapper = document.createElement("div");
  wrapper.className = field.type === "boolean" ? "plugin-setting plugin-setting-toggle" : "plugin-setting";
  const id = `plugin-${pluginID}-${field.key}`;

  const label = document.createElement("label");
  label.htmlFor = id;
  label.textContent = pluginText(manifest, field.label);
  if (field.type === "plugin_option") {
    const value = document.createElement("input");
    value.id = id;
    value.type = "hidden";
    controls.set(field.key, value);
    const search = document.createElement("input");
    search.type = "search";
    search.placeholder = pluginText(manifest, field.placeholder ?? field.label);
    optionDisplays.set(field.key, search);
    const searchButton = document.createElement("button");
    searchButton.type = "button";
    searchButton.className = "ghost-button";
    searchButton.textContent = t("Search");
    searchButton.addEventListener("click", () => {
      void context.run(async () => {
        const options = actionOptions(await Host.RunPluginAction(field.searchAction!, { query: search.value.trim() }));
        if (!options.length) {
          context.status.textContent = t("No matching options found.");
          return;
        }
        const selected = await pickOne("details", options.map((option) => ({
          id: option.id,
          title: option.title,
          thumbnailUrl: option.thumbnail,
          value: option.value,
        })));
        if (!selected) return;
        value.value = JSON.stringify(selected.value ?? { id: selected.id, title: selected.title });
        search.value = selected.title;
      });
    });
    const help = createHelp(field, manifest);
    wrapper.append(label, search, searchButton);
    if (help) wrapper.append(help);
    return wrapper;
  }
  if (field.type === "multi_select") {
    const value = document.createElement("input");
    value.id = id;
    value.type = "hidden";
    value.value = "[]";
    controls.set(field.key, value);
    const list = document.createElement("div");
    list.className = "plugin-setting-checklist";
    for (const option of field.options ?? []) {
      const row = document.createElement("label");
      row.className = "plugin-setting-checklist-item";
      const checkbox = document.createElement("input");
      checkbox.type = "checkbox";
      checkbox.value = option.value;
      checkbox.dataset.multiSelect = field.key;
      checkbox.addEventListener("change", () => {
        const checked = Array.from(list.querySelectorAll<HTMLInputElement>("input:checked"), (item) => item.value);
        value.value = JSON.stringify(checked);
      });
      row.append(checkbox, document.createTextNode(pluginText(manifest, option.label)));
      list.append(row);
    }
    const help = createHelp(field, manifest);
    wrapper.append(label, list, value);
    if (help) wrapper.append(help);
    return wrapper;
  }
  const control = buildControl(id, field, manifest);
  controls.set(field.key, control);
  const help = createHelp(field, manifest);

  if (field.type === "boolean") {
    label.prepend(control);
    wrapper.append(label);
  } else {
    wrapper.append(label, control);
  }

  if (field.type === "path") {
    const browse = document.createElement("button");
    browse.type = "button";
    browse.className = "ghost-button";
    browse.textContent = t("Browse…");
    browse.addEventListener("click", () => {
      void context.run(async () => {
        const selected = await Host.PickDirectory();
        if (selected) (control as HTMLInputElement).value = selected;
      });
    });
    wrapper.append(browse);
  }

  if (field.type === "range") {
    const output = document.createElement("output");
    output.textContent = control.value;
    control.addEventListener("input", () => { output.textContent = control.value; });
    wrapper.append(output);
  }

  if (help) wrapper.append(help);
  return wrapper;
}

function buildControl(id: string, field: SettingField, manifest: Manifest): Control {
  if (field.type === "textarea") {
    const textarea = document.createElement("textarea");
    textarea.id = id;
    textarea.rows = 3;
    textarea.placeholder = field.placeholder ?? "";
    return textarea;
  }
  if (field.type === "select") {
    const select = document.createElement("select");
    select.id = id;
    for (const option of field.options ?? []) {
      const item = document.createElement("option");
      item.value = option.value;
      item.textContent = pluginText(manifest, option.label);
      select.append(item);
    }
    return select;
  }
  const input = document.createElement("input");
  input.id = id;
  input.placeholder = field.placeholder ?? "";
  switch (field.type) {
    case "password":
      input.type = "password";
      input.autocomplete = "new-password";
      break;
    case "number":
      input.type = "number";
      break;
    case "range":
      input.type = "range";
      input.min = String(field.min ?? 0);
      input.max = String(field.max ?? 100);
      input.step = String(field.step ?? 1);
      input.value = field.default ?? input.min;
      break;
    case "boolean":
      input.type = "checkbox";
      break;
    default:
      input.type = "text";
      break;
  }
  if (field.required) input.required = true;
  return input;
}

function createHelp(field: SettingField, manifest: Manifest): HTMLElement | null {
  if (!field.help && !field.help_url) return null;
  const help = document.createElement("p");
  help.className = "plugin-field-help";
  if (field.help) help.textContent = pluginText(manifest, field.help);
  if (field.help_url) {
    const link = document.createElement("button");
    link.type = "button";
    link.className = "ghost-button compact";
    link.textContent = t("Open page…");
    link.addEventListener("click", () => { void Browser.OpenURL(field.help_url!); });
    help.append(field.help_url && field.help ? " " : "", link);
  }
  return help;
}
