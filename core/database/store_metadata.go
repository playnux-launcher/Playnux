package database

import (
	"context"

	"github.com/playnux/core/database/repositories/storemeta"
	"github.com/playnux/core/models"
)

// StoreMetadata returns the latest available original values reported by the store.
func (db *DB) StoreMetadata(ctx context.Context, pluginID, gameID string) (*models.Game, error) {
	return storemeta.Get(ctx, db.conn, pluginID, gameID)
}
