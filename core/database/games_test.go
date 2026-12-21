package database

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"path/filepath"
	"strconv"
	"testing"
	"time"

	gamemodel "github.com/playnux/core/game"
)

func TestListGamesAndGetGame(t *testing.T) {
	db, err := Open(filepath.Join(t.TempDir(), "playnux.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()

	ctx := context.Background()
	recent := time.Now().Add(-time.Hour)
	games := []*gamemodel.Game{
		{
			GameID:       "1",
			PluginID:     "steam",
			Source:       "Steam",
			Name:         "Zeta",
			IsInstalled:  true,
			Favorite:     true,
			Genres:       []string{"RPG"},
			Platforms:    []string{"PC (Linux)"},
			LastActivity: &recent,
		},
		{
			GameID:   "2",
			PluginID: "gog",
			Source:   "GOG",
			Name:     "Alpha",
			Hidden:   true,
		},
		{
			GameID:    "3",
			PluginID:  "epic",
			Source:    "Epic",
			Name:      "Beta",
			Platforms: []string{"PC (Windows)"},
		},
	}
	if err := db.UpsertGames(ctx, games); err != nil {
		t.Fatal(err)
	}

	all, err := db.ListGames(ctx, "all", 10)
	if err != nil {
		t.Fatal(err)
	}
	if len(all) != 2 || all[0].Name != "Beta" || all[1].Name != "Zeta" {
		t.Fatalf("list = %+v", all)
	}

	installed, err := db.ListGames(ctx, "installed", 10)
	if err != nil {
		t.Fatal(err)
	}
	if len(installed) != 1 || installed[0].Name != "Zeta" {
		t.Fatalf("installed = %+v", installed)
	}

	favorites, err := db.ListGames(ctx, "favorites", 10)
	if err != nil {
		t.Fatal(err)
	}
	if len(favorites) != 1 || favorites[0].GameID != "1" {
		t.Fatalf("favorites = %+v", favorites)
	}
	if got := favorites[0].Genres; len(got) != 1 || got[0] != "RPG" {
		t.Fatalf("genres not decoded: %v", got)
	}

	recentGames, err := db.ListGames(ctx, "recent", 10)
	if err != nil {
		t.Fatal(err)
	}
	if len(recentGames) != 1 || recentGames[0].GameID != "1" {
		t.Fatalf("recent = %+v", recentGames)
	}

	found, err := db.SearchGames(ctx, "Zeta", 10)
	if err != nil {
		t.Fatal(err)
	}
	if len(found) != 1 || found[0].Name != "Zeta" || !found[0].IsInstalled {
		t.Fatalf("search = %+v", found)
	}

	game, err := db.GetGame(ctx, games[2].ID)
	if err != nil {
		t.Fatal(err)
	}
	if game.Name != "Beta" || game.PluginID != "epic" {
		t.Fatalf("detail = %+v", game)
	}
	if _, err := db.GetGame(ctx, "missing"); !errors.Is(err, ErrGameNotFound) {
		t.Fatalf("expected ErrGameNotFound, got %v", err)
	}
}

func TestListGamesWithoutLimitAndSearchHidden(t *testing.T) {
	db, err := Open(":memory:")
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	ctx := context.Background()

	games := make([]*gamemodel.Game, 0, 1005)
	for index := 0; index < 1003; index++ {
		games = append(games, &gamemodel.Game{
			GameID:   "bulk-" + strconv.Itoa(index),
			PluginID: "steam",
			Source:   "Steam",
			Name:     fmt.Sprintf("Bulk %04d", index),
		})
	}
	games = append(games,
		&gamemodel.Game{GameID: "visible-zeta", PluginID: "steam", Source: "Steam", Name: "Zeta Visible"},
		&gamemodel.Game{GameID: "hidden-zeta", PluginID: "steam", Source: "Steam", Name: "Zeta Hidden", Hidden: true},
	)
	if err := db.UpsertGames(ctx, games); err != nil {
		t.Fatal(err)
	}

	all, err := db.ListGames(ctx, "all", 0)
	if err != nil || len(all) != 1004 {
		t.Fatalf("ListGames(all, 0) = %d games, error = %v", len(all), err)
	}
	limited, err := db.ListGames(ctx, "all", 10)
	if err != nil || len(limited) != 10 {
		t.Fatalf("ListGames(all, 10) = %d games, error = %v", len(limited), err)
	}

	visible, err := db.SearchGames(ctx, "Zeta", 0)
	if err != nil || len(visible) != 1 || visible[0].Name != "Zeta Visible" {
		t.Fatalf("SearchGames = %+v, error = %v", visible, err)
	}
	hidden, err := db.SearchGamesIn(ctx, "Zeta", true, 0)
	if err != nil || len(hidden) != 1 || hidden[0].Name != "Zeta Hidden" {
		t.Fatalf("SearchGamesIn hidden = %+v, error = %v", hidden, err)
	}
}

func TestStoreMetadataNamedIDs(t *testing.T) {
	db, err := Open(":memory:")
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	ctx := context.Background()

	if err := db.UpsertStoreGames(ctx, []*gamemodel.Game{
		{GameID: "named", PluginID: "steam", Source: "Steam", Name: "Named"},
		{GameID: "unnamed", PluginID: "steam", Source: "Steam", Description: "only description"},
		{GameID: "other", PluginID: "gog", Source: "GOG", Name: "Other"},
	}); err != nil {
		t.Fatal(err)
	}
	ids, err := db.StoreMetadataNamedIDs(ctx, "steam")
	if err != nil || len(ids) != 1 || !ids["named"] {
		t.Fatalf("StoreMetadataNamedIDs = %v, error = %v", ids, err)
	}
}

func TestUpsertPreservesLocallyEditedGameName(t *testing.T) {
	db, err := Open(":memory:")
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	ctx := context.Background()

	game := &gamemodel.Game{
		GameID:   "rom:/roms/mario-kart-8-deluxe.nsp[0100152000022000][v0]",
		PluginID: "emulation", Source: "Emulation",
		Name:        "Mario Kart 8 Deluxe [0100152000022000][v0]",
		SortingName: "Mario Kart 8 Deluxe [0100152000022000][v0]",
	}
	if err := db.UpsertGames(ctx, []*gamemodel.Game{game}); err != nil {
		t.Fatal(err)
	}
	if err := db.UpdateGameDataFields(ctx, game.ID, map[string]json.RawMessage{
		"name":         json.RawMessage(`"Mario Kart 8 Deluxe"`),
		"sorting_name": json.RawMessage(`"Mario Kart 8 Deluxe"`),
	}); err != nil {
		t.Fatal(err)
	}

	// A local provider rescan reports its filename-derived title again. The
	// persisted user edit must remain authoritative for this existing game.
	if err := db.UpsertGames(ctx, []*gamemodel.Game{{
		GameID: game.GameID, PluginID: game.PluginID, Source: game.Source,
		Name:        "Mario Kart 8 Deluxe [0100152000022000][v0]",
		SortingName: "Mario Kart 8 Deluxe [0100152000022000][v0]",
	}}); err != nil {
		t.Fatal(err)
	}
	got, err := db.GetGame(ctx, game.ID)
	if err != nil {
		t.Fatal(err)
	}
	if got.Name != "Mario Kart 8 Deluxe" || got.SortingName != "Mario Kart 8 Deluxe" {
		t.Fatalf("rescan restored filename title: name=%q sorting_name=%q", got.Name, got.SortingName)
	}
}

func TestUpdateGameDataFieldsFavoriteOnly(t *testing.T) {
	db, err := Open(filepath.Join(t.TempDir(), "playnux.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()

	ctx := context.Background()
	game := &gamemodel.Game{GameID: "favorite-1", PluginID: "steam", Source: "Steam", Name: "Favorite test", Description: "Keep metadata", Playtime: 900}
	if err := db.UpsertGames(ctx, []*gamemodel.Game{game}); err != nil {
		t.Fatal(err)
	}
	if err := db.UpdateGameDataFields(ctx, game.ID, map[string]json.RawMessage{"favorite": json.RawMessage(`true`)}); err != nil {
		t.Fatal(err)
	}
	updated, err := db.GetGame(ctx, game.ID)
	if err != nil {
		t.Fatal(err)
	}
	if !updated.Favorite || updated.Description != game.Description || updated.Playtime != game.Playtime {
		t.Fatalf("favorite update changed unexpected fields: %+v", updated)
	}
	if err := db.UpdateGameDataFields(ctx, game.ID, map[string]json.RawMessage{"favorite": json.RawMessage(`false`)}); err != nil {
		t.Fatal(err)
	}
	updated, err = db.GetGame(ctx, game.ID)
	if err != nil {
		t.Fatal(err)
	}
	if updated.Favorite {
		t.Fatalf("favorite = %t, want false", updated.Favorite)
	}
	if err := db.UpdateGameDataFields(ctx, "missing", map[string]json.RawMessage{"favorite": json.RawMessage(`true`)}); !errors.Is(err, ErrGameNotFound) {
		t.Fatalf("missing game error = %v, want ErrGameNotFound", err)
	}
}
