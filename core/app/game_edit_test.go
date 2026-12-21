package app

import (
	"context"
	"encoding/json"
	"testing"
	"time"

	gamemodel "github.com/playnux/core/game"
	pluginapi "github.com/playnux/core/plugins/api"
)

func rawGameDataField(value any) json.RawMessage {
	raw, _ := json.Marshal(value)
	return raw
}

func decodeGameData(t *testing.T, data pluginapi.GameData) *gamemodel.Game {
	t.Helper()
	raw, err := json.Marshal(data.Game)
	if err != nil {
		t.Fatal(err)
	}
	var game gamemodel.Game
	if err := json.Unmarshal(raw, &game); err != nil {
		t.Fatal(err)
	}
	return &game
}

func TestAddGameDataNormalizesAndClearsFields(t *testing.T) {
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
	view, err := core.AddGameData(ctx, original.ID, pluginapi.GameDataUpdate{Game: map[string]json.RawMessage{
		"name":         rawGameDataField("  Hollow   Knight  "),
		"description":  rawGameDataField("  new synopsis  "),
		"release_date": rawGameDataField("2017-02-24"),
		"genres":       rawGameDataField([]string{"Action", " action ", ""}),
		"platforms":    rawGameDataField([]string{"PC (Windows)", "Linux"}),
		"tags":         rawGameDataField([]string{"Metroidvania"}),
		"critic_score": rawGameDataField(critic),
	}})
	if err != nil {
		t.Fatal(err)
	}
	updated := decodeGameData(t, view)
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

	if _, err := core.AddGameData(ctx, original.ID, pluginapi.GameDataUpdate{Game: map[string]json.RawMessage{
		"name": rawGameDataField(""),
	}}); err == nil {
		t.Fatal("expected an error for an empty name")
	}
	if _, err := core.AddGameData(ctx, original.ID, pluginapi.GameDataUpdate{Game: map[string]json.RawMessage{
		"release_date": rawGameDataField("24/02/2017"),
	}}); err == nil {
		t.Fatal("expected an error for an invalid release date")
	}
	if _, err := core.AddGameData(ctx, original.ID, pluginapi.GameDataUpdate{Game: map[string]json.RawMessage{
		"trailer_url": rawGameDataField("ftp://example.com/trailer.mp4"),
	}}); err == nil {
		t.Fatal("expected an error for an invalid trailer URL")
	}
}

func TestAddGameDataPartialUpdatePreservesAndClearsFields(t *testing.T) {
	ctx := context.Background()
	core, err := NewWithProviders(":memory:", nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer core.Close()

	lastPlayed := time.Date(2026, 1, 2, 3, 4, 5, 0, time.UTC)
	release := time.Date(2020, 5, 6, 0, 0, 0, 0, time.UTC)
	critic := 80
	original := &gamemodel.Game{
		GameID: "partial", Source: "Steam", PluginID: "steam", Name: "Original",
		Description: "Keep description", Playtime: 1234, Platforms: []string{"Linux"},
		TrailerURL: "https://example.com/trailer.mp4", CriticScore: &critic,
		ReleaseDate: &release, LastActivity: &lastPlayed, Favorite: false, Hidden: false,
	}
	if err := core.db.UpsertGames(ctx, []*gamemodel.Game{original}); err != nil {
		t.Fatal(err)
	}
	expires := time.Now().UTC().Add(time.Hour).Truncate(time.Second)
	if _, err := core.AddGameData(ctx, original.ID, pluginapi.GameDataUpdate{
		Plugins: map[string]pluginapi.PluginGameData{
			"protondb": {
				Fields:    map[string]json.RawMessage{"tier": rawGameDataField("gold")},
				ExpiresAt: &expires,
			},
		},
	}); err != nil {
		t.Fatal(err)
	}

	view, err := core.AddGameData(ctx, original.ID, pluginapi.GameDataUpdate{Game: map[string]json.RawMessage{
		"favorite": rawGameDataField(true),
	}})
	if err != nil {
		t.Fatal(err)
	}
	updated := decodeGameData(t, view)
	if !updated.Favorite || updated.Name != "Original" || updated.Description != "Keep description" ||
		updated.Playtime != 1234 || len(updated.Platforms) != 1 || updated.TrailerURL == "" ||
		updated.CriticScore == nil || *updated.CriticScore != 80 {
		t.Fatalf("partial favorite update changed other fields: %+v", updated)
	}
	proton := view.Plugins["protondb"]
	if string(proton.Fields["tier"]) != `"gold"` || proton.ExpiresAt == nil || !proton.ExpiresAt.Equal(expires) {
		t.Fatalf("partial update lost plugin namespace or expiry: %+v", proton)
	}

	view, err = core.AddGameData(ctx, original.ID, pluginapi.GameDataUpdate{Game: map[string]json.RawMessage{
		"hidden":        rawGameDataField(true),
		"release_date":  json.RawMessage("null"),
		"last_activity": json.RawMessage("null"),
		"critic_score":  rawGameDataField(150),
		"genres":        json.RawMessage("null"),
	}})
	if err != nil {
		t.Fatal(err)
	}
	updated = decodeGameData(t, view)
	if !updated.Favorite || !updated.Hidden || updated.Name != "Original" || updated.Description != "Keep description" {
		t.Fatalf("clearing update changed unexpected fields: %+v", updated)
	}
	if updated.ReleaseDate != nil || updated.ReleaseYear != 0 || updated.LastActivity != nil || updated.CriticScore != nil {
		t.Fatalf("nullable fields were not cleared: %+v", updated)
	}
	if len(updated.Genres) != 0 {
		t.Fatalf("genres = %v, want empty", updated.Genres)
	}
}
