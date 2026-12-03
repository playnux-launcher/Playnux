// Package emulators persiste os emuladores personalizados definidos pelo usuário.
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

// New cria o repositório sobre a conexão já migrada.
func New(conn *sql.DB) *Repo {
	return &Repo{conn: conn}
}

// List retorna os emuladores definidos pelo usuário ordenados por nome.
func (r *Repo) List(ctx context.Context) ([]Record, error) {
	rows, err := r.conn.QueryContext(ctx, `
SELECT id, name, executable, flatpak_id, profiles_json
FROM emulators ORDER BY name COLLATE NOCASE ASC;`)
	if err != nil {
		return nil, fmt.Errorf("listar emuladores: %w", err)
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

// Save insere ou atualiza a definição de um emulador personalizado.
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
		return fmt.Errorf("salvar emulador %s: %w", record.ID, err)
	}
	return nil
}

// Delete remove um emulador personalizado.
func (r *Repo) Delete(ctx context.Context, id string) error {
	if _, err := r.conn.ExecContext(ctx, `DELETE FROM emulators WHERE id = ?;`, id); err != nil {
		return fmt.Errorf("remover emulador %s: %w", id, err)
	}
	return nil
}
