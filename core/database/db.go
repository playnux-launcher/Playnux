package database

import (
	"context"
	"database/sql"

	"github.com/playnux/core/database/repositories/emulators"
	"github.com/playnux/core/database/repositories/games"
	"github.com/playnux/core/database/repositories/sessions"
	"github.com/playnux/core/database/repositories/settings"
	"github.com/playnux/core/database/sqlite"
	"github.com/playnux/core/models"
)

type DB struct {
	conn      *sql.DB
	key       []byte // chave AES-256 para as sessões das lojas
	games     *games.Repo
	sessions  *sessions.Repo
	settings  *settings.Repo
	emulators *emulators.Repo
}

// Open inicializa a persistência pelo pacote sqlite e mantém a API histórica
// do Core. As migrações e a chave local são responsabilidade de sqlite.Open.
func Open(path string) (*DB, error) {
	conn, key, err := sqlite.Open(path)
	if err != nil {
		return nil, err
	}
	return &DB{
		conn:      conn,
		key:       key,
		games:     games.New(conn),
		sessions:  sessions.New(conn, key),
		settings:  settings.New(conn),
		emulators: emulators.New(conn),
	}, nil
}

func (db *DB) Close() error {
	return db.conn.Close()
}

// UpsertGames insere ou atualiza uma lista de jogos em uma única transação atômica rápida.
func (db *DB) UpsertGames(ctx context.Context, list []*models.Game) error {
	return db.games.Upsert(ctx, list, false)
}

// UpsertStoreGames saves store metadata in the same transaction as the import.
func (db *DB) UpsertStoreGames(ctx context.Context, list []*models.Game) error {
	return db.games.Upsert(ctx, list, true)
}

// SearchGames realiza busca rápida usando a tabela virtual FTS5.
func (db *DB) SearchGames(ctx context.Context, term string, limit int) ([]*models.Game, error) {
	return db.games.Search(ctx, term, limit)
}
