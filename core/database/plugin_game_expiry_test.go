package database

import (
	"context"
	"encoding/json"
	"path/filepath"
	"testing"
	"time"
)

func TestExpiredPluginGameDataReturnsOnlyDueRecords(t *testing.T) {
	db, err := Open(filepath.Join(t.TempDir(), "library.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	ctx := context.Background()
	for _, id := range []string{"game-1", "game-2", "game-3"} {
		if _, err := db.conn.Exec(`INSERT INTO games(id, game_id, plugin_id, source, name, sorting_name) VALUES (?, ?, 'steam', 'Steam', ?, ?)`, id, id, id, id); err != nil {
			t.Fatal(err)
		}
	}
	now := time.Date(2026, 12, 12, 12, 0, 0, 0, time.UTC)
	past := now.Add(-time.Hour)
	future := now.Add(time.Hour)
	fields := map[string]json.RawMessage{"rating": json.RawMessage(`"gold"`)}
	for id, expiry := range map[string]*time.Time{"game-1": &past, "game-2": &future, "game-3": nil} {
		if err := db.SavePluginGameData(ctx, "protondb", id, fields, now.Add(-24*time.Hour), expiry); err != nil {
			t.Fatal(err)
		}
	}

	expired, err := db.ExpiredPluginGameData(ctx, now, 10)
	if err != nil {
		t.Fatal(err)
	}
	if len(expired) != 1 || expired[0].GameID != "game-1" || expired[0].PluginID != "protondb" {
		t.Fatalf("expired records = %+v", expired)
	}
	if got := string(expired[0].Fields["rating"]); got != `"gold"` {
		t.Fatalf("expired fields = %s", got)
	}

	limited, err := db.ExpiredPluginGameData(ctx, now, -1)
	if err != nil || len(limited) != 1 {
		t.Fatalf("default bounded query = %d records, %v", len(limited), err)
	}
}
