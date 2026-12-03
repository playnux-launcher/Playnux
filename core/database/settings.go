package database

import (
	"context"

	"github.com/playnux/core/database/repositories/settings"
)

// ErrSettingNotFound indica que a preferência ainda não foi definida.
var ErrSettingNotFound = settings.ErrNotFound

// GetSetting lê uma preferência persistida. Valores ausentes devolvem
// ErrSettingNotFound para o chamador decidir o padrão.
func (db *DB) GetSetting(ctx context.Context, key string) (string, error) {
	return db.settings.Get(ctx, key)
}

// SetSetting grava ou substitui uma preferência.
func (db *DB) SetSetting(ctx context.Context, key, value string) error {
	return db.settings.Set(ctx, key, value)
}
