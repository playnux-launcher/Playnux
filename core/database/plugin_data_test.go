package database

import (
	"context"
	"encoding/json"
	"errors"
	"path/filepath"
	"testing"
)

func TestPluginDataIsNamespacedAndGroupedByEntity(t *testing.T) {
	db, err := Open(filepath.Join(t.TempDir(), "playnux.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	ctx := context.Background()
	if _, err := db.conn.Exec(`INSERT INTO games(id, game_id, plugin_id, source, name, sorting_name) VALUES ('game-1', '1', 'steam', 'Steam', 'Test Game', 'Test Game')`); err != nil {
		t.Fatal(err)
	}

	if err := db.PutPluginData(ctx, "meta-protondb", "game", "game-1", "rating", []byte(`{"tier":"gold","score":9}`)); err != nil {
		t.Fatal(err)
	}
	if err := db.PutPluginData(ctx, "meta-protondb", "game", "game-1", "rating", []byte(`{"tier":"platinum","score":10}`)); err != nil {
		t.Fatal(err)
	}
	if err := db.PutPluginData(ctx, "meta-anticheat", "game", "game-1", "status", []byte(`"supported"`)); err != nil {
		t.Fatal(err)
	}
	if err := db.PutPluginData(ctx, "meta-protondb", "plugin", "", "lastSync", []byte(`"2026-12-02"`)); err != nil {
		t.Fatal(err)
	}

	value, err := db.GetPluginData(ctx, "meta-protondb", "game", "game-1", "rating")
	if err != nil {
		t.Fatal(err)
	}
	var rating struct {
		Tier  string `json:"tier"`
		Score int    `json:"score"`
	}
	if err := json.Unmarshal(value, &rating); err != nil {
		t.Fatal(err)
	}
	if rating.Tier != "platinum" || rating.Score != 10 {
		t.Fatalf("overwritten value = %+v", rating)
	}

	grouped, err := db.PluginDataForEntity(ctx, "game", "game-1")
	if err != nil {
		t.Fatal(err)
	}
	if len(grouped) != 2 || len(grouped["meta-protondb"]) != 1 || len(grouped["meta-anticheat"]) != 1 {
		t.Fatalf("grouping by plugin = %v", grouped)
	}

	if _, err := db.GetPluginData(ctx, "meta-anticheat", "game", "game-1", "rating"); !errors.Is(err, ErrPluginDataNotFound) {
		t.Fatalf("namespace leaked between plugins: %v", err)
	}
	if _, err := db.GetPluginData(ctx, "meta-protondb", "game", "game-2", "rating"); !errors.Is(err, ErrPluginDataNotFound) {
		t.Fatalf("namespace leaked between entities: %v", err)
	}

	if err := db.PutPluginData(ctx, "meta-protondb", "game", "game-1", "rating", []byte("not json")); err == nil {
		t.Fatal("a value that is not JSON was accepted")
	}
	if err := db.PutPluginData(ctx, "", "game", "game-1", "rating", []byte(`1`)); err == nil {
		t.Fatal("a value without plugin_id was accepted")
	}

	if err := db.DeletePluginData(ctx, "meta-anticheat", "game", "game-1", "status"); err != nil {
		t.Fatal(err)
	}
	if err := db.DeletePluginDataForPlugin(ctx, "meta-protondb"); err != nil {
		t.Fatal(err)
	}
	grouped, err = db.PluginDataForEntity(ctx, "game", "game-1")
	if err != nil {
		t.Fatal(err)
	}
	if len(grouped) != 0 {
		t.Fatalf("removed data still shows up: %v", grouped)
	}
}
