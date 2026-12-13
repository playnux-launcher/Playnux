package sqlite

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"
)

var migrations = []func(*sql.Tx) error{initializeLibrary, addPluginData, adoptManualGames, addPluginGameData, addWorkingDirectory}

func addWorkingDirectory(tx *sql.Tx) error {
	_, err := tx.Exec(`ALTER TABLE games ADD COLUMN working_directory TEXT`)
	if err != nil && !strings.Contains(strings.ToLower(err.Error()), "duplicate column") {
		return err
	}
	return nil
}

func migrateDatabase(db *sql.DB, path string) error {
	ctx := context.Background()
	conn, err := db.Conn(ctx)
	if err != nil {
		return err
	}
	defer conn.Close()
	if _, err := conn.ExecContext(ctx, `PRAGMA busy_timeout = 5000; PRAGMA journal_mode = WAL; PRAGMA synchronous = NORMAL; PRAGMA foreign_keys = ON;`); err != nil {
		return fmt.Errorf("configure library database: %w", err)
	}
	var version, tables int
	if err := conn.QueryRowContext(ctx, `PRAGMA user_version`).Scan(&version); err != nil {
		return err
	}
	if version > len(migrations) {
		return fmt.Errorf("this library requires a newer version of Playnux")
	}
	if version == len(migrations) {
		return nil
	}
	if err := conn.QueryRowContext(ctx, `SELECT count(*) FROM sqlite_schema WHERE name = 'games' AND type = 'table'`).Scan(&tables); err != nil {
		return err
	}
	if tables != 0 && !IsMemoryPath(path) {
		if err := backupBeforeMigration(ctx, conn, path, version); err != nil {
			return fmt.Errorf("back up library before migration: %w", err)
		}
	}
	tx, err := conn.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if err := tx.QueryRow(`PRAGMA user_version`).Scan(&version); err != nil {
		return err
	}
	if version > len(migrations) {
		return fmt.Errorf("this library requires a newer version of Playnux")
	}
	for index := version; index < len(migrations); index++ {
		if err := migrations[index](tx); err != nil {
			return fmt.Errorf("migrate library schema to version %d: %w", index+1, err)
		}
	}
	if _, err := tx.Exec(fmt.Sprintf(`PRAGMA user_version = %d`, len(migrations))); err != nil {
		return err
	}
	return tx.Commit()
}

func initializeLibrary(tx *sql.Tx) error {
	if _, err := tx.Exec(SchemaSQL); err != nil {
		return err
	}
	if err := migrateGames(tx); err != nil {
		return err
	}
	_, err := tx.Exec(`INSERT INTO games_fts(games_fts) VALUES('rebuild')`)
	return err
}

// addPluginData creates the generic space for plugin extra fields. New databases
// already get the table from SchemaSQL; the migration covers older ones.
func addPluginData(tx *sql.Tx) error {
	_, err := tx.Exec(`
CREATE TABLE IF NOT EXISTS plugin_data (
    plugin_id  TEXT NOT NULL,
    entity     TEXT NOT NULL,
    entity_id  TEXT NOT NULL,
    key        TEXT NOT NULL,
    value      TEXT NOT NULL,
    updated_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,
    PRIMARY KEY (plugin_id, entity, entity_id, key)
);
CREATE INDEX IF NOT EXISTS idx_plugin_data_entity ON plugin_data(entity, entity_id);`)
	return err
}

// adoptManualGames moves manually added games from the old "linux" plugin to
// the Core's "manual" domain, which does not depend on any plugin.
func adoptManualGames(tx *sql.Tx) error {
	_, err := tx.Exec(`UPDATE games SET plugin_id = 'manual' WHERE plugin_id = 'linux' AND game_id LIKE 'manual:%'`)
	return err
}

// addPluginGameData moves per-game extension values into one Core-owned record
// per plugin/game. The old key/value rows are copied as JSON fields so existing
// ProtonDB links and plugin properties remain readable after upgrading.
func addPluginGameData(tx *sql.Tx) error {
	if _, err := tx.Exec(`
CREATE TABLE IF NOT EXISTS plugin_game_data (
	plugin_id TEXT NOT NULL,
	game_id TEXT NOT NULL,
	data TEXT NOT NULL DEFAULT '{}',
	checked_at DATETIME,
	expires_at DATETIME,
	updated_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,
	PRIMARY KEY (plugin_id, game_id),
	FOREIGN KEY (game_id) REFERENCES games(id) ON DELETE CASCADE
);
CREATE INDEX IF NOT EXISTS idx_plugin_game_data_game ON plugin_game_data(game_id);
`); err != nil {
		return err
	}

	rows, err := tx.Query(`
SELECT plugin_id, entity_id, key, value
FROM plugin_data
WHERE entity = 'game'
ORDER BY plugin_id, entity_id, key;`)
	if err != nil {
		return err
	}
	type legacyValue struct{ pluginID, gameID, key, value string }
	legacy := make([]legacyValue, 0)
	for rows.Next() {
		var value legacyValue
		if err := rows.Scan(&value.pluginID, &value.gameID, &value.key, &value.value); err != nil {
			rows.Close()
			return err
		}
		legacy = append(legacy, value)
	}
	if err := rows.Err(); err != nil {
		rows.Close()
		return err
	}
	if err := rows.Close(); err != nil {
		return err
	}

	// Decode and re-encode values in Go rather than relying on SQLite JSON
	// extensions, which are not enabled in every build of the driver.
	groups := make(map[string]map[string]map[string]json.RawMessage)
	type gameKey struct{ pluginID, gameID string }
	type cacheTimes struct{ checkedAt, expiresAt time.Time }
	cache := make(map[gameKey]cacheTimes)
	for _, value := range legacy {
		var valid int
		if err := tx.QueryRow(`SELECT 1 FROM games WHERE id = ?`, value.gameID).Scan(&valid); err != nil {
			if errors.Is(err, sql.ErrNoRows) {
				continue // Retain orphaned legacy values instead of discarding data.
			}
			return err
		}
		if groups[value.pluginID] == nil {
			groups[value.pluginID] = make(map[string]map[string]json.RawMessage)
		}
		if groups[value.pluginID][value.gameID] == nil {
			groups[value.pluginID][value.gameID] = make(map[string]json.RawMessage)
		}
		// Compatibility data previously lived inside one private cache envelope.
		// Flatten it once during migration so runtime/theme code sees ordinary
		// plugin fields. Mark it due now: the new worker refreshes it at a paced
		// rate without hiding the cached values from the UI.
		if value.key == "playnux.compatibility.lookup.v1" {
			var old struct {
				CheckedAt time.Time                  `json:"checked_at"`
				Values    map[string]json.RawMessage `json:"values"`
			}
			if json.Unmarshal([]byte(value.value), &old) == nil && old.Values != nil {
				for key, raw := range old.Values {
					groups[value.pluginID][value.gameID][key] = raw
				}
				if !old.CheckedAt.IsZero() {
					cache[gameKey{value.pluginID, value.gameID}] = cacheTimes{
						checkedAt: old.CheckedAt.UTC(),
						expiresAt: old.CheckedAt.UTC(),
					}
				}
				continue
			}
		}
		groups[value.pluginID][value.gameID][value.key] = json.RawMessage(value.value)
	}
	for pluginID, games := range groups {
		for gameID, fields := range games {
			data, err := json.Marshal(fields)
			if err != nil {
				return err
			}
			times := cache[gameKey{pluginID, gameID}]
			var checkedAt, expiresAt any
			if !times.checkedAt.IsZero() {
				checkedAt, expiresAt = times.checkedAt, times.expiresAt
			}
			if _, err := tx.Exec(`
INSERT INTO plugin_game_data (plugin_id, game_id, data, checked_at, expires_at)
VALUES (?, ?, ?, ?, ?)
ON CONFLICT(plugin_id, game_id) DO UPDATE SET
	data = excluded.data, checked_at = excluded.checked_at, expires_at = excluded.expires_at;`, pluginID, gameID, string(data), checkedAt, expiresAt); err != nil {
				return err
			}
		}
	}
	for pluginID, games := range groups {
		for gameID := range games {
			if _, err := tx.Exec(`DELETE FROM plugin_data WHERE plugin_id = ? AND entity = 'game' AND entity_id = ?`, pluginID, gameID); err != nil {
				return err
			}
		}
	}
	return nil
}

// migrateGames adds columns introduced after the first schema version. New
// databases are already complete; ALTER TABLE keeps older ones working.
func migrateGames(conn *sql.Tx) error {
	columns := []struct {
		name string
		ddl  string
	}{
		{"logo_image", "ALTER TABLE games ADD COLUMN logo_image TEXT"},
		{"trailer_url", "ALTER TABLE games ADD COLUMN trailer_url TEXT"},
		{"executable", "ALTER TABLE games ADD COLUMN executable TEXT"},
		{"arguments_json", "ALTER TABLE games ADD COLUMN arguments_json TEXT DEFAULT '[]'"},
	}
	for _, column := range columns {
		var count int
		err := conn.QueryRow(`SELECT COUNT(*) FROM pragma_table_info('games') WHERE name = ?`, column.name).Scan(&count)
		if err != nil {
			return fmt.Errorf("check column %s: %w", column.name, err)
		}
		if count > 0 {
			continue
		}
		if _, err := conn.Exec(column.ddl); err != nil {
			return fmt.Errorf("migrate column %s: %w", column.name, err)
		}
	}
	return nil
}

func backupBeforeMigration(ctx context.Context, conn *sql.Conn, path string, version int) error {
	file, err := os.CreateTemp(filepath.Dir(path), ".playnux-backup-*.db")
	if err != nil {
		return err
	}
	defer os.Remove(file.Name())
	if err := file.Close(); err != nil {
		return err
	}
	if _, err := conn.ExecContext(ctx, `VACUUM INTO ?`, file.Name()); err != nil {
		return err
	}
	return os.Rename(file.Name(), fmt.Sprintf("%s.schema-%d.bak", path, version))
}
