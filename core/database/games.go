package database

import (
	"context"
	"encoding/json"
	"fmt"

	"github.com/playnux/core/database/repositories/games"
	gamemodel "github.com/playnux/core/game"
)

// ErrGameNotFound is returned when no record matches the ID.
var ErrGameNotFound = games.ErrNotFound

// ListGames returns the library as shown by the UI.
func (db *DB) ListGames(ctx context.Context, filter string, limit int) ([]*gamemodel.Game, error) {
	return db.games.List(ctx, filter, limit)
}

// GetGame loads all of a game's metadata by its internal ID.
func (db *DB) GetGame(ctx context.Context, id string) (*gamemodel.Game, error) {
	return db.games.Get(ctx, id)
}

// RecordGameSession stores locally tracked playtime and last played activity.
func (db *DB) RecordGameSession(ctx context.Context, id string, seconds uint64, newSession bool) error {
	return db.games.RecordSession(ctx, id, seconds, newSession)
}

// DeleteGamesByGameIDPrefix removes games from a source whose GameID starts
// with the given prefix.
func (db *DB) DeleteGamesByGameIDPrefix(ctx context.Context, source, prefix string) (int64, error) {
	return db.games.DeleteByGameIDPrefix(ctx, source, prefix)
}

// DeleteGamesOwnedByPlugin removes only the listed games belonging to one
// plugin, together with that plugin's per-game extension values.
func (db *DB) DeleteGamesOwnedByPlugin(ctx context.Context, pluginID string, ids []string) (int64, error) {
	return db.games.DeleteOwned(ctx, pluginID, ids)
}

// UpdateGameMetadata writes only the fields enriched by metadata providers,
// preserving installation state, progress, and user flags.
func (db *DB) UpdateGameMetadata(ctx context.Context, game *gamemodel.Game) error {
	return db.games.UpdateMetadata(ctx, game)
}

// UpdateGameDataFields applies a partial, JSON-typed patch to mutable game
// fields. Stable identity fields and unknown keys are rejected.
func (db *DB) UpdateGameDataFields(ctx context.Context, id string, fields map[string]json.RawMessage) error {
	return db.games.UpdatePluginFields(ctx, id, fields)
}

// SetGameArtwork updates one explicitly selected artwork field.
func (db *DB) SetGameArtwork(ctx context.Context, id, field, image string) error {
	return db.games.SetArtwork(ctx, id, field, image)
}

// ClearLibrary removes every imported game and the store metadata, keeping the
// saved sessions and credentials. Used by the Clear library button.
func (db *DB) ClearLibrary(ctx context.Context) error {
	tx, err := db.conn.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	// Keep plugin-owned per-game values from becoming orphans even when this
	// connection has SQLite foreign-key enforcement disabled by its driver.
	if _, err := tx.ExecContext(ctx, `DELETE FROM plugin_game_data;`); err != nil {
		return fmt.Errorf("clear plugin game data: %w", err)
	}
	if _, err := tx.ExecContext(ctx, `DELETE FROM games;`); err != nil {
		return fmt.Errorf("clear games: %w", err)
	}
	if _, err := tx.ExecContext(ctx, `DELETE FROM store_game_metadata;`); err != nil {
		return fmt.Errorf("clear store metadata: %w", err)
	}
	if _, err := tx.ExecContext(ctx, `DELETE FROM settings WHERE key LIKE 'launch.options.%';`); err != nil {
		return fmt.Errorf("clear launch options: %w", err)
	}
	return tx.Commit()
}

// QueryGamesPage runs the SQL-filtered, ordered and paginated library page.
func (db *DB) QueryGamesPage(ctx context.Context, spec gamemodel.GameViewSpec) ([]*gamemodel.Game, int, error) {
	return db.games.QueryPage(ctx, spec)
}

// QueryGamesCounts returns visible library counts and sources from SQL.
func (db *DB) QueryGamesCounts(ctx context.Context, spec gamemodel.GameViewSpec) (gamemodel.GameCounts, []string, error) {
	return db.games.QueryCounts(ctx, spec)
}

// QueryGameGroups loads all members of the requested unified groups.
func (db *DB) QueryGameGroups(ctx context.Context, spec gamemodel.GameViewSpec, keys []string) (map[string][]*gamemodel.Game, error) {
	return db.games.QueryGroups(ctx, spec, keys)
}

// QueryGameClassifierCandidates loads the minimal columns needed by provider
// classifiers so library extras can be excluded before SQL pagination.
func (db *DB) QueryGameClassifierCandidates(ctx context.Context, pluginIDs []string) ([]*gamemodel.Game, error) {
	return db.games.ClassifierCandidates(ctx, pluginIDs)
}
