package database

import (
	"context"
	"database/sql"

	"github.com/playnux/core/database/repositories/emulators"
	"github.com/playnux/core/database/repositories/games"
	"github.com/playnux/core/database/repositories/plugindata"
	"github.com/playnux/core/database/repositories/sessions"
	"github.com/playnux/core/database/repositories/settings"
	"github.com/playnux/core/database/sqlite"
	gamemodel "github.com/playnux/core/game"
)

type DB struct {
	conn       *sql.DB
	key        []byte // AES-256 key for the store sessions
	games      *games.Repo
	sessions   *sessions.Repo
	settings   *settings.Repo
	emulators  *emulators.Repo
	pluginData *plugindata.Repo
}

// Open initializes persistence through the sqlite package and keeps the Core's
// historical API. Migrations and the local key are handled by sqlite.Open.
func Open(path string) (*DB, error) {
	conn, key, err := sqlite.Open(path)
	if err != nil {
		return nil, err
	}
	return &DB{
		conn:       conn,
		key:        key,
		games:      games.New(conn),
		sessions:   sessions.New(conn, key),
		settings:   settings.New(conn),
		emulators:  emulators.New(conn),
		pluginData: plugindata.New(conn),
	}, nil
}

func (db *DB) Close() error {
	return db.conn.Close()
}

// UpsertGames inserts or updates a list of games in a single fast atomic transaction.
func (db *DB) UpsertGames(ctx context.Context, list []*gamemodel.Game) error {
	return db.games.Upsert(ctx, list, false)
}

// UpsertStoreGames saves store metadata in the same transaction as the import.
func (db *DB) UpsertStoreGames(ctx context.Context, list []*gamemodel.Game) error {
	return db.games.Upsert(ctx, list, true)
}

// SearchGames performs a fast search using the FTS5 virtual table.
func (db *DB) SearchGames(ctx context.Context, term string, limit int) ([]*gamemodel.Game, error) {
	return db.games.Search(ctx, term, limit)
}
