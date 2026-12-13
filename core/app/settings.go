package app

import (
	"context"
	"fmt"
	"github.com/playnux/core/api/system"
	coreSettings "github.com/playnux/core/settings"
	"strings"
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

// UISettings is the stable data shape returned through the system UI API.
type UISettings = system.UISettings

func DefaultUISettings() UISettings { return coreSettings.DefaultUI() }

func (c *App) UISettings(ctx context.Context) (UISettings, error) {
	return c.settingsService.UI(ctx, c.themeAvailable, c.bigPictureThemeAvailable)
}

func (c *App) SaveUISettings(ctx context.Context, value UISettings) error {
	value = NormalizeUISettings(value)
	return c.settingsService.SaveUI(ctx, value, c.themeAvailable, c.bigPictureThemeAvailable)
}

func (c *App) SetLanguage(ctx context.Context, language string) error {
	return c.settingsService.SetLanguage(ctx, language)
}

func (c *App) OnboardingCompleted(ctx context.Context) (bool, error) {
	return c.settingsService.OnboardingCompleted(ctx)
}

func (c *App) CompleteOnboarding(ctx context.Context) error {
	return c.settingsService.CompleteOnboarding(ctx)
}

func NormalizeUISettings(value UISettings) UISettings {
	value = coreSettings.NormalizeUI(value)
	value.Theme = NormalizeThemeValue(value.Theme)
	value.BigPictureTheme = NormalizeBigPictureTheme(value.BigPictureTheme)
	return value
}

const (
	settingThemePreferencesPrefix = "ui.theme_preferences."
	maxThemePreferencesBytes      = coreSettings.MaxThemePreferencesBytes
	maxThemePreferencesKeys       = coreSettings.MaxThemePreferencesKeys
)

func (c *App) ThemePreferences(ctx context.Context, themeID string) (map[string]any, error) {
	return c.settingsService.ThemePreferences(ctx, themeID)
}

func (c *App) SaveThemePreferences(ctx context.Context, themeID string, values map[string]any) error {
	id := strings.TrimPrefix(strings.TrimSpace(themeID), ThemePluginPrefix)
	if _, ok := ThemePluginID(ThemePluginPrefix + id); !ok {
		return fmt.Errorf("invalid theme id %q", themeID)
	}
	_, installed := installedTheme(id)
	return c.settingsService.SaveThemePreferences(ctx, themeID, values, installed)
}

func (c *App) DeleteThemePreferences(ctx context.Context, themeID string) error {
	return c.settingsService.DeleteThemePreferences(ctx, themeID)
}
