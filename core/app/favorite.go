package app

import (
	"context"
	"strings"

	"github.com/playnux/core/models"
)

// SetGameFavorite persists the user's favorite flag and returns the updated
// public game record for frontends to refresh their library state.
func (c *App) SetGameFavorite(ctx context.Context, id string, favorite bool) (*models.Game, error) {
	id = strings.TrimSpace(id)
	if err := c.db.SetGameFavorite(ctx, id, favorite); err != nil {
		return nil, err
	}
	return c.db.GetGame(ctx, id)
}

// SetGameHidden persists the user's library visibility preference.
func (c *App) SetGameHidden(ctx context.Context, id string, hidden bool) (*models.Game, error) {
	id = strings.TrimSpace(id)
	if err := c.db.SetGameHidden(ctx, id, hidden); err != nil {
		return nil, err
	}
	return c.db.GetGame(ctx, id)
}

// HiddenGames returns games hidden from normal library views so users can restore them.
func (c *App) HiddenGames(ctx context.Context) ([]*models.Game, error) {
	return c.db.ListGames(ctx, "hidden", 5000)
}
