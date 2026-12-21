// Package settings owns persisted user preferences. It does not know about the
// windowing system; the application supplies theme availability checks.
package settings

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strconv"
	"strings"

	"github.com/playnux/core/database"
)

type Store interface {
	GetSetting(context.Context, string) (string, error)
	SetSetting(context.Context, string, string) error
}

const (
	keyLanguage          = "ui.language"
	keyTheme             = "ui.theme"
	keyBigPictureTheme   = "ui.big_picture_theme"
	keyView              = "ui.view_mode"
	keyGPU               = "ui.gpu_acceleration"
	keyTransitions       = "ui.transitions"
	keyFontSize          = "ui.font_size"
	keyBackgroundTrailer = "ui.background_trailer"
	keyBigPictureTrailer = "ui.big_picture_trailer"
	keyOnboarding        = "ui.onboarding_completed"
)

type UI struct {
	Language          string `json:"language"`
	Theme             string `json:"theme"`
	BigPictureTheme   string `json:"big_picture_theme"`
	ViewMode          string `json:"view_mode"`
	FontScale         int    `json:"font_scale"`
	GPUAcceleration   bool   `json:"gpu_acceleration"`
	Transitions       bool   `json:"transitions"`
	BackgroundTrailer bool   `json:"background_trailer"`
	BigPictureTrailer bool   `json:"big_picture_trailer"`
}

type Service struct{ store Store }

func New(store Store) *Service { return &Service{store: store} }

func DefaultUI() UI {
	return UI{Theme: "theme-playnite-dark", ViewMode: "details", FontScale: 100,
		GPUAcceleration: true, Transitions: true, BackgroundTrailer: true, BigPictureTrailer: true}
}

func (s *Service) UI(ctx context.Context, themeAvailable, bigPictureThemeAvailable func(string) bool) (UI, error) {
	settings := DefaultUI()
	read := func(key string, apply func(string)) error {
		raw, err := s.store.GetSetting(ctx, key)
		if err == nil {
			apply(raw)
			return nil
		}
		if errors.Is(err, database.ErrSettingNotFound) {
			return nil
		}
		return err
	}
	if err := read(keyLanguage, func(v string) { settings.Language = normalizeLanguage(v) }); err != nil {
		return settings, err
	}
	if err := read(keyTheme, func(v string) { settings.Theme = v }); err != nil {
		return settings, err
	}
	if err := read(keyBigPictureTheme, func(v string) { settings.BigPictureTheme = normalizeBigPictureTheme(v) }); err != nil {
		return settings, err
	}
	if err := read(keyView, func(v string) { settings.ViewMode = v }); err != nil {
		return settings, err
	}
	if err := read(keyFontSize, func(v string) { settings.FontScale = parseFontScale(v) }); err != nil {
		return settings, err
	}
	if err := read(keyGPU, func(v string) { _ = json.Unmarshal([]byte(v), &settings.GPUAcceleration) }); err != nil {
		return settings, err
	}
	if err := read(keyTransitions, func(v string) { _ = json.Unmarshal([]byte(v), &settings.Transitions) }); err != nil {
		return settings, err
	}
	if err := read(keyBackgroundTrailer, func(v string) { _ = json.Unmarshal([]byte(v), &settings.BackgroundTrailer) }); err != nil {
		return settings, err
	}
	if err := read(keyBigPictureTrailer, func(v string) { _ = json.Unmarshal([]byte(v), &settings.BigPictureTrailer) }); err != nil {
		return settings, err
	}
	settings = NormalizeUI(settings)
	if themeAvailable != nil && !themeAvailable(settings.Theme) {
		settings.Theme = "theme-playnite-dark"
	}
	if bigPictureThemeAvailable != nil && !bigPictureThemeAvailable(settings.BigPictureTheme) {
		settings.BigPictureTheme = ""
	}
	return settings, nil
}

func (s *Service) ValidateUI(settings UI, themeAvailable, bigPictureThemeAvailable func(string) bool) (UI, error) {
	settings = NormalizeUI(settings)
	if themeAvailable != nil && !themeAvailable(settings.Theme) {
		return UI{}, fmt.Errorf("theme %q is not installed", settings.Theme)
	}
	if bigPictureThemeAvailable != nil && !bigPictureThemeAvailable(settings.BigPictureTheme) {
		return UI{}, fmt.Errorf("theme %q cannot restyle Big Picture", settings.BigPictureTheme)
	}
	return settings, nil
}

func (s *Service) SaveUI(ctx context.Context, settings UI, themeAvailable, bigPictureThemeAvailable func(string) bool) error {
	var err error
	settings, err = s.ValidateUI(settings, themeAvailable, bigPictureThemeAvailable)
	if err != nil {
		return err
	}
	values := map[string]string{keyTheme: settings.Theme, keyBigPictureTheme: settings.BigPictureTheme, keyView: settings.ViewMode,
		keyFontSize: strconv.Itoa(settings.FontScale), keyGPU: marshalBool(settings.GPUAcceleration),
		keyTransitions: marshalBool(settings.Transitions), keyBackgroundTrailer: marshalBool(settings.BackgroundTrailer),
		keyBigPictureTrailer: marshalBool(settings.BigPictureTrailer)}
	for key, value := range values {
		if err := s.store.SetSetting(ctx, key, value); err != nil {
			return err
		}
	}
	return nil
}

func (s *Service) SetLanguage(ctx context.Context, language string) error {
	return s.store.SetSetting(ctx, keyLanguage, normalizeLanguage(language))
}

func (s *Service) OnboardingCompleted(ctx context.Context) (bool, error) {
	raw, err := s.store.GetSetting(ctx, keyOnboarding)
	if errors.Is(err, database.ErrSettingNotFound) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	return strings.TrimSpace(raw) == "true", nil
}

func (s *Service) SetOnboardingCompleted(ctx context.Context, completed bool) error {
	value := "false"
	if completed {
		value = "true"
	}
	return s.store.SetSetting(ctx, keyOnboarding, value)
}

func NormalizeUI(settings UI) UI {
	theme := strings.TrimSpace(settings.Theme)
	if theme == "" {
		theme = "theme-playnite-dark"
	}
	view := strings.TrimSpace(settings.ViewMode)
	if view != "grid" && view != "details" {
		view = "details"
	}
	scale := settings.FontScale
	if scale == 0 {
		scale = 100
	}
	scale = min(160, max(80, scale))
	return UI{Language: normalizeLanguage(settings.Language), Theme: theme, BigPictureTheme: normalizeBigPictureTheme(settings.BigPictureTheme),
		ViewMode: view, FontScale: scale, GPUAcceleration: settings.GPUAcceleration, Transitions: settings.Transitions,
		BackgroundTrailer: settings.BackgroundTrailer, BigPictureTrailer: settings.BigPictureTrailer}
}

func normalizeBigPictureTheme(raw string) string {
	theme := strings.TrimSpace(raw)
	if theme == "" {
		return ""
	}
	if strings.HasPrefix(theme, "theme-") {
		return theme
	}
	return ""
}

func normalizeLanguage(raw string) string {
	switch strings.TrimSpace(raw) {
	case "pt-BR":
		return "pt-BR"
	case "en":
		return "en"
	default:
		return ""
	}
}

func parseFontScale(raw string) int {
	switch strings.TrimSpace(raw) {
	case "small":
		return 88
	case "large":
		return 112
	case "medium":
		return 100
	}
	scale, _ := strconv.Atoi(strings.TrimSpace(raw))
	return scale
}

func marshalBool(value bool) string { data, _ := json.Marshal(value); return string(data) }
