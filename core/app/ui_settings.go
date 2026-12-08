package app

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strconv"
	"strings"

	"github.com/playnux/core/database"
)

const (
	settingUILanguage          = "ui.language"
	settingUITheme             = "ui.theme"
	settingUIBigPictureTheme   = "ui.big_picture_theme"
	settingUIView              = "ui.view_mode"
	settingUIGPU               = "ui.gpu_acceleration"
	settingUITransitions       = "ui.transitions"
	settingUIFontSize          = "ui.font_size"
	settingUIBackgroundTrailer = "ui.background_trailer"
	settingUIBigPictureTrailer = "ui.big_picture_trailer"
	settingUIOnboarding        = "ui.onboarding_completed"
)

// UISettings holds appearance and performance preferences. The frontend applies
// theme and animation classes; the Core persists them in SQLite.
type UISettings struct {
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

// DefaultUISettings returns the visual defaults used when no preference exists.
func DefaultUISettings() UISettings {
	return UISettings{
		Theme:             ThemePlayniteDark,
		BigPictureTheme:   "",
		ViewMode:          "details",
		FontScale:         100,
		GPUAcceleration:   true,
		Transitions:       true,
		BackgroundTrailer: true,
		BigPictureTrailer: true,
	}
}

// UISettings reads the persisted appearance preferences.
func (c *App) UISettings(ctx context.Context) (UISettings, error) {
	settings := DefaultUISettings()
	if raw, err := c.db.GetSetting(ctx, settingUILanguage); err == nil {
		settings.Language = normalizeLanguage(raw)
	} else if !errors.Is(err, database.ErrSettingNotFound) {
		return settings, err
	}
	if raw, err := c.db.GetSetting(ctx, settingUITheme); err == nil {
		settings.Theme = raw
	} else if !errors.Is(err, database.ErrSettingNotFound) {
		return settings, err
	}
	if raw, err := c.db.GetSetting(ctx, settingUIBigPictureTheme); err == nil {
		settings.BigPictureTheme = NormalizeBigPictureTheme(raw)
	} else if !errors.Is(err, database.ErrSettingNotFound) {
		return settings, err
	}
	if raw, err := c.db.GetSetting(ctx, settingUIView); err == nil {
		settings.ViewMode = raw
	} else if !errors.Is(err, database.ErrSettingNotFound) {
		return settings, err
	}
	if raw, err := c.db.GetSetting(ctx, settingUIFontSize); err == nil {
		settings.FontScale = parseFontScale(raw)
	} else if !errors.Is(err, database.ErrSettingNotFound) {
		return settings, err
	}
	if raw, err := c.db.GetSetting(ctx, settingUIGPU); err == nil {
		_ = json.Unmarshal([]byte(raw), &settings.GPUAcceleration)
	} else if !errors.Is(err, database.ErrSettingNotFound) {
		return settings, err
	}
	if raw, err := c.db.GetSetting(ctx, settingUITransitions); err == nil {
		_ = json.Unmarshal([]byte(raw), &settings.Transitions)
	} else if !errors.Is(err, database.ErrSettingNotFound) {
		return settings, err
	}
	if raw, err := c.db.GetSetting(ctx, settingUIBackgroundTrailer); err == nil {
		_ = json.Unmarshal([]byte(raw), &settings.BackgroundTrailer)
	} else if !errors.Is(err, database.ErrSettingNotFound) {
		return settings, err
	}
	if raw, err := c.db.GetSetting(ctx, settingUIBigPictureTrailer); err == nil {
		_ = json.Unmarshal([]byte(raw), &settings.BigPictureTrailer)
	} else if !errors.Is(err, database.ErrSettingNotFound) {
		return settings, err
	}
	settings = NormalizeUISettings(settings)
	// A theme removed from the Store falls back to the builtin theme instead of
	// leaving the window unstyled.
	if !c.themeAvailable(settings.Theme) {
		settings.Theme = ThemePlayniteDark
	}
	if !c.bigPictureThemeAvailable(settings.BigPictureTheme) {
		settings.BigPictureTheme = ""
	}
	return settings, nil
}

// SaveUISettings validates and persists all appearance preferences.
func (c *App) SaveUISettings(ctx context.Context, settings UISettings) error {
	settings = NormalizeUISettings(settings)
	if !c.themeAvailable(settings.Theme) {
		return fmt.Errorf("theme %q is not installed", settings.Theme)
	}
	if !c.bigPictureThemeAvailable(settings.BigPictureTheme) {
		return fmt.Errorf("theme %q cannot restyle Big Picture", settings.BigPictureTheme)
	}
	gpu, err := json.Marshal(settings.GPUAcceleration)
	if err != nil {
		return err
	}
	transitions, err := json.Marshal(settings.Transitions)
	if err != nil {
		return err
	}
	bgTrailer, err := json.Marshal(settings.BackgroundTrailer)
	if err != nil {
		return err
	}
	bpTrailer, err := json.Marshal(settings.BigPictureTrailer)
	if err != nil {
		return err
	}
	values := map[string]string{
		settingUITheme:             settings.Theme,
		settingUIBigPictureTheme:   settings.BigPictureTheme,
		settingUIView:              settings.ViewMode,
		settingUIFontSize:          strconv.Itoa(settings.FontScale),
		settingUIGPU:               string(gpu),
		settingUITransitions:       string(transitions),
		settingUIBackgroundTrailer: string(bgTrailer),
		settingUIBigPictureTrailer: string(bpTrailer),
	}
	for key, value := range values {
		if err := c.db.SetSetting(ctx, key, value); err != nil {
			return err
		}
	}
	return nil
}

// SetLanguage persists the interface language chosen by the user. The frontend
// also stores it locally for the initial render, but SQLite is the source of
// truth so the choice survives a WebView origin change between launches.
func (c *App) SetLanguage(ctx context.Context, language string) error {
	return c.db.SetSetting(ctx, settingUILanguage, normalizeLanguage(language))
}

// OnboardingCompleted reports whether the welcome tour has already been seen.
func (c *App) OnboardingCompleted(ctx context.Context) (bool, error) {
	raw, err := c.db.GetSetting(ctx, settingUIOnboarding)
	if errors.Is(err, database.ErrSettingNotFound) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	return strings.TrimSpace(raw) == "true", nil
}

// CompleteOnboarding marks the tour as seen. Reopening it from Settings does not
// clear this mark.
func (c *App) CompleteOnboarding(ctx context.Context) error {
	return c.db.SetSetting(ctx, settingUIOnboarding, "true")
}

// NormalizeUISettings clamps unknown themes or view modes to safe defaults.
func NormalizeUISettings(settings UISettings) UISettings {
	theme := NormalizeThemeValue(settings.Theme)
	view := strings.TrimSpace(settings.ViewMode)
	if view != "grid" && view != "details" {
		view = "details"
	}
	scale := settings.FontScale
	if scale == 0 {
		scale = 100
	}
	scale = min(160, max(80, scale))
	return UISettings{
		Language:          normalizeLanguage(settings.Language),
		Theme:             theme,
		BigPictureTheme:   NormalizeBigPictureTheme(settings.BigPictureTheme),
		ViewMode:          view,
		FontScale:         scale,
		GPUAcceleration:   settings.GPUAcceleration,
		Transitions:       settings.Transitions,
		BackgroundTrailer: settings.BackgroundTrailer,
		BigPictureTrailer: settings.BigPictureTrailer,
	}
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
	default:
		scale, _ := strconv.Atoi(strings.TrimSpace(raw))
		return scale
	}
}


