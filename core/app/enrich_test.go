package app

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"testing"

	gamemodel "github.com/playnux/core/game"
	"github.com/playnux/core/metadata"
	"github.com/playnux/core/plugins/api"
	store "github.com/playnux/core/sources/contracts"
)

type orderedMetadataState struct {
	fields      map[string]json.RawMessage
	calls       int
	failure     error
	queriedName string
}

type orderedMetadataPlugin struct {
	state  *orderedMetadataState
	api    pluginapi.GameDataAPI
	id     string
	fields []string
}

func (p *orderedMetadataPlugin) Manifest() pluginapi.Manifest {
	declared := make([]pluginapi.PluginDataField, 0, len(p.fields))
	for _, key := range p.fields {
		declared = append(declared, pluginapi.PluginDataField{
			Key: key, Entity: pluginapi.EntityGame, Label: key, Type: pluginapi.ValueText,
		})
	}
	return pluginapi.Manifest{
		APIVersion: pluginapi.SupportedAPIVersion,
		ID:         p.id,
		Name:       p.id,
		Version:    "1.0.0",
		Kind:       pluginapi.KindMetadata,
		DataFields: declared,
	}
}

func (p *orderedMetadataPlugin) WithSettings(map[string]string) pluginapi.Plugin {
	return &orderedMetadataPlugin{state: p.state, id: p.id, fields: p.fields}
}

func (*orderedMetadataPlugin) Configured() bool { return true }

func (p *orderedMetadataPlugin) SetGameDataAPI(api pluginapi.GameDataAPI) { p.api = api }

func (p *orderedMetadataPlugin) RefreshGameData(ctx context.Context, gameID string) error {
	p.state.calls++
	if data, err := p.api.GetGameData(ctx, gameID, "game"); err == nil {
		_ = json.Unmarshal(data.Game["name"], &p.state.queriedName)
	}
	if p.state.failure != nil {
		return p.state.failure
	}
	patch := make(map[string]json.RawMessage, len(p.state.fields))
	for key, value := range p.state.fields {
		patch[key] = append(json.RawMessage(nil), value...)
	}
	_, err := p.api.AddGameData(ctx, gameID, pluginapi.GameDataUpdate{Game: patch})
	return err
}

func TestEnrichGameContinuesAfterProviderFailure(t *testing.T) {
	first := &orderedMetadataPlugin{
		id: "broken", fields: []string{"description"},
		state: &orderedMetadataState{failure: errors.New("provider unavailable")},
	}
	second := &orderedMetadataPlugin{
		id: "fallback", fields: []string{"description"},
		state: &orderedMetadataState{fields: map[string]json.RawMessage{"description": json.RawMessage(`"filled by fallback"`)}},
	}
	core, err := newApp(":memory:", nil, nil, nil, []pluginapi.Plugin{first, second})
	if err != nil {
		t.Fatal(err)
	}
	defer core.Close()
	ctx := context.Background()
	game := &gamemodel.Game{ID: "fallback-game", GameID: "10", PluginID: "steam", Name: "Sonic"}
	if err := core.db.UpsertGames(ctx, []*gamemodel.Game{game}); err != nil {
		t.Fatal(err)
	}

	got, err := core.EnrichGameUsingPolicy(ctx, game.ID, MetadataPolicy{
		Sources: []string{"broken", "fallback"}, Mode: metadata.ModeMissing,
	})
	if err != nil {
		t.Fatal(err)
	}
	if got.Description != "filled by fallback" || first.state.calls != 1 || second.state.calls != 1 {
		t.Fatalf("fallback result=%+v, calls=%d/%d", got, first.state.calls, second.state.calls)
	}
	if _, disabled := core.pluginDisabled("broken"); !disabled {
		t.Fatal("failed provider should be disabled")
	}
}

func TestRejectedArtworkCandidateDoesNotDisableMetadataProvider(t *testing.T) {
	first := &orderedMetadataPlugin{
		id: "steamgriddb", fields: []string{"description"},
		state: &orderedMetadataState{failure: fmt.Errorf("logo_image: %w", pluginapi.ErrArtworkRejected)},
	}
	second := &orderedMetadataPlugin{
		id: "fallback", fields: []string{"description"},
		state: &orderedMetadataState{fields: map[string]json.RawMessage{"description": json.RawMessage(`"filled by fallback"`)}},
	}
	core, err := newApp(":memory:", nil, nil, nil, []pluginapi.Plugin{first, second})
	if err != nil {
		t.Fatal(err)
	}
	defer core.Close()
	ctx := context.Background()
	game := &gamemodel.Game{ID: "artwork-rejected", GameID: "10", PluginID: "steam", Name: "Sonic"}
	if err := core.db.UpsertGames(ctx, []*gamemodel.Game{game}); err != nil {
		t.Fatal(err)
	}

	got, err := core.EnrichGameUsingPolicy(ctx, game.ID, MetadataPolicy{
		Sources: []string{"steamgriddb", "fallback"}, Mode: metadata.ModeMissing,
	})
	if err != nil {
		t.Fatal(err)
	}
	if got.Description != "filled by fallback" || first.state.calls != 1 || second.state.calls != 1 {
		t.Fatalf("fallback result=%+v, calls=%d/%d", got, first.state.calls, second.state.calls)
	}
	if _, disabled := core.pluginDisabled("steamgriddb"); disabled {
		t.Fatal("rejected artwork candidate disabled SteamGridDB")
	}
}

func TestEnrichReplaceKeepsOldMetadataWhenAllProvidersFail(t *testing.T) {
	provider := &orderedMetadataPlugin{
		id: "broken", fields: []string{"description"},
		state: &orderedMetadataState{failure: errors.New("provider unavailable")},
	}
	core, err := newApp(":memory:", nil, nil, nil, []pluginapi.Plugin{provider})
	if err != nil {
		t.Fatal(err)
	}
	defer core.Close()
	ctx := context.Background()
	game := &gamemodel.Game{ID: "replace-fallback", GameID: "11", PluginID: "steam", Name: "Sonic", Description: "keep this"}
	if err := core.db.UpsertGames(ctx, []*gamemodel.Game{game}); err != nil {
		t.Fatal(err)
	}

	got, err := core.EnrichGameUsingPolicy(ctx, game.ID, MetadataPolicy{
		Sources: []string{"broken"}, Mode: metadata.ModeReplace,
	})
	if err != nil {
		t.Fatal(err)
	}
	if got.Description != "keep this" {
		t.Fatalf("failed replacement erased previous metadata: %+v", got)
	}
}

func TestEnrichGameFollowsPriorityAndOnlyFillsMissingFields(t *testing.T) {
	first := &orderedMetadataPlugin{
		id: "first", fields: []string{"description", "cover_image", "release_year"},
		state: &orderedMetadataState{fields: map[string]json.RawMessage{
			"description":  json.RawMessage(`"from first"`),
			"cover_image":  json.RawMessage(`"/artwork/first.webp"`),
			"release_year": json.RawMessage(`2007`),
		}},
	}
	second := &orderedMetadataPlugin{
		id: "second", fields: []string{"description", "genres"},
		state: &orderedMetadataState{fields: map[string]json.RawMessage{
			"description": json.RawMessage(`"from second"`),
			"genres":      json.RawMessage(` ["Action"] `),
		}},
	}
	core, err := newApp(":memory:", nil, nil, nil, []pluginapi.Plugin{first, second})
	if err != nil {
		t.Fatal(err)
	}
	defer core.Close()
	ctx := context.Background()
	game := &gamemodel.Game{ID: "sonic", GameID: "1", PluginID: "steam", Name: "Sonic"}
	if err := core.db.UpsertGames(ctx, []*gamemodel.Game{game}); err != nil {
		t.Fatal(err)
	}

	got, err := core.EnrichGameUsingPolicy(ctx, game.ID, MetadataPolicy{
		Sources: []string{"first", "second"}, Mode: metadata.ModeMissing,
	})
	if err != nil {
		t.Fatal(err)
	}
	if first.state.calls != 1 || second.state.calls != 1 {
		t.Fatalf("provider calls = %d, %d; want one each", first.state.calls, second.state.calls)
	}
	if got.Description != "from first" || got.CoverImage != "/artwork/first.webp" || got.ReleaseYear != 2007 || len(got.Genres) != 1 || got.Genres[0] != "Action" {
		t.Fatalf("priority fill result = %+v", got)
	}
}

func TestEnrichGameSkipsProviderWithoutMissingDeclaredFields(t *testing.T) {
	provider := &orderedMetadataPlugin{
		id: "description-only", fields: []string{"description"},
		state: &orderedMetadataState{fields: map[string]json.RawMessage{
			"description": json.RawMessage(`"replacement"`),
		}},
	}
	core, err := newApp(":memory:", nil, nil, nil, []pluginapi.Plugin{provider})
	if err != nil {
		t.Fatal(err)
	}
	defer core.Close()
	ctx := context.Background()
	game := &gamemodel.Game{ID: "complete", GameID: "2", PluginID: "steam", Name: "Sonic", Description: "keep"}
	if err := core.db.UpsertGames(ctx, []*gamemodel.Game{game}); err != nil {
		t.Fatal(err)
	}
	got, err := core.EnrichGameUsingPolicy(ctx, game.ID, MetadataPolicy{
		Sources: []string{"description-only"}, Mode: metadata.ModeMissing,
	})
	if err != nil {
		t.Fatal(err)
	}
	if provider.state.calls != 0 || got.Description != "keep" {
		t.Fatalf("provider should be skipped and existing metadata preserved: calls=%d game=%+v", provider.state.calls, got)
	}
}

func TestMetadataNotFoundDoesNotRestoreROMFilenameOverEditedTitle(t *testing.T) {
	provider := &orderedMetadataPlugin{
		id: "igdb", fields: []string{"name", "sorting_name", "description"},
		state: &orderedMetadataState{failure: pluginapi.ErrMetadataNotFound},
	}
	core, err := newApp(":memory:", nil, nil, nil, []pluginapi.Plugin{provider})
	if err != nil {
		t.Fatal(err)
	}
	defer core.Close()
	ctx := context.Background()
	game := &gamemodel.Game{
		ID: "mario-kart-rom", GameID: "rom:/roms/Mario Kart 8 Deluxe [0100152000022000][v0].nsp",
		PluginID: "emulation", Source: "Emulation",
		Name: "Mario Kart 8 Deluxe", SortingName: "Mario Kart 8 Deluxe",
	}
	if err := core.db.UpsertGames(ctx, []*gamemodel.Game{game}); err != nil {
		t.Fatal(err)
	}

	got, err := core.EnrichGameUsingPolicy(ctx, game.ID, MetadataPolicy{
		Sources: []string{"igdb"}, Mode: metadata.ModeMissing,
	})
	if err != nil {
		t.Fatal(err)
	}
	if provider.state.calls != 1 || got.Name != "Mario Kart 8 Deluxe" || got.SortingName != "Mario Kart 8 Deluxe" {
		t.Fatalf("not-found refresh changed edited title: calls=%d name=%q sorting_name=%q", provider.state.calls, got.Name, got.SortingName)
	}
}

func TestStoreSnapshotFromLocalProviderDoesNotOverrideEditedTitle(t *testing.T) {
	provider := &orderedMetadataPlugin{
		id: "igdb", fields: []string{"name", "sorting_name", "description"},
		state: &orderedMetadataState{failure: pluginapi.ErrMetadataNotFound},
	}
	local := &fakeEmulationProvider{}
	core, err := newApp(":memory:", nil, nil, []store.StoreProvider{local}, []pluginapi.Plugin{provider})
	if err != nil {
		t.Fatal(err)
	}
	defer core.Close()
	ctx := context.Background()
	game := &gamemodel.Game{ID: "mario-kart-rom", GameID: "rom:/roms/Mario Kart 8 Deluxe [0100152000022000][v0].nsp", PluginID: "emulation", Source: "Emulation", Name: "Mario Kart 8 Deluxe [0100152000022000][v0]", SortingName: "Mario Kart 8 Deluxe [0100152000022000][v0]"}
	if err := core.db.UpsertStoreGames(ctx, []*gamemodel.Game{game}); err != nil {
		t.Fatal(err)
	}
	if err := core.db.UpdateGameDataFields(ctx, game.ID, map[string]json.RawMessage{
		"name":         json.RawMessage(`"Mario Kart 8 Deluxe"`),
		"sorting_name": json.RawMessage(`"Mario Kart 8 Deluxe"`),
	}); err != nil {
		t.Fatal(err)
	}
	snapshot, err := core.db.StoreMetadata(ctx, "emulation", game.GameID)
	if err != nil {
		t.Fatal(err)
	}
	if snapshot == nil || snapshot.Name != "Mario Kart 8 Deluxe [0100152000022000][v0]" {
		t.Fatalf("snapshot did not preserve raw ROM title: %+v", snapshot)
	}
	if _, err := core.EnrichGameUsingPolicy(ctx, game.ID, MetadataPolicy{Sources: []string{metadata.SourceStore, "igdb"}, Mode: metadata.ModeMissing}); err != nil {
		t.Fatal(err)
	}
	got, err := core.db.GetGame(ctx, game.ID)
	if err != nil {
		t.Fatal(err)
	}
	if got.Name != "Mario Kart 8 Deluxe" || provider.state.queriedName != got.Name {
		t.Fatalf("name=%q provider queried=%q", got.Name, provider.state.queriedName)
	}
}

func TestEnrichGameReplaceClearsOnlyManagedFieldsBeforePriorityFill(t *testing.T) {
	first := &orderedMetadataPlugin{
		id: "first", fields: []string{"description", "cover_image", "release_year"},
		state: &orderedMetadataState{fields: map[string]json.RawMessage{
			"description":  json.RawMessage(`"new description"`),
			"cover_image":  json.RawMessage(`"/artwork/new.webp"`),
			"release_year": json.RawMessage(`2007`),
		}},
	}
	second := &orderedMetadataPlugin{
		id: "second", fields: []string{"description", "genres"},
		state: &orderedMetadataState{fields: map[string]json.RawMessage{
			"description": json.RawMessage(`"lower priority"`),
			"genres":      json.RawMessage(` ["Platform"] `),
		}},
	}
	core, err := newApp(":memory:", nil, nil, nil, []pluginapi.Plugin{first, second})
	if err != nil {
		t.Fatal(err)
	}
	defer core.Close()
	ctx := context.Background()
	userScore := 90
	game := &gamemodel.Game{
		ID: "replace", GameID: "3", PluginID: "steam", Name: "Sonic",
		Description: "old description", CoverImage: "old cover", ReleaseYear: 1990, Playtime: 120,
		Favorite: true, UserScore: &userScore,
	}
	if err := core.db.UpsertGames(ctx, []*gamemodel.Game{game}); err != nil {
		t.Fatal(err)
	}

	got, err := core.EnrichGameUsingPolicy(ctx, game.ID, MetadataPolicy{
		Sources: []string{"first", "second"}, Mode: metadata.ModeReplace,
	})
	if err != nil {
		t.Fatal(err)
	}
	if first.state.calls != 1 || second.state.calls != 1 {
		t.Fatalf("provider calls = %d, %d; want one each", first.state.calls, second.state.calls)
	}
	if got.Description != "new description" || got.CoverImage != "/artwork/new.webp" || got.ReleaseYear != 2007 || len(got.Genres) != 1 || got.Genres[0] != "Platform" {
		t.Fatalf("replace result = %+v", got)
	}
	if got.Name != "Sonic" || got.Playtime != 120 || !got.Favorite || got.UserScore == nil || *got.UserScore != userScore {
		t.Fatalf("replace cleared identity/user state: %+v", got)
	}
}

func TestMetadataPolicyFiltersSourcesMissingFromCurrentPluginSet(t *testing.T) {
	core, err := newApp(":memory:", nil, nil, nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer core.Close()
	ctx := context.Background()
	if err := core.db.SetSetting(ctx, metadataPolicyKey, `{"automatic":true,"sources":["store","steamgriddb","store","igdb"],"mode":"missing"}`); err != nil {
		t.Fatal(err)
	}

	policy, err := core.MetadataPolicy(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if len(policy.Sources) != 1 || policy.Sources[0] != metadata.SourceStore {
		t.Fatalf("effective sources = %#v, want only built-in store", policy.Sources)
	}
	// The stored preference remains intact so installing a previously absent
	// metadata plugin can restore its configured priority later.
	raw, err := core.db.GetSetting(ctx, metadataPolicyKey)
	if err != nil {
		t.Fatal(err)
	}
	if raw != `{"automatic":true,"sources":["store","steamgriddb","store","igdb"],"mode":"missing"}` {
		t.Fatalf("saved policy was changed while sanitizing: %s", raw)
	}
}
