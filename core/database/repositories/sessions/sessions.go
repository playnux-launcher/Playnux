// Package sessions persiste as sessões das lojas cifradas com a chave local.
package sessions

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"github.com/playnux/core/database/sqlite"
	"github.com/playnux/core/models"
)

// ErrNotFound é retornado quando a loja ainda não possui sessão salva.
var ErrNotFound = errors.New("sessão da loja não encontrada")

type Repo struct {
	conn *sql.DB
	key  []byte
}

// New cria o repositório com a conexão migrada e a chave AES do banco.
func New(conn *sql.DB, key []byte) *Repo {
	return &Repo{conn: conn, key: key}
}

// Save cifra e grava (ou atualiza) a sessão digital de uma loja.
func (r *Repo) Save(ctx context.Context, s *models.Session) error {
	if s == nil || s.PluginID == "" {
		return errors.New("sessão sem plugin_id")
	}
	if r.key == nil {
		return errors.New("armazenamento seguro indisponível")
	}

	s.UpdatedAt = time.Now()
	raw, err := json.Marshal(s)
	if err != nil {
		return err
	}
	payload, err := sqlite.Seal(r.key, raw)
	if err != nil {
		return fmt.Errorf("erro ao cifrar sessão: %w", err)
	}

	_, err = r.conn.ExecContext(ctx, `
		INSERT INTO store_sessions (plugin_id, payload, updated_at)
		VALUES (?, ?, CURRENT_TIMESTAMP)
		ON CONFLICT(plugin_id) DO UPDATE SET
			payload = excluded.payload,
			updated_at = CURRENT_TIMESTAMP;
	`, s.PluginID, payload)
	if err != nil {
		return fmt.Errorf("erro ao salvar sessão de %s: %w", s.PluginID, err)
	}
	return nil
}

// Load lê e decifra a sessão digital salva de uma loja.
func (r *Repo) Load(ctx context.Context, pluginID string) (*models.Session, error) {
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
		return nil, fmt.Errorf("erro ao decifrar sessão de %s: %w", pluginID, err)
	}

	var s models.Session
	if err := json.Unmarshal(raw, &s); err != nil {
		return nil, err
	}
	return &s, nil
}

// Delete remove a sessão salva (logout).
func (r *Repo) Delete(ctx context.Context, pluginID string) error {
	_, err := r.conn.ExecContext(ctx,
		`DELETE FROM store_sessions WHERE plugin_id = ?`, pluginID)
	return err
}
