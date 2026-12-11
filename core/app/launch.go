package app

import (
	"context"
	"fmt"

	"github.com/playnux/core/models"
)

func (c *App) LaunchGame(ctx context.Context, game *models.Game) error {
	if game == nil {
		return fmt.Errorf("game is required")
	}
	if failure, disabled := c.pluginDisabled(game.PluginID); disabled {
		return fmt.Errorf("plugin %s is disabled: %s", game.PluginID, failure.Message)
	}
	options, err := c.LaunchOptions(ctx, game)
	if err != nil {
		return err
	}
	if err := c.applyCompatibility(game, &options); err != nil {
		return err
	}
	return c.launcher.LaunchWithOptions(game, options)
}
