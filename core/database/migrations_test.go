package database

import (
	"database/sql"
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
)

func TestMigrationBacksUpAnExistingLibraryAndKeepsItsGames(t *testing.T) {
	path := filepath.Join(t.TempDir(), "library.db")
	legacy, err := sql.Open("sqlite", path)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := legacy.Exec(SchemaSQL + `INSERT INTO games(id, game_id, plugin_id, source, name, sorting_name) VALUES ('fixture', '1', 'steam', 'Steam', 'Test Game', 'Test Game'); INSERT INTO plugin_data(plugin_id, entity, entity_id, key, value) VALUES ('protondb', 'game', 'fixture', 'rating', '{"tier":"gold"}'), ('protondb', 'game', 'fixture', 'playnux.compatibility.lookup.v1', '{"checked_at":"2026-12-01T12:00:00Z","values":{"protondb":{"tier":"playable"}}}');`); err != nil {
		t.Fatal(err)
	}
	if err := legacy.Close(); err != nil {
		t.Fatal(err)
	}
	library, err := Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer library.Close()
	backupPath := path + ".schema-0.bak"
	backupInfo, err := os.Stat(backupPath)
	if err != nil || backupInfo.Mode().Perm() != 0o600 {
		t.Fatalf("backup missing or not private: %v", err)
	}
	backup, err := sql.Open("sqlite", backupPath)
	if err != nil {
		t.Fatal(err)
	}
	defer backup.Close()
	for index, database := range []*sql.DB{backup, library.conn} {
		expectedVersion := 0
		if index == 1 {
			expectedVersion = 5
		}
		var actualVersion, pluginDataRows int
		var title string
		if err := database.QueryRow(`PRAGMA user_version`).Scan(&actualVersion); err != nil || actualVersion != expectedVersion {
			t.Fatalf("schema version %d: %d (%v)", expectedVersion, actualVersion, err)
		}
		if err := database.QueryRow(`SELECT name FROM games WHERE id = 'fixture'`).Scan(&title); err != nil || title != "Test Game" {
			t.Fatalf("library title: %q (%v)", title, err)
		}
		if err := database.QueryRow(`SELECT count(*) FROM plugin_data`).Scan(&pluginDataRows); err != nil {
			t.Fatalf("plugin_data ausente: %v", err)
		}
	}
	var migrated string
	var checkedAt, expiresAt sql.NullTime
	if err := library.conn.QueryRow(`SELECT data, checked_at, expires_at FROM plugin_game_data WHERE plugin_id = 'protondb' AND game_id = 'fixture'`).Scan(&migrated, &checkedAt, &expiresAt); err != nil {
		t.Fatal(err)
	}
	var fields map[string]json.RawMessage
	if err := json.Unmarshal([]byte(migrated), &fields); err != nil {
		t.Fatal(err)
	}
	if string(fields["rating"]) != `{"tier":"gold"}` || string(fields["protondb"]) != `{"tier":"playable"}` {
		t.Fatalf("migrated plugin game data = %s", migrated)
	}
	if !checkedAt.Valid || !expiresAt.Valid || !expiresAt.Time.Equal(checkedAt.Time) {
		t.Fatalf("legacy cache freshness was not migrated: checked=%v expires=%v", checkedAt, expiresAt)
	}
	var legacyRows int
	if err := library.conn.QueryRow(`SELECT count(*) FROM plugin_data WHERE entity = 'game' AND entity_id = 'fixture'`).Scan(&legacyRows); err != nil || legacyRows != 0 {
		t.Fatalf("legacy game fields remain = %d (%v)", legacyRows, err)
	}
}
