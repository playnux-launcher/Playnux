/** Converts the host GameData contract into the theme bridge shape. */
import type { GameData, GameDataUpdate } from "../../bindings/github.com/playnux/core/plugins/api/models";
import type { ThemeGameData, ThemeGameDataUpdate } from "./runtime/bridge";

function objectOf(value: unknown): Record<string, unknown> {
  return value && typeof value === "object" && !Array.isArray(value)
    ? value as Record<string, unknown>
    : {};
}

export function toThemeGameData(data: GameData | null | undefined): ThemeGameData {
  const plugins = Object.fromEntries(
    Object.entries(data?.plugins ?? {})
      .filter((entry): entry is [string, NonNullable<typeof entry[1]>] => entry[1] != null)
      .map(([id, plugin]) => [id, {
        name: plugin.name,
        definition: plugin.definition ?? undefined,
        fields: Object.fromEntries(Object.entries(plugin.fields ?? {}).filter(([, value]) => value != null)),
        checkedAt: plugin.checkedAt ?? undefined,
        expiresAt: plugin.expiresAt ?? undefined,
      }]),
  );
  return { game: data?.game ?? {}, plugins };
}

export function toGameDataUpdate(update: ThemeGameDataUpdate): GameDataUpdate {
  const payload: GameDataUpdate = {};
  if (update.fields && typeof update.fields === "object") payload.fields = update.fields;
  if (update.expiresAt !== undefined) payload.expiresAt = update.expiresAt;
  if (update.game && typeof update.game === "object") payload.game = update.game;
  if (update.plugins && typeof update.plugins === "object") {
    payload.plugins = Object.fromEntries(
      Object.entries(update.plugins).map(([id, group]) => {
        const clean = objectOf(group);
        const result: Record<string, unknown> = {};
        if (clean.fields && typeof clean.fields === "object") result.fields = clean.fields;
        if (clean.expiresAt !== undefined) result.expiresAt = clean.expiresAt;
        return [id, result];
      }),
    );
  }
  return payload;
}
