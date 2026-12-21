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
	themePreferencesPrefix   = "ui.theme_preferences."
	MaxThemePreferencesBytes = 16 * 1024
	MaxThemePreferencesKeys  = 64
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

func (s *Service) ValidateThemePreferences(rawID string, values map[string]any, installed bool) error {
	_, _, err := validateThemePreferences(rawID, values, installed)
	return err
}

func validateThemePreferences(rawID string, values map[string]any, installed bool) (string, []byte, error) {
	id, err := normalizeThemeID(rawID)
	if err != nil {
		return "", nil, err
	}
	if len(values) > MaxThemePreferencesKeys {
		return "", nil, fmt.Errorf("a theme may store at most %d preferences", MaxThemePreferencesKeys)
	}
	if !installed {
		return "", nil, fmt.Errorf("theme %q is not installed", id)
	}
	payload, err := json.Marshal(values)
	if err != nil {
		return "", nil, fmt.Errorf("encode theme preferences: %w", err)
	}
	if len(payload) > MaxThemePreferencesBytes {
		return "", nil, fmt.Errorf("theme preferences exceed %d bytes", MaxThemePreferencesBytes)
	}
	return id, payload, nil
}

func (s *Service) SaveThemePreferences(ctx context.Context, rawID string, values map[string]any, installed bool) error {
	id, payload, err := validateThemePreferences(rawID, values, installed)
	if err != nil {
		return err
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
