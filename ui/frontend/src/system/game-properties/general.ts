import * as Host from "../../../bindings/github.com/playnux/ui/host/host.js";
import type { Game } from "../../../bindings/github.com/playnux/core/game/models.js";
import { t } from "../../i18n";
import { byId } from "../../components/ui";
import { gameFromData } from "../../shared/game-data";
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

/** Owns editable standard metadata; Game remains with the coordinator. */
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
  let gameGeneration = 0;
  let initialPlaytimeValue = "";
  let initialLastPlayedValue = "";

  function scoreValue(field: HTMLInputElement): number | null {
    if (!field.value.trim()) return null;
    const value = Number(field.value);
    return Number.isFinite(value) ? value : null;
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
  }

  form.addEventListener("submit", (event) => {
    event.preventDefault();
    const target = options.getGame();
    if (!target || options.isBusy()) return;
    const generation = gameGeneration;
    options.setBusy(true);
    status.textContent = t("Saving…");
    const changes: Record<string, unknown> = {
      name: name.value, description: description.value, release_date: release.value || null, version: version.value,
      genres: lines(genres.value), developers: lines(developers.value), publishers: lines(publishers.value),
      platforms: lines(platforms.value), tags: lines(tags.value), categories: lines(categories.value), features: lines(features.value),
      critic_score: scoreValue(critic), community_score: scoreValue(community), user_score: scoreValue(userScore), trailer_url: trailer.value,
    };
    if (playtime.value !== initialPlaytimeValue) {
      changes.playtime = Math.round(Math.max(0, Number(playtime.value) || 0) * 3600);
    }
    if (lastPlayed.value !== initialLastPlayedValue) {
      const parsed = lastPlayed.value ? new Date(lastPlayed.value) : null;
      changes.last_activity = parsed && !Number.isNaN(parsed.getTime()) ? parsed.toISOString() : null;
    }
    void Host.AddGameData(target.id, { game: changes }).then((data) => {
      const updated = gameFromData(data, target);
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
    const mode = metadataMode.value;
    options.setBusy(true);
    metadataFetch.disabled = true;
    status.textContent = t("Fetching metadata…");
    void (async () => {
      // Metadata providers search using the persisted game name. Commit the
      // edited name first so this action searches for the value on screen.
      const draftName = name.value.trim();
      if (draftName && draftName !== target.name) {
        const saved = await Host.AddGameData(target.id, { game: { name: draftName } });
        // Keep the dialog's game snapshot stable until the metadata request
        // completes; onGameUpdated can rerender this controller.
        gameFromData(saved, target);
      }
      const preferences = await Host.GetPreferences("");
      const updated = await Host.SyncGameMetadata(target.id, {
        automatic: preferences.metadata?.automatic ?? true,
        sources: preferences.metadata?.sources ?? [],
        mode,
      });
      if (generation !== gameGeneration || !options.isCurrent(target) || !updated) return;
      options.setBusy(false);
      metadataFetch.disabled = false;
      options.onGameUpdated(updated);
      render();
      status.textContent = t("Metadata updated from providers.");
    })().catch((error) => {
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
