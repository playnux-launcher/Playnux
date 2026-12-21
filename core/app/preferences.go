package app

import (
	"context"
	"strings"

	"github.com/playnux/core/api/system"
	coreSettings "github.com/playnux/core/settings"
)

// GetPreferences returns the stored user configuration grouped by concern. The
// theme values are included only when a theme ID is requested.
func (c *App) GetPreferences(ctx context.Context, themeID string) (system.Preferences, error) {
	c.preferencesMu.RLock()
	defer c.preferencesMu.RUnlock()
	return c.getPreferences(ctx, themeID)
}

func (c *App) getPreferences(ctx context.Context, themeID string) (system.Preferences, error) {
	ui, err := c.settingsService.UI(ctx, c.themeAvailable, c.bigPictureThemeAvailable)
	if err != nil {
		return system.Preferences{}, err
	}
	library := c.libraryService.Settings()
	policy, err := c.MetadataPolicy(ctx)
	if err != nil {
		return system.Preferences{}, err
	}
	onboarding, err := c.settingsService.OnboardingCompleted(ctx)
	if err != nil {
		return system.Preferences{}, err
	}
	preferences := system.Preferences{
		General: system.GeneralPreferences{Language: ui.Language},
		Appearance: system.AppearancePreferences{
			Theme:             ui.Theme,
			BigPictureTheme:   ui.BigPictureTheme,
			ViewMode:          ui.ViewMode,
			FontScale:         ui.FontScale,
			GPUAcceleration:   ui.GPUAcceleration,
			Transitions:       ui.Transitions,
			BackgroundTrailer: ui.BackgroundTrailer,
			BigPictureTrailer: ui.BigPictureTrailer,
		},
		Library:    system.LibraryPreferences{Unify: library.Unify, Priority: library.Priority},
		Metadata:   policy,
		Onboarding: system.OnboardingPreferences{Completed: onboarding},
	}
	if id := strings.TrimSpace(themeID); id != "" {
		values, err := c.settingsService.ThemePreferences(ctx, id)
		if err != nil {
			return system.Preferences{}, err
		}
		preferences.Theme = &system.ThemePreferences{ID: id, Values: values}
	}
	return preferences, nil
}

// AddPreferences validates every requested group before writing and preserves
// the groups and fields omitted from the patch. Concurrent patches are
// serialized so each read-modify-write keeps the keys written by the others.
func (c *App) AddPreferences(ctx context.Context, patch system.PreferencesPatch) (system.Preferences, error) {
	c.preferencesMu.Lock()
	defer c.preferencesMu.Unlock()
	language := ""
	hasLanguage := false
	var appearance coreSettings.UI
	hasAppearance := false
	libraryUnify := false
	var libraryPriority []string
	hasLibrary := false
	var policy MetadataPolicy
	hasMetadata := false
	onboarding := false
	hasOnboarding := false
	var themeValues map[string]any
	themeID := ""
	themeInstalled := false
	hasTheme := false

	if patch.General != nil && patch.General.Language != nil {
		language = *patch.General.Language
		hasLanguage = true
	}
	if patch.Appearance != nil {
		current, err := c.settingsService.UI(ctx, c.themeAvailable, c.bigPictureThemeAvailable)
		if err != nil {
			return system.Preferences{}, err
		}
		p := patch.Appearance
		if p.Theme != nil {
			current.Theme = *p.Theme
		}
		if p.BigPictureTheme != nil {
			current.BigPictureTheme = *p.BigPictureTheme
		}
		if p.ViewMode != nil {
			current.ViewMode = *p.ViewMode
		}
		if p.FontScale != nil {
			current.FontScale = *p.FontScale
		}
		if p.GPUAcceleration != nil {
			current.GPUAcceleration = *p.GPUAcceleration
		}
		if p.Transitions != nil {
			current.Transitions = *p.Transitions
		}
		if p.BackgroundTrailer != nil {
			current.BackgroundTrailer = *p.BackgroundTrailer
		}
		if p.BigPictureTrailer != nil {
			current.BigPictureTrailer = *p.BigPictureTrailer
		}
		current = NormalizeUISettings(current)
		validated, err := c.settingsService.ValidateUI(current, c.themeAvailable, c.bigPictureThemeAvailable)
		if err != nil {
			return system.Preferences{}, err
		}
		appearance = validated
		hasAppearance = true
	}
	if patch.Library != nil {
		current := c.libraryService.Settings()
		libraryUnify = current.Unify
		libraryPriority = append([]string(nil), current.Priority...)
		if patch.Library.Unify != nil {
			libraryUnify = *patch.Library.Unify
		}
		if patch.Library.Priority != nil {
			libraryPriority = append([]string(nil), (*patch.Library.Priority)...)
		}
		hasLibrary = true
	}
	if patch.Metadata != nil {
		current, err := c.MetadataPolicy(ctx)
		if err != nil {
			return system.Preferences{}, err
		}
		if patch.Metadata.Automatic != nil {
			current.Automatic = *patch.Metadata.Automatic
		}
		if patch.Metadata.Sources != nil {
			current.Sources = append([]string(nil), (*patch.Metadata.Sources)...)
		}
		if patch.Metadata.Mode != nil {
			current.Mode = *patch.Metadata.Mode
		}
		if err := c.validateMetadataPolicy(current); err != nil {
			return system.Preferences{}, err
		}
		policy = current
		hasMetadata = true
	}
	if patch.Onboarding != nil && patch.Onboarding.Completed != nil {
		onboarding = *patch.Onboarding.Completed
		hasOnboarding = true
	}
	if patch.Theme != nil {
		themeID = patch.Theme.ID
		current, err := c.settingsService.ThemePreferences(ctx, themeID)
		if err != nil {
			return system.Preferences{}, err
		}
		merged := make(map[string]any, len(current)+len(patch.Theme.Values))
		for key, value := range current {
			merged[key] = value
		}
		for key, value := range patch.Theme.Values {
			if value == nil {
				delete(merged, key)
			} else {
				merged[key] = value
			}
		}
		id := strings.TrimPrefix(strings.TrimSpace(themeID), ThemePluginPrefix)
		_, themeInstalled = installedTheme(id)
		if err := c.settingsService.ValidateThemePreferences(themeID, merged, themeInstalled); err != nil {
			return system.Preferences{}, err
		}
		themeValues = merged
		hasTheme = true
	}

	if hasLanguage {
		if err := c.settingsService.SetLanguage(ctx, language); err != nil {
			return system.Preferences{}, err
		}
	}
	if hasAppearance {
		if err := c.settingsService.SaveUI(ctx, appearance, c.themeAvailable, c.bigPictureThemeAvailable); err != nil {
			return system.Preferences{}, err
		}
	}
	if hasLibrary {
		if err := c.libraryService.SaveSettings(ctx, libraryUnify, libraryPriority); err != nil {
			return system.Preferences{}, err
		}
	}
	if hasMetadata {
		if err := c.saveMetadataPolicy(ctx, policy); err != nil {
			return system.Preferences{}, err
		}
	}
	if hasOnboarding {
		if err := c.settingsService.SetOnboardingCompleted(ctx, onboarding); err != nil {
			return system.Preferences{}, err
		}
	}
	if hasTheme {
		if err := c.settingsService.SaveThemePreferences(ctx, themeID, themeValues, themeInstalled); err != nil {
			return system.Preferences{}, err
		}
	}

	responseTheme := ""
	if hasTheme {
		responseTheme = themeID
	}
	return c.getPreferences(ctx, responseTheme)
}
