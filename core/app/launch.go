package app

import (
	"context"

	"github.com/playnux/core/models"
)

func (c *App) LaunchGame(ctx context.Context, game *models.Game) error {
	options, err := c.LaunchOptions(ctx, game)
	if err != nil {
		return err
	}
	if err := c.applyCompatibility(game, &options); err != nil {
		return err
	}
	return c.launcher.LaunchWithOptions(game, options)
}
