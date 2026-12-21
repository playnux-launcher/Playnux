package app

import (
	"context"
	"github.com/playnux/core/api/system"
	"net/http"

	corePluginPage "github.com/playnux/core/api/pluginpage"
	coreThemes "github.com/playnux/core/api/theme"
	"github.com/playnux/core/plugins/api"
)

func (c *App) themeService() *coreThemes.Service {
	if c != nil && c.builtinThemeAssets != nil {
		return coreThemes.NewService(c.builtinThemeAssets)
	}
	return coreThemes.NewService()
}

// A theme is a package with plugin.json and frontend assets. The App keeps
// these DTOs and methods stable for Wails; package handling lives in api/theme.
const (
	ThemePlayniteDark = coreThemes.BuiltinThemeID
	ThemePluginPrefix = coreThemes.PluginThemePrefix
)

func NormalizeThemeValue(raw string) string      { return coreThemes.NormalizeThemeValue(raw) }
func ThemePluginID(theme string) (string, bool)  { return coreThemes.ThemePluginID(theme) }
func ValidateTheme(theme string) error           { return coreThemes.ValidateTheme(theme) }
func NormalizeBigPictureTheme(raw string) string { return coreThemes.NormalizeBigPictureTheme(raw) }

// Theme describes one selectable interface theme. Keep this API type in app so
// moving package implementation does not change the Wails binding model path.
type Theme = system.Theme

func (c *App) Themes(ctx context.Context) ([]Theme, error) {
	items, err := c.themeService().List(ctx)
	if err != nil {
		return nil, err
	}
	result := make([]Theme, 0, len(items))
	for _, item := range items {
		result = append(result, Theme{ID: item.ID, Name: item.Name, Version: item.Version,
			Description: item.Description, Surface: item.Surface, Entry: item.Entry,
			Stylesheet: item.Stylesheet, Builtin: item.Builtin})
	}
	return result, nil
}

// ThemesDir is where theme packages are installed, next to plugins/.
func ThemesDir() (string, error) { return coreThemes.NewService().ThemesDir() }

// ServeAssets composes the theme and artwork handlers in front of the embedded
// frontend. Theme package routing itself belongs to core/api/theme.
func (c *App) ServeAssets(next http.Handler) http.Handler {
	artwork := c.artwork.ServeArtwork(next)
	themes := c.themeService().ServeAssets(artwork)
	return corePluginPage.NewService().WithPlugins(c.plugins).ServeAssets(themes)
}

func installedTheme(id string) (pluginapi.Manifest, bool) {
	return coreThemes.NewService().Installed(id)
}

func (c *App) themeAvailable(theme string) bool {
	return c.themeService().ThemeAvailable(theme)
}

func (c *App) bigPictureThemeAvailable(theme string) bool {
	return c.themeService().BigPictureThemeAvailable(theme)
}
