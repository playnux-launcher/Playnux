package database

import (
	"context"
	"fmt"

	"github.com/playnux/core/database/repositories/games"
	"github.com/playnux/core/models"
)

// ErrGameNotFound é retornado quando nenhum registro corresponde ao ID.
var ErrGameNotFound = games.ErrNotFound

// ListGames devolve a biblioteca visível para a UI.
func (db *DB) ListGames(ctx context.Context, filter string, limit int) ([]*models.Game, error) {
	return db.games.List(ctx, filter, limit)
}

// GetGame carrega todos os metadados de um jogo pelo ID interno.
func (db *DB) GetGame(ctx context.Context, id string) (*models.Game, error) {
	return db.games.Get(ctx, id)
}

// DeleteGamesByGameIDPrefix remove jogos de uma fonte cujo GameID comece pelo
// prefixo informado.
func (db *DB) DeleteGamesByGameIDPrefix(ctx context.Context, source, prefix string) (int64, error) {
	return db.games.DeleteByGameIDPrefix(ctx, source, prefix)
}

// UpdateGameMetadata grava apenas os campos enriquecidos por provedores de
// metadados, preservando estado de instalação, progresso e flags do usuário.
func (db *DB) UpdateGameMetadata(ctx context.Context, game *models.Game) error {
	return db.games.UpdateMetadata(ctx, game)
}

// UpdateGameDetails grava os campos editáveis na janela de propriedades.
func (db *DB) UpdateGameDetails(ctx context.Context, game *models.Game) error {
	return db.games.UpdateDetails(ctx, game)
}

// SetGameArtwork updates one explicitly selected artwork field.
func (db *DB) SetGameArtwork(ctx context.Context, id, field, image string) error {
	return db.games.SetArtwork(ctx, id, field, image)
}

// ClearLibrary remove todos os jogos importados e os metadados de loja,
// mantendo as sessões e credenciais salvas. Usado pelo botão Limpar biblioteca.
func (db *DB) ClearLibrary(ctx context.Context) error {
	tx, err := db.conn.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if _, err := tx.ExecContext(ctx, `DELETE FROM games;`); err != nil {
		return fmt.Errorf("limpar jogos: %w", err)
	}
	if _, err := tx.ExecContext(ctx, `DELETE FROM store_game_metadata;`); err != nil {
		return fmt.Errorf("limpar metadados de loja: %w", err)
	}
	if _, err := tx.ExecContext(ctx, `DELETE FROM settings WHERE key LIKE 'launch.options.%';`); err != nil {
		return fmt.Errorf("limpar opções de inicialização: %w", err)
	}
	return tx.Commit()
}
