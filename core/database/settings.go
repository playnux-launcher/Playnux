package database

import (
	"context"

	"github.com/playnux/core/database/repositories/settings"
)

// ErrSettingNotFound indicates that the preference has not been set yet.
var ErrSettingNotFound = settings.ErrNotFound

// GetSetting reads a persisted preference. Missing values return
// ErrSettingNotFound so the caller can decide the default.
func (db *DB) GetSetting(ctx context.Context, key string) (string, error) {
	return db.settings.Get(ctx, key)
}

// SetSetting writes or replaces a preference.
func (db *DB) SetSetting(ctx context.Context, key, value string) error {
	return db.settings.Set(ctx, key, value)
}
