package database

import (
	"context"
	"errors"
	"path/filepath"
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

func TestSetGameFavoritePersistsOnlyTheFavoriteFlag(t *testing.T) {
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
	if err := db.SetGameFavorite(ctx, game.ID, true); err != nil {
		t.Fatal(err)
	}
	updated, err := db.GetGame(ctx, game.ID)
	if err != nil {
		t.Fatal(err)
	}
	if !updated.Favorite || updated.Description != game.Description || updated.Playtime != game.Playtime {
		t.Fatalf("favorite update changed unexpected fields: %+v", updated)
	}
	if err := db.SetGameFavorite(ctx, game.ID, false); err != nil {
		t.Fatal(err)
	}
	updated, err = db.GetGame(ctx, game.ID)
	if err != nil {
		t.Fatal(err)
	}
	if updated.Favorite {
		t.Fatalf("favorite = %t, want false", updated.Favorite)
	}
	if err := db.SetGameFavorite(ctx, "missing", true); !errors.Is(err, ErrGameNotFound) {
		t.Fatalf("missing game error = %v, want ErrGameNotFound", err)
	}
}
