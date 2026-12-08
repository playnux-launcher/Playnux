package sqlite

import (
	"context"
	"database/sql"
	"fmt"
	"os"
	"path/filepath"
)

var migrations = []func(*sql.Tx) error{initializeLibrary, addPluginData, adoptManualGames}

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
