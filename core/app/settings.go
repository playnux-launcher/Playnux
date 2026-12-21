package app

import (
	coreSettings "github.com/playnux/core/settings"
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

// UISettings is the internal appearance shape stored by the settings service.
type UISettings = coreSettings.UI

func DefaultUISettings() UISettings { return coreSettings.DefaultUI() }

func NormalizeUISettings(value UISettings) UISettings {
	value = coreSettings.NormalizeUI(value)
	value.Theme = NormalizeThemeValue(value.Theme)
	value.BigPictureTheme = NormalizeBigPictureTheme(value.BigPictureTheme)
	return value
}

const (
	maxThemePreferencesBytes = coreSettings.MaxThemePreferencesBytes
	maxThemePreferencesKeys  = coreSettings.MaxThemePreferencesKeys
)
