// Package settings persiste preferências chave-valor da aplicação.
package settings

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
)

// ErrNotFound indica que a preferência ainda não foi definida.
var ErrNotFound = errors.New("preferência não encontrada")

type Repo struct {
	conn *sql.DB
}

// New cria o repositório sobre a conexão já migrada.
func New(conn *sql.DB) *Repo {
	return &Repo{conn: conn}
}

// Get lê uma preferência persistida. Valores ausentes devolvem ErrNotFound
// para o chamador decidir o padrão.
func (r *Repo) Get(ctx context.Context, key string) (string, error) {
	var value string
	err := r.conn.QueryRowContext(ctx,
		`SELECT value FROM settings WHERE key = ?;`, key).Scan(&value)
	if errors.Is(err, sql.ErrNoRows) {
		return "", ErrNotFound
	}
	if err != nil {
		return "", fmt.Errorf("ler preferência %s: %w", key, err)
	}
	return value, nil
}

// Set grava ou substitui uma preferência.
func (r *Repo) Set(ctx context.Context, key, value string) error {
	_, err := r.conn.ExecContext(ctx, `
INSERT INTO settings (key, value, updated_at)
VALUES (?, ?, CURRENT_TIMESTAMP)
ON CONFLICT(key) DO UPDATE SET
	value = excluded.value,
	updated_at = CURRENT_TIMESTAMP;`, key, value)
	if err != nil {
		return fmt.Errorf("salvar preferência %s: %w", key, err)
	}
	return nil
}
