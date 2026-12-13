package database

import (
	"context"

	authsession "github.com/playnux/core/auth/session"
	"github.com/playnux/core/database/repositories/sessions"
)

// ErrSessionNotFound is returned when the store has no saved session yet.
var ErrSessionNotFound = sessions.ErrNotFound

// SaveSession encrypts and writes (or updates) a store's digital session.
func (db *DB) SaveSession(ctx context.Context, s *authsession.Session) error {
	return db.sessions.Save(ctx, s)
}

// LoadSession reads and decrypts a store's saved digital session.
func (db *DB) LoadSession(ctx context.Context, pluginID string) (*authsession.Session, error) {
	return db.sessions.Load(ctx, pluginID)
}

// DeleteSession removes the saved session (logout).
func (db *DB) DeleteSession(ctx context.Context, pluginID string) error {
	return db.sessions.Delete(ctx, pluginID)
}
