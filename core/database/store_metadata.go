package database

import (
	"context"

	"github.com/playnux/core/database/repositories/storemeta"
	gamemodel "github.com/playnux/core/game"
)

// StoreMetadata returns the latest available original values reported by the store.
func (db *DB) StoreMetadata(ctx context.Context, pluginID, gameID string) (*gamemodel.Game, error) {
	return storemeta.Get(ctx, db.conn, pluginID, gameID)
}
