// Package emulators persists the custom emulators defined by the user.
package emulators

import (
	"context"
	"database/sql"
	"fmt"
)

// Record is a custom emulator persisted in SQLite. Profiles are stored as JSON
// so the Core owns their schema.
type Record struct {
	ID           string
	Name         string
	Executable   string
	FlatpakID    string
	ProfilesJSON string
}

type Repo struct {
	conn *sql.DB
}

// New creates the repository on the already migrated connection.
func New(conn *sql.DB) *Repo {
	return &Repo{conn: conn}
}

// List returns the user-defined emulators ordered by name.
func (r *Repo) List(ctx context.Context) ([]Record, error) {
	rows, err := r.conn.QueryContext(ctx, `
SELECT id, name, executable, flatpak_id, profiles_json
FROM emulators ORDER BY name COLLATE NOCASE ASC;`)
	if err != nil {
		return nil, fmt.Errorf("list emulators: %w", err)
	}
	defer rows.Close()

	var result []Record
	for rows.Next() {
		var record Record
		if err := rows.Scan(&record.ID, &record.Name, &record.Executable, &record.FlatpakID, &record.ProfilesJSON); err != nil {
			return nil, err
		}
		result = append(result, record)
	}
	return result, rows.Err()
}

// Save inserts or updates a custom emulator definition.
func (r *Repo) Save(ctx context.Context, record Record) error {
	_, err := r.conn.ExecContext(ctx, `
INSERT INTO emulators (id, name, executable, flatpak_id, profiles_json, updated_at)
VALUES (?, ?, ?, ?, ?, CURRENT_TIMESTAMP)
ON CONFLICT(id) DO UPDATE SET
    name = excluded.name,
    executable = excluded.executable,
    flatpak_id = excluded.flatpak_id,
    profiles_json = excluded.profiles_json,
    updated_at = CURRENT_TIMESTAMP;`,
		record.ID, record.Name, record.Executable, record.FlatpakID, record.ProfilesJSON)
	if err != nil {
		return fmt.Errorf("save emulator %s: %w", record.ID, err)
	}
	return nil
}

// Delete removes a custom emulator.
func (r *Repo) Delete(ctx context.Context, id string) error {
	if _, err := r.conn.ExecContext(ctx, `DELETE FROM emulators WHERE id = ?;`, id); err != nil {
		return fmt.Errorf("remove emulator %s: %w", id, err)
	}
	return nil
}
