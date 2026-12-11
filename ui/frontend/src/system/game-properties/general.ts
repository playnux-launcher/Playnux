import * as Host from "../../../bindings/github.com/playnux/ui/host/host.js";
import type { Game } from "../../../bindings/github.com/playnux/core/models/models.js";
import { t } from "../../i18n";
import { byId } from "../../components/ui";
import type { PropertiesTab } from "./dirty-state";

export interface GeneralPropertiesOptions {
  getGame: () => Game | null;
  isCurrent: (game: Game) => boolean;
  isBusy: () => boolean;
  setBusy: (busy: boolean) => void;
  markClean: (tab: PropertiesTab) => void;
  error: (error: unknown) => string;
  recordGameError: (game: string, action: string, message: string) => void;
  toast: (message: string, isError?: boolean) => void;
  onGameUpdated: (game: Game) => void;
}

export interface GeneralPropertiesController {
  render(): void;
}

function lines(value: string): string[] {
  return value.split(/[\n,]/).map((item) => item.trim()).filter(Boolean);
}

function dateValue(value: string | null | undefined): string {
  if (!value) return "";
  const match = /^\d{4}-\d{2}-\d{2}/.exec(value);
  return match ? match[0] : "";
}

function dateTimeLocalValue(value: string | null | undefined): string {
  if (!value) return "";
  const date = new Date(value);
  if (Number.isNaN(date.getTime())) return "";
  const local = new Date(date.getTime() - date.getTimezoneOffset() * 60000);
  return local.toISOString().slice(0, 16);
}

/** Owns editable metadata and plugin-provided fields; Game remains with Settings' coordinator. */
export function createGeneralPropertiesController(options: GeneralPropertiesOptions): GeneralPropertiesController {
  const form = byId<HTMLFormElement>("general-form");
  const name = byId<HTMLInputElement>("general-name");
  const release = byId<HTMLInputElement>("general-release");
  const playtime = byId<HTMLInputElement>("general-playtime");
  const lastPlayed = byId<HTMLInputElement>("general-last-played");
  const version = byId<HTMLInputElement>("general-version");
  const critic = byId<HTMLInputElement>("general-critic");
  const community = byId<HTMLInputElement>("general-community");
  const userScore = byId<HTMLInputElement>("general-user");
  const trailer = byId<HTMLInputElement>("general-trailer");
  const description = byId<HTMLTextAreaElement>("general-description");
  const genres = byId<HTMLInputElement>("general-genres");
  const developers = byId<HTMLInputElement>("general-developers");
  const publishers = byId<HTMLInputElement>("general-publishers");
  const platforms = byId<HTMLInputElement>("general-platforms");
  const tags = byId<HTMLInputElement>("general-tags");
  const categories = byId<HTMLInputElement>("general-categories");
  const features = byId<HTMLInputElement>("general-features");
  const metadataMode = byId<HTMLSelectElement>("general-metadata-mode");
  const metadataFetch = byId<HTMLButtonElement>("general-fetch");
  const status = byId<HTMLElement>("general-status");
  const pluginStatus = byId<HTMLElement>("game-plugin-properties-status");
  const pluginRoot = byId<HTMLElement>("game-plugin-properties");
  const pluginContainers: Record<string, HTMLElement> = {
    general: pluginRoot,
    details: byId<HTMLElement>("plugin-properties-details"),
    artwork: byId<HTMLElement>("plugin-properties-artwork"),
    launch: byId<HTMLElement>("plugin-properties-launch"),
  };
  let fieldsGeneration = 0;
  let gameGeneration = 0;
  let initialPlaytimeValue = "";
  let initialLastPlayedValue = "";

  function scoreValue(field: HTMLInputElement): number | null {
    if (!field.value.trim()) return null;
    const value = Number(field.value);
    return Number.isFinite(value) ? value : null;
  }

  async function renderPluginFields(target: Game): Promise<void> {
    const generation = ++fieldsGeneration;
    pluginStatus.textContent = "";
    Object.values(pluginContainers).forEach((container) => container.replaceChildren());
    try {
      const fields = await Host.GetGamePluginProperties(target.id);
      if (generation !== fieldsGeneration || !options.isCurrent(target)) return;
      for (const field of fields ?? []) {
        const destination = pluginContainers[field.tab || "general"] ?? pluginRoot;
        const wrapper = document.createElement("div");
        wrapper.className = "field plugin-property";
        const label = document.createElement("label");
        label.textContent = `${field.label} · ${field.plugin_name}`;
        wrapper.append(label);
        if (field.type === "steam_game") {
          const current = field.value as { app_id?: string; name?: string; image?: string } | undefined;
          const summary = document.createElement("div");
          summary.className = "plugin-steam-current";
          if (current?.image) {
            const image = document.createElement("img"); image.src = current.image; image.alt = ""; summary.append(image);
          }
          const currentName = document.createElement("span");
          currentName.textContent = current?.name ? `${current.name} (${current.app_id})` : t("No Steam game linked");
          summary.append(currentName);
          const search = document.createElement("input");
          search.type = "search"; search.placeholder = t("Search Steam games"); search.value = target.name;
          const results = document.createElement("div"); results.className = "plugin-steam-results";
          const searchButton = document.createElement("button");
          searchButton.type = "button"; searchButton.className = "ghost-button"; searchButton.textContent = t("Search");
          const fieldsVersion = fieldsGeneration;
          searchButton.addEventListener("click", async () => {
            const request = fieldsGeneration;
            results.replaceChildren(); searchButton.disabled = true;
            try {
              const candidates = await Host.SearchSteamApps(search.value.trim());
              if (request !== fieldsGeneration || !options.isCurrent(target)) return;
              for (const candidate of candidates ?? []) {
                const option = document.createElement("button"); option.type = "button"; option.className = "plugin-steam-option";
                const image = document.createElement("img"); image.src = candidate.image; image.alt = ""; image.loading = "lazy";
                const title = document.createElement("span"); title.textContent = candidate.name;
                option.append(image, title);
                option.addEventListener("click", async () => {
                  option.disabled = true;
                  try {
                    await Host.SetGamePluginProperty(target.id, field.plugin_id, field.key, candidate);
                    if (request === fieldsGeneration && fieldsVersion === fieldsGeneration && options.isCurrent(target)) await renderPluginFields(target);
                  } catch (error) { pluginStatus.textContent = options.error(error); option.disabled = false; }
                });
                results.append(option);
              }
              if (!candidates?.length) results.textContent = t("No Steam games found.");
            } catch (error) { if (request === fieldsGeneration) pluginStatus.textContent = options.error(error); }
            finally { if (request === fieldsGeneration) searchButton.disabled = false; }
          });
          wrapper.append(summary, search, searchButton, results);
        } else {
          const input = document.createElement(field.type === "long_text" ? "textarea" : "input");
          if (input instanceof HTMLInputElement) input.type = field.type === "number" ? "number" : field.type === "date" ? "date" : field.type === "url" ? "url" : "text";
          input.value = typeof field.value === "string" || typeof field.value === "number" ? String(field.value) : "";
          const fieldsVersion = fieldsGeneration;
          input.addEventListener("change", async () => {
            try { await Host.SetGamePluginProperty(target.id, field.plugin_id, field.key, input.value); }
            catch (error) {
              if (fieldsVersion === fieldsGeneration && options.isCurrent(target)) pluginStatus.textContent = options.error(error);
            }
          });
          wrapper.append(input);
        }
        if (field.description) { const note = document.createElement("small"); note.textContent = field.description; wrapper.append(note); }
        destination.append(wrapper);
      }
      pluginRoot.closest<HTMLElement>(".plugin-game-properties")!.hidden = !(fields ?? []).some((field) => !field.tab || field.tab === "general");
      for (const [tab, container] of Object.entries(pluginContainers)) {
        if (tab !== "general") container.hidden = !(fields ?? []).some((field) => (field.tab || "general") === tab);
      }
    } catch (error) {
      if (generation === fieldsGeneration && options.isCurrent(target)) pluginStatus.textContent = options.error(error);
    }
  }

  function render(): void {
    const game = options.getGame();
    if (!game) return;
    gameGeneration++;
    name.value = game.name;
    release.value = dateValue(game.release_date);
    initialPlaytimeValue = (game.playtime / 3600).toFixed(2);
    playtime.value = initialPlaytimeValue;
    initialLastPlayedValue = dateTimeLocalValue(game.last_activity);
    lastPlayed.value = initialLastPlayedValue;
    version.value = game.version || "";
    critic.value = game.critic_score == null ? "" : String(game.critic_score);
    community.value = game.community_score == null ? "" : String(game.community_score);
    userScore.value = game.user_score == null ? "" : String(game.user_score);
    trailer.value = game.trailer_url || "";
    description.value = game.description || "";
    genres.value = (game.genres || []).join(", ");
    developers.value = (game.developers || []).join(", ");
    publishers.value = (game.publishers || []).join(", ");
    platforms.value = (game.platforms || []).join(", ");
    tags.value = (game.tags || []).join(", ");
    categories.value = (game.categories || []).join(", ");
    features.value = (game.features || []).join(", ");
    status.textContent = "";
    options.markClean("general");
    void renderPluginFields(game);
  }

  form.addEventListener("submit", (event) => {
    event.preventDefault();
    const target = options.getGame();
    if (!target || options.isBusy()) return;
    const generation = gameGeneration;
    options.setBusy(true);
    status.textContent = t("Saving…");
    void Host.SaveGameDetails(target.id, {
      name: name.value, description: description.value, release_date: release.value, version: version.value,
      playtime_seconds: playtime.value === initialPlaytimeValue
        ? null : Math.round(Math.max(0, Number(playtime.value) || 0) * 3600),
      last_activity: lastPlayed.value === initialLastPlayedValue ? null : lastPlayed.value,
      genres: lines(genres.value), developers: lines(developers.value), publishers: lines(publishers.value),
      platforms: lines(platforms.value), tags: lines(tags.value), categories: lines(categories.value), features: lines(features.value),
      critic_score: scoreValue(critic), community_score: scoreValue(community), user_score: scoreValue(userScore), trailer_url: trailer.value,
    }).then((updated) => {
      if (!updated || generation !== gameGeneration || !options.isCurrent(target)) return;
      options.setBusy(false);
      options.onGameUpdated(updated);
      render();
      status.textContent = t("Metadata saved.");
      options.toast(t("Properties updated."));
    }).catch((error) => {
      if (generation === gameGeneration && options.isCurrent(target)) status.textContent = options.error(error);
    }).finally(() => { if (generation === gameGeneration) options.setBusy(false); });
  });

  metadataFetch.addEventListener("click", () => {
    const target = options.getGame();
    if (!target || options.isBusy()) return;
    const generation = gameGeneration;
    options.setBusy(true);
    metadataFetch.disabled = true;
    status.textContent = t("Fetching metadata…");
    void Host.GetMetadataSettings().then(async (settings) => {
      const updated = await Host.DownloadGameMetadata(target.id, settings.policy.sources, metadataMode.value);
      if (generation !== gameGeneration || !options.isCurrent(target) || !updated) return;
      options.setBusy(false);
      metadataFetch.disabled = false;
      options.onGameUpdated(updated);
      render();
      status.textContent = t("Metadata updated from providers.");
    }).catch((error) => {
      const message = options.error(error);
      if (generation === gameGeneration && options.isCurrent(target)) status.textContent = message;
      options.recordGameError(target.name, t("Metadata"), message);
    }).finally(() => {
      if (generation === gameGeneration) {
        options.setBusy(false);
        metadataFetch.disabled = false;
      }
    });
  });

  return { render };
}
