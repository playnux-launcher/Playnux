import * as Host from "../../../bindings/github.com/playnux/ui/host/host.js";
import type { Game } from "../../../bindings/github.com/playnux/core/game/models.js";
import { language, t } from "../../i18n";
import { byId } from "../../components/ui";
import { pickOne } from "../../components/pick-one";
import { loadArtworkImage } from "../../shared/artwork-images";
import { actionOptions } from "../../plugins/action-result";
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
    const destinations = new Set([
      ...Object.values(pluginContainers),
      ...Array.from(document.querySelectorAll<HTMLElement>("[data-plugin-property-tab]")),
    ]);
    destinations.forEach((container) => container.replaceChildren());
    try {
      const [manifests, gameData, failures] = await Promise.all([
        Host.GetPlugins(),
        Host.GetGameData(target.id),
        Host.GetPluginFailures(),
      ]);
      if (generation !== fieldsGeneration || !options.isCurrent(target)) return;
      const disabled = new Set((failures ?? []).map((failure) => failure.plugin_id));
      const fields = (manifests ?? []).filter((manifest) => !disabled.has(manifest.id)).flatMap((manifest) =>
        (manifest.gameProperties ?? []).map((property) => ({
          ...property,
          plugin_id: manifest.id,
          plugin_name: manifest.name,
          translations: manifest.translations,
          value: gameData?.plugins?.[manifest.id]?.fields?.[property.key],
        })),
      );
      for (const field of fields) {
        const tab = field.tab || "general";
        const destination = pluginContainers[tab]
          ?? Array.from(document.querySelectorAll<HTMLElement>("[data-plugin-property-tab]"))
            .find((container) => container.dataset.pluginPropertyTab === `${field.plugin_id}:${tab}`)
          ?? pluginRoot;
        const wrapper = document.createElement("div");
        wrapper.className = "field plugin-property";
        const label = document.createElement("label");
        label.textContent = `${pluginText(field, field.label)} · ${field.plugin_name}`;
        wrapper.append(label);
        if (field.searchPlugin && field.searchAction && field.type === "select") {
          const select = document.createElement("select");
          select.add(new Option(t("Automatic"), ""));
          const status = document.createElement("small");
          status.className = "plugin-search-status";
          status.textContent = t("Loading options…");
          const fieldsVersion = fieldsGeneration;
          const saved = field.value as { path?: string; value?: string } | string | undefined;
          const selectedPath = typeof saved === "string" ? saved : saved?.path ?? saved?.value ?? "";
          void Host.RunPluginAction(field.searchAction!, { query: "" }).then((result) => {
            if (fieldsVersion !== fieldsGeneration || !options.isCurrent(target)) return;
            const candidates = actionOptions(result);
            const values = new Map<string, unknown>();
            for (const candidate of candidates) {
              values.set(candidate.id, candidate.value ?? candidate.id);
              select.add(new Option(candidate.title, candidate.id));
            }
            select.value = selectedPath;
            status.textContent = candidates.length ? "" : t("No options were found.");
            select.addEventListener("change", async () => {
              try {
                await Host.AddGameData(target.id, {
                  plugins: { [field.plugin_id]: { fields: { [field.key]: values.get(select.value) ?? "" } } },
                });
              } catch (error) {
                if (fieldsVersion === fieldsGeneration && options.isCurrent(target)) pluginStatus.textContent = options.error(error);
              }
            });
          }).catch((error) => {
            if (fieldsVersion === fieldsGeneration && options.isCurrent(target)) status.textContent = options.error(error);
          });
          wrapper.append(select, status);
        } else if (field.searchPlugin && field.searchAction) {
          const saved = field.value as { id?: string; app_id?: string; name?: string; image?: string } | undefined;
          const current = saved;
          const summary = document.createElement("div");
          summary.className = "plugin-option-current";
          if (current?.image) {
            const image = document.createElement("img"); image.alt = ""; loadArtworkImage(image, current.image, "icon"); summary.append(image);
          }
          const currentName = document.createElement("span");
          currentName.textContent = current?.name ? `${current.name} (${current.app_id ?? current.id ?? ""})` : t("No linked game");
          summary.append(currentName);
          const search = document.createElement("input");
          search.type = "search"; search.placeholder = t("Search matching games"); search.value = target.name;
          const searchButton = document.createElement("button");
          searchButton.type = "button"; searchButton.className = "ghost-button"; searchButton.textContent = t("Search");
          const searchStatus = document.createElement("small");
          searchStatus.className = "plugin-search-status";
          searchStatus.setAttribute("role", "status");
          const searchDetails = document.createElement("details");
          searchDetails.className = "plugin-game-link-tools";
          const searchSummary = document.createElement("summary");
          searchSummary.textContent = t("Change linked game");
          searchDetails.append(searchSummary);
          const fieldsVersion = fieldsGeneration;
          searchButton.addEventListener("click", async () => {
            const request = fieldsGeneration;
            searchButton.disabled = true;
            searchStatus.textContent = t("Searching…");
            try {
              const candidates = actionOptions(await Host.RunPluginAction(field.searchAction!, { query: search.value.trim() }));
              if (request !== fieldsGeneration || !options.isCurrent(target)) return;
              if (!candidates.length) {
                searchStatus.textContent = t("No matching games found.");
                return;
              }
              searchStatus.textContent = "";
              const selected = await pickOne("details", candidates.map((candidate) => ({
                id: candidate.id,
                title: candidate.title,
                thumbnailUrl: candidate.thumbnail,
                value: candidate.value,
              })));
              if (!selected || request !== fieldsGeneration || !options.isCurrent(target)) return;
              const candidate = selected.value;
              await Host.AddGameData(target.id, {
                plugins: { [field.plugin_id]: { fields: { [field.key]: candidate } } },
              });
              if (field.selectAction) {
                await Host.RunPluginAction(field.selectAction, { game_id: target.id });
              }
              if (request === fieldsGeneration && fieldsVersion === fieldsGeneration && options.isCurrent(target)) await renderPluginFields(target);
            } catch (error) { if (request === fieldsGeneration) searchStatus.textContent = options.error(error); }
            finally { if (request === fieldsGeneration) searchButton.disabled = false; }
          });
          search.addEventListener("keydown", (event) => {
            if (event.key === "Enter") {
              event.preventDefault();
              searchButton.click();
            }
          });
          searchDetails.append(search, searchButton, searchStatus);
          wrapper.append(summary, searchDetails);
        } else {
          const input = field.type === "long_text" ? document.createElement("textarea")
            : field.type === "select" ? document.createElement("select")
              : document.createElement("input");
          if (input instanceof HTMLInputElement) input.type = field.type === "number" ? "number" : field.type === "date" ? "date" : field.type === "url" ? "url" : "text";
          if (input instanceof HTMLSelectElement) {
            for (const option of field.options ?? []) input.add(new Option(pluginText(field, option.label), option.value));
          }
          input.value = typeof field.value === "string" || typeof field.value === "number" ? String(field.value) : "";
          const fieldsVersion = fieldsGeneration;
          input.addEventListener("change", async () => {
            try {
              await Host.AddGameData(target.id, {
                plugins: { [field.plugin_id]: { fields: { [field.key]: input.value } } },
              });
            }
            catch (error) {
              if (fieldsVersion === fieldsGeneration && options.isCurrent(target)) pluginStatus.textContent = options.error(error);
            }
          });
          if (field.type === "path" && input instanceof HTMLInputElement) {
            const pathRow = document.createElement("div");
            pathRow.className = "plugin-path-field";
            const browse = document.createElement("button");
            browse.type = "button";
            browse.className = "ghost-button";
            browse.textContent = t("Browse…");
            browse.addEventListener("click", async () => {
              try {
                const path = await Host.PickGameExecutable();
                if (!path || fieldsVersion !== fieldsGeneration || !options.isCurrent(target)) return;
                input.value = path;
                input.dispatchEvent(new Event("change", { bubbles: true }));
              } catch (error) {
                if (fieldsVersion === fieldsGeneration && options.isCurrent(target)) pluginStatus.textContent = options.error(error);
              }
            });
            pathRow.append(input, browse);
            wrapper.append(pathRow);
          } else {
            wrapper.append(input);
          }
        }
        if (field.description) { const note = document.createElement("small"); note.textContent = pluginText(field, field.description); wrapper.append(note); }
        destination.append(wrapper);
      }
      pluginRoot.closest<HTMLElement>(".plugin-game-properties")!.hidden = !fields.some((field) => !field.tab || field.tab === "general");
      for (const [tab, container] of Object.entries(pluginContainers)) {
        if (tab !== "general") container.hidden = !fields.some((field) => (field.tab || "general") === tab);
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
      const rawMessage = String(error ?? "");
      const notFound = rawMessage.toLowerCase().includes("game not found in metadata provider");
      const message = notFound ? t("No matching game was found in the selected providers.") : options.error(error);
      if (generation === gameGeneration && options.isCurrent(target)) status.textContent = message;
      if (notFound) options.toast(message);
      else options.recordGameError(target.name, t("Metadata"), message);
    }).finally(() => {
      if (generation === gameGeneration) {
        options.setBusy(false);
        metadataFetch.disabled = false;
      }
    });
  });

  return { render };
}

function pluginText(field: { translations?: Record<string, Record<string, string | undefined> | null | undefined> | null }, text: string): string {
  return field.translations?.[language]?.[text] ?? text;
}
