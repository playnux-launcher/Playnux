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
