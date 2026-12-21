package app

import (
	"context"
	gamemodel "github.com/playnux/core/game"
)

func (c *App) ClearLibrary(ctx context.Context) error {
	return c.libraryService.Clear(ctx)
}

func (c *App) GetGames(ctx context.Context, query gamemodel.GameQuery) (gamemodel.GamePage, error) {
	return c.libraryService.GetGames(ctx, query)
}

func (c *App) GetGame(ctx context.Context, id string) (*gamemodel.Game, error) {
	return c.libraryService.GameWithVariants(ctx, id)
}

const manualPluginID = "manual"
