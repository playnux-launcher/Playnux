package database

import (
	"context"
	"encoding/json"
	"path/filepath"
	"testing"
	"time"

	gamemodel "github.com/playnux/core/game"
)

func TestMissingPluginGameIDsReturnsOnlyUncheckedGamesInSmallBatches(t *testing.T) {
	db, err := Open(filepath.Join(t.TempDir(), "playnux.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	ctx := context.Background()
	if err := db.UpsertGames(ctx, []*gamemodel.Game{
		{ID: "checked", GameID: "1", PluginID: "steam", Source: "Steam", Name: "Checked"},
		{ID: "missing", GameID: "2", PluginID: "steam", Source: "Steam", Name: "Missing"},
	}); err != nil {
		t.Fatal(err)
	}
	if err := db.SavePluginGameData(ctx, "igdb", "checked", map[string]json.RawMessage{}, time.Now(), nil); err != nil {
		t.Fatal(err)
	}
	ids, err := db.MissingPluginGameIDs(ctx, "igdb", 20)
	if err != nil || len(ids) != 1 || ids[0] != "missing" {
		t.Fatalf("missing IDs = %v, %v", ids, err)
	}
	if err := db.SavePluginGameData(ctx, "igdb", "missing", map[string]json.RawMessage{}, time.Now(), nil); err != nil {
		t.Fatal(err)
	}
	ids, err = db.MissingPluginGameIDs(ctx, "igdb", 20)
	if err != nil || len(ids) != 0 {
		t.Fatalf("checked games still queued: %v, %v", ids, err)
	}
}

func TestMissingPluginGameIDsCanAdvanceWithKeysetCursor(t *testing.T) {
	db, err := Open(filepath.Join(t.TempDir(), "playnux.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	ctx := context.Background()
	games := []*gamemodel.Game{
		{ID: "a", GameID: "1", PluginID: "steam", Source: "Steam", Name: "A"},
		{ID: "b", GameID: "2", PluginID: "steam", Source: "Steam", Name: "B"},
		{ID: "c", GameID: "3", PluginID: "steam", Source: "Steam", Name: "C"},
		{ID: "d", GameID: "4", PluginID: "steam", Source: "Steam", Name: "D"},
	}
	if err := db.UpsertGames(ctx, games); err != nil {
		t.Fatal(err)
	}
	first, err := db.MissingPluginGameIDsAfter(ctx, "igdb", "", 2)
	if err != nil || len(first) != 2 || first[0] != "a" || first[1] != "b" {
		t.Fatalf("first page = %v, %v", first, err)
	}
	second, err := db.MissingPluginGameIDsAfter(ctx, "igdb", first[len(first)-1], 2)
	if err != nil || len(second) != 2 || second[0] != "c" || second[1] != "d" {
		t.Fatalf("second page = %v, %v", second, err)
	}
}
