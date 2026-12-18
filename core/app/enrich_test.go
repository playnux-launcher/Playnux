package app

import (
	"context"
	"encoding/json"
	"errors"
	"testing"

	gamemodel "github.com/playnux/core/game"
	"github.com/playnux/core/metadata"
	"github.com/playnux/core/plugins/api"
)

type orderedMetadataState struct {
	fields  map[string]json.RawMessage
	calls   int
	failure error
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
