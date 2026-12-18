package app

import (
	"context"
	"testing"

	gamemodel "github.com/playnux/core/game"
)

func TestSaveGameDetailsNormalizesAndClearsFields(t *testing.T) {
	ctx := context.Background()
	core, err := NewWithProviders(":memory:", nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer core.Close()

	original := &gamemodel.Game{
		GameID: "local", Source: "Manual", PluginID: "linux", Name: "Old name",
		Description: "old description", Platforms: []string{"PlayStation Vita"},
	}
	if err := core.db.UpsertGames(ctx, []*gamemodel.Game{original}); err != nil {
		t.Fatal(err)
	}
	critic := 92
	updated, err := core.SaveGameDetails(ctx, original.ID, GameEdit{
		Name: "  Hollow   Knight  ", Description: "  new synopsis  ", ReleaseDate: "2017-02-24",
		Genres: []string{"Action", " action ", ""}, Platforms: []string{"PC (Windows)", "Linux"},
		Tags: []string{"Metroidvania"}, CriticScore: &critic,
	})
	if err != nil {
		t.Fatal(err)
	}
	if updated.Name != "Hollow Knight" || updated.SortingName != "Hollow Knight" {
		t.Fatalf("name = %q / %q", updated.Name, updated.SortingName)
	}
	if updated.ReleaseYear != 2017 || updated.Description != "new synopsis" {
		t.Fatalf("metadata = %+v", updated)
	}
	if len(updated.Genres) != 1 || updated.Genres[0] != "Action" {
		t.Fatalf("genres = %v", updated.Genres)
	}
	if len(updated.Platforms) != 2 || updated.Platforms[0] != "PC (Windows)" {
		t.Fatalf("platforms = %v", updated.Platforms)
	}
	if updated.CriticScore == nil || *updated.CriticScore != 92 {
		t.Fatalf("score = %v", updated.CriticScore)
	}

	if _, err := core.SaveGameDetails(ctx, original.ID, GameEdit{Name: ""}); err == nil {
		t.Fatal("expected an error for an empty name")
	}
}
