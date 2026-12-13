import { Browser } from "@wailsio/runtime";
import * as Host from "../../bindings/github.com/playnux/ui/host/host.js";
import type { Manifest, SettingField } from "../../bindings/github.com/playnux/core/plugins/api/models.js";
import type { PluginSettings } from "../../bindings/github.com/playnux/core/app/models.js";
import { t } from "../i18n";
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
  title.textContent = manifest.name;
  section.append(title);

  if (manifest.description) {
    const description = document.createElement("p");
    description.className = "plugin-description";
    description.textContent = manifest.description;
    section.append(description);
  }

  const state = document.createElement("div");
  state.className = "settings-credential";
  const stateLabel = document.createElement("span");
  stateLabel.setAttribute("role", "status");
  state.append(stateLabel);
  section.append(state);

  const fields = manifest.settings ?? [];
  const controls = new Map<string, Control>();
  const form = document.createElement("form");
  form.className = "integration-provider";
  section.append(form);

  const fieldset = document.createElement("fieldset");
  fieldset.className = "desktop-group";
  const legend = document.createElement("legend");
  legend.textContent = manifest.name;
  fieldset.append(legend);
  form.append(fieldset);

  const fieldList = document.createElement("div");
  fieldList.className = "desktop-fields plugin-settings-fields";
  fieldset.append(fieldList);

  for (const field of fields) {
    fieldList.append(createField(manifest.id, field, controls, context));
  }

  const actions = document.createElement("div");
  actions.className = "desktop-actions";
  const save = document.createElement("button");
  save.type = "submit";
  save.className = "primary-button";
  save.textContent = t("Save");
  actions.append(save);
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
  actions.append(clear);
  fieldset.append(actions);

  if (!fields.length) {
    fieldList.hidden = true;
    actions.hidden = true;
  }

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
      if (field.type === "select" || field.type === "range" || field.type === "number") {
        control.value = settings.values?.[field.key] ?? field.default ?? "";
        continue;
      }
      control.value = field.secret ? "" : settings.values?.[field.key] ?? field.default ?? "";
      if (field.secret && (control instanceof HTMLInputElement || control instanceof HTMLTextAreaElement)) {
        control.placeholder = settings.saved?.[field.key]
          ? t("Saved — leave blank to keep")
          : field.placeholder ?? "";
      }
    }
  }

  form.addEventListener("submit", (event) => {
    event.preventDefault();
    const values: Record<string, string> = {};
    for (const field of fields) {
      const control = controls.get(field.key);
      if (!control) continue;
      if (field.type === "boolean") {
        values[field.key] = (control as HTMLInputElement).checked ? "true" : "false";
        continue;
      }
      values[field.key] = control.value;
    }
    void context.run(async () => {
      await Host.SavePluginSettings(manifest.id, values);
      await render(await Host.GetPluginSettings(manifest.id));
      context.status.textContent = t("Credentials saved.");
    });
  });

  return {
    section,
    refresh: async () => render(await Host.GetPluginSettings(manifest.id)),
  };
}

function createField(
  pluginID: string,
  field: SettingField,
  controls: Map<string, Control>,
  context: SettingsOperations,
): HTMLElement {
  const wrapper = document.createElement("div");
  wrapper.className = field.type === "boolean" ? "plugin-setting plugin-setting-toggle" : "plugin-setting";
  const id = `plugin-${pluginID}-${field.key}`;

  const label = document.createElement("label");
  label.htmlFor = id;
  label.textContent = field.label;
  const control = buildControl(id, field);
  controls.set(field.key, control);
  const help = createHelp(field);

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

function buildControl(id: string, field: SettingField): Control {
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
      item.textContent = option.label;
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

function createHelp(field: SettingField): HTMLElement | null {
  if (!field.help && !field.help_url) return null;
  const help = document.createElement("p");
  help.className = "plugin-field-help";
  if (field.help) help.textContent = field.help;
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
