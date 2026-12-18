package settings

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"regexp"
	"strings"

	"github.com/playnux/core/database"
)

const (
	themePreferencesPrefix = "ui.theme_preferences."
	MaxThemePreferencesBytes = 16 * 1024
	MaxThemePreferencesKeys = 64
)

var themeIDPattern = regexp.MustCompile(`^[a-z0-9]+(?:-[a-z0-9]+)*$`)

func (s *Service) ThemePreferences(ctx context.Context, rawID string) (map[string]any, error) {
	id, err := normalizeThemeID(rawID)
	if err != nil {
		return nil, err
	}
	values := map[string]any{}
	raw, err := s.store.GetSetting(ctx, themePreferencesPrefix+id)
	if errors.Is(err, database.ErrSettingNotFound) {
		return values, nil
	}
	if err != nil {
		return nil, err
	}
	if err := json.Unmarshal([]byte(raw), &values); err != nil {
		return map[string]any{}, nil
	}
	return values, nil
}

func (s *Service) SaveThemePreferences(ctx context.Context, rawID string, values map[string]any, installed bool) error {
	id, err := normalizeThemeID(rawID)
	if err != nil {
		return err
	}
	if len(values) > MaxThemePreferencesKeys {
		return fmt.Errorf("a theme may store at most %d preferences", MaxThemePreferencesKeys)
	}
	if !installed {
		return fmt.Errorf("theme %q is not installed", id)
	}
	payload, err := json.Marshal(values)
	if err != nil {
		return fmt.Errorf("encode theme preferences: %w", err)
	}
	if len(payload) > MaxThemePreferencesBytes {
		return fmt.Errorf("theme preferences exceed %d bytes", MaxThemePreferencesBytes)
	}
	return s.store.SetSetting(ctx, themePreferencesPrefix+id, string(payload))
}

func (s *Service) DeleteThemePreferences(ctx context.Context, rawID string) error {
	id, err := normalizeThemeID(rawID)
	if err != nil {
		return err
	}
	return s.store.SetSetting(ctx, themePreferencesPrefix+id, "{}")
}

func normalizeThemeID(raw string) (string, error) {
	id := strings.TrimPrefix(strings.TrimSpace(raw), "theme-")
	if !themeIDPattern.MatchString(id) {
		return "", fmt.Errorf("invalid theme id %q", raw)
	}
	return id, nil
}
