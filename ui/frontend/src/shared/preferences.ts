import type { Preferences } from "../../bindings/github.com/playnux/core/api/system/models.js";
import { DEFAULT_UI_SETTINGS, type UISettingsLike } from "../theme/appearance";

/** uiFromPreferences adapts the grouped Core preferences to the UI shape. */
export function uiFromPreferences(preferences: Preferences | null | undefined): UISettingsLike {
  const appearance = preferences?.appearance;
  return {
    language: preferences?.general?.language ?? "",
    theme: appearance?.theme || DEFAULT_UI_SETTINGS.theme,
    big_picture_theme: appearance?.big_picture_theme ?? DEFAULT_UI_SETTINGS.big_picture_theme,
    view_mode: appearance?.view_mode || DEFAULT_UI_SETTINGS.view_mode,
    font_scale: appearance?.font_scale || DEFAULT_UI_SETTINGS.font_scale,
    gpu_acceleration: appearance?.gpu_acceleration ?? DEFAULT_UI_SETTINGS.gpu_acceleration,
    transitions: appearance?.transitions ?? DEFAULT_UI_SETTINGS.transitions,
    background_trailer: appearance?.background_trailer ?? DEFAULT_UI_SETTINGS.background_trailer,
    big_picture_trailer: appearance?.big_picture_trailer ?? DEFAULT_UI_SETTINGS.big_picture_trailer,
  };
}
