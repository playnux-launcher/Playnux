package database

import (
	"context"

	"github.com/playnux/core/database/repositories/sessions"
	"github.com/playnux/core/models"
)

// ErrSessionNotFound é retornado quando a loja ainda não possui sessão salva.
var ErrSessionNotFound = sessions.ErrNotFound

// SaveSession cifra e grava (ou atualiza) a sessão digital de uma loja.
func (db *DB) SaveSession(ctx context.Context, s *models.Session) error {
	return db.sessions.Save(ctx, s)
}

// LoadSession lê e decifra a sessão digital salva de uma loja.
func (db *DB) LoadSession(ctx context.Context, pluginID string) (*models.Session, error) {
	return db.sessions.Load(ctx, pluginID)
}

// DeleteSession remove a sessão salva (logout).
func (db *DB) DeleteSession(ctx context.Context, pluginID string) error {
	return db.sessions.Delete(ctx, pluginID)
}
