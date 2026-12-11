package app

import (
	"context"
	"os"

	"github.com/playnux/core/models"
	"github.com/playnux/core/runner/launcher"
	"github.com/playnux/core/runner/wine"
	"github.com/playnux/core/store"
)

// CompatibilityRunners lists Proton (Steam/GE) and the system Wine. The UI uses
// this list to make explicit which engine will start the game.
func (c *App) CompatibilityRunners(context.Context) []wine.Runner {
	return wine.DiscoverRunners(c.compatibilityToolDirectories(), c.runtimeLocations()...)
}

// applyCompatibility turns the saved launch options into an isolated Proton or
// Wine invocation when the user picked a custom runner.
func (c *App) applyCompatibility(game *models.Game, options *launcher.Options) error {
	if !c.supportsCompatibility(game) {
		return nil
	}
	return wine.Apply(options, game, c.dataDir, wine.Wiring{
		InstallLocator:  c.installLocator(game),
		Locations:       c.runtimeLocations(),
		ToolDirectories: c.compatibilityToolDirectories(),
	})
}

// installLocator returns the store plugin capability that knows where the game
// is installed. The Core never reads the store client's files directly.
func (c *App) installLocator(game *models.Game) store.InstallLocator {
	if game == nil {
		return nil
	}
	provider, ok := c.providers[game.PluginID]
	if !ok {
		return nil
	}
	locator, _ := provider.(store.InstallLocator)
	return locator
}

// WindowsExecutable returns the .exe resolved for this game, if any. The UI
// uses it to decide whether a custom Proton runner can be chosen.
func (c *App) WindowsExecutable(ctx context.Context, id string) (string, error) {
	game, err := c.GetGame(ctx, id)
	if err != nil {
		return "", err
	}
	return wine.WindowsExecutable(game, c.installLocator(game)), nil
}

func (c *App) configuredRunner(ctx context.Context, game *models.Game, automatic string) string {
	options, err := c.LaunchOptions(ctx, game)
	if err != nil {
		return automatic
	}
	switch options.Runner {
	case "proton":
		if name := wine.RunnerName(options.ProtonPath); name != "" {
			if info, err := os.Stat(options.ProtonPath); err == nil && info.Mode().IsRegular() && info.Mode().Perm()&0111 != 0 {
				return name
			}
			return name + " (unavailable)"
		}
		return "Proton unavailable"
	case "wine":
		return "System Wine"
	}
	return automatic
}

// supportsCompatibility asks the plugin whether the game accepts Proton/Wine.
// Manual games belong to the Core and always accept.
func (c *App) supportsCompatibility(game *models.Game) bool {
	if game == nil {
		return false
	}
	if game.PluginID == manualPluginID {
		return true
	}
	provider, ok := c.providers[game.PluginID]
	if !ok {
		return false
	}
	compat, ok := provider.(store.CompatibilityProvider)
	return ok && pluginValue(c, game.PluginID, game.PluginID, compat.SupportsCompatibility)
}

func (c *App) automaticRunner(game *models.Game) string {
	if wine.ManualWindowsExecutable(game) != "" {
		for _, candidate := range wine.DiscoverRunners(c.compatibilityToolDirectories(), c.runtimeLocations()...) {
			if candidate.Kind == "proton" {
				return candidate.Name
			}
		}
		return "System Wine"
	}
	return c.configuredRuntime(game)
}

func (c *App) TrailerSources(ctx context.Context, id string, highQuality bool) ([]string, error) {
	game, err := c.GetGame(ctx, id)
	if err != nil {
		return nil, err
	}
	if provider, ok := c.providers[game.PluginID].(store.TrailerProvider); ok {
		return pluginCall(c, game.PluginID, game.PluginID, func() ([]string, error) {
			return provider.TrailerSources(ctx, game.GameID, highQuality), nil
		})
	}
	return nil, nil
}
