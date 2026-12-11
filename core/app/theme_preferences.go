package app

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"

	"github.com/playnux/core/database"
)

// A theme frontend keeps its own small preferences (controller glyphs, visible
// hints, trailers). The sandbox has no same-origin storage, so it asks the host
// to persist them; the Core keeps one JSON object per theme id.

const (
	// settingThemePreferencesPrefix is the settings key for one theme.
	settingThemePreferencesPrefix = "ui.theme_preferences."
	// maxThemePreferencesBytes bounds what a theme can store. Values are
	// presentation choices, never data sets.
	maxThemePreferencesBytes = 16 * 1024
	// maxThemePreferencesKeys bounds the number of top-level keys.
	maxThemePreferencesKeys = 64
)

// normalizeThemeID accepts "steam-theme" or "theme-steam-theme" and rejects
// anything that is not a package id.
func normalizeThemeID(raw string) (string, error) {
	id := strings.TrimPrefix(strings.TrimSpace(raw), ThemePluginPrefix)
	if !catalogIDPattern.MatchString(id) {
		return "", fmt.Errorf("invalid theme id %q", raw)
	}
	return id, nil
}

// ThemePreferences returns the stored values for one theme. A theme that never
// saved anything answers with an empty object, not an error.
func (c *App) ThemePreferences(ctx context.Context, themeID string) (map[string]any, error) {
	id, err := normalizeThemeID(themeID)
	if err != nil {
		return nil, err
	}
	values := map[string]any{}
	raw, err := c.db.GetSetting(ctx, settingThemePreferencesPrefix+id)
	if errors.Is(err, database.ErrSettingNotFound) {
		return values, nil
	}
	if err != nil {
		return nil, err
	}
	if err := json.Unmarshal([]byte(raw), &values); err != nil {
		// A corrupted value must not break the theme: the theme starts over.
		return map[string]any{}, nil
	}
	return values, nil
}

// SaveThemePreferences replaces the stored values for one theme.
func (c *App) SaveThemePreferences(ctx context.Context, themeID string, values map[string]any) error {
	id, err := normalizeThemeID(themeID)
	if err != nil {
		return err
	}
	if len(values) > maxThemePreferencesKeys {
		return fmt.Errorf("a theme may store at most %d preferences", maxThemePreferencesKeys)
	}
	// Only installed theme packages can own preferences. The builtin theme has
	// no frontend, so it never reaches this path.
	if _, ok := installedTheme(id); !ok {
		return fmt.Errorf("theme %q is not installed", id)
	}
	payload, err := json.Marshal(values)
	if err != nil {
		return fmt.Errorf("encode theme preferences: %w", err)
	}
	if len(payload) > maxThemePreferencesBytes {
		return fmt.Errorf("theme preferences exceed %d bytes", maxThemePreferencesBytes)
	}
	return c.db.SetSetting(ctx, settingThemePreferencesPrefix+id, string(payload))
}

// DeleteThemePreferences drops the stored values of a removed theme.
func (c *App) DeleteThemePreferences(ctx context.Context, themeID string) error {
	id, err := normalizeThemeID(themeID)
	if err != nil {
		return err
	}
	return c.db.SetSetting(ctx, settingThemePreferencesPrefix+id, "{}")
}
