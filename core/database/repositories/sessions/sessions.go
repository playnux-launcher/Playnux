// Package sessions persists the store sessions encrypted with the local key.
package sessions

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	authsession "github.com/playnux/core/auth/session"
	"github.com/playnux/core/database/sqlite"
)

// ErrNotFound is returned when the store has no saved session yet.
var ErrNotFound = errors.New("store session not found")

type Repo struct {
	conn *sql.DB
	key  []byte
}

// New creates the repository with the migrated connection and the database's AES key.
func New(conn *sql.DB, key []byte) *Repo {
	return &Repo{conn: conn, key: key}
}

// Save encrypts and writes (or updates) a store's digital session.
func (r *Repo) Save(ctx context.Context, s *authsession.Session) error {
	if s == nil || s.PluginID == "" {
		return errors.New("session without plugin_id")
	}
	if r.key == nil {
		return errors.New("secure storage unavailable")
	}

	s.UpdatedAt = time.Now()
	raw, err := json.Marshal(s)
	if err != nil {
		return err
	}
	payload, err := sqlite.Seal(r.key, raw)
	if err != nil {
		return fmt.Errorf("error encrypting session: %w", err)
	}

	_, err = r.conn.ExecContext(ctx, `
		INSERT INTO store_sessions (plugin_id, payload, updated_at)
		VALUES (?, ?, CURRENT_TIMESTAMP)
		ON CONFLICT(plugin_id) DO UPDATE SET
			payload = excluded.payload,
			updated_at = CURRENT_TIMESTAMP;
	`, s.PluginID, payload)
	if err != nil {
		return fmt.Errorf("error saving session for %s: %w", s.PluginID, err)
	}
	return nil
}

// Load reads and decrypts a store's saved digital session.
func (r *Repo) Load(ctx context.Context, pluginID string) (*authsession.Session, error) {
	var payload []byte
	err := r.conn.QueryRowContext(ctx,
		`SELECT payload FROM store_sessions WHERE plugin_id = ?`, pluginID,
	).Scan(&payload)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, err
	}

	raw, err := sqlite.OpenSealed(r.key, payload)
	if err != nil {
		return nil, fmt.Errorf("error decrypting session for %s: %w", pluginID, err)
	}

	var s authsession.Session
	if err := json.Unmarshal(raw, &s); err != nil {
		return nil, err
	}
	return &s, nil
}

// Delete removes the saved session (logout).
func (r *Repo) Delete(ctx context.Context, pluginID string) error {
	_, err := r.conn.ExecContext(ctx,
		`DELETE FROM store_sessions WHERE plugin_id = ?`, pluginID)
	return err
}
