// Package settings persists the application's key-value preferences.
package settings

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
)

// ErrNotFound indicates that the preference has not been set yet.
var ErrNotFound = errors.New("setting not found")

type Repo struct {
	conn *sql.DB
}

// New creates the repository on the already migrated connection.
func New(conn *sql.DB) *Repo {
	return &Repo{conn: conn}
}

// Get reads a persisted preference. Missing values return ErrNotFound so the
// caller can decide the default.
func (r *Repo) Get(ctx context.Context, key string) (string, error) {
	var value string
	err := r.conn.QueryRowContext(ctx,
		`SELECT value FROM settings WHERE key = ?;`, key).Scan(&value)
	if errors.Is(err, sql.ErrNoRows) {
		return "", ErrNotFound
	}
	if err != nil {
		return "", fmt.Errorf("read setting %s: %w", key, err)
	}
	return value, nil
}

// Set writes or replaces a preference.
func (r *Repo) Set(ctx context.Context, key, value string) error {
	_, err := r.conn.ExecContext(ctx, `
INSERT INTO settings (key, value, updated_at)
VALUES (?, ?, CURRENT_TIMESTAMP)
ON CONFLICT(key) DO UPDATE SET
	value = excluded.value,
	updated_at = CURRENT_TIMESTAMP;`, key, value)
	if err != nil {
		return fmt.Errorf("save setting %s: %w", key, err)
	}
	return nil
}
