package app

import (
	"context"
	"encoding/json"
	"testing"
	"time"

	gamemodel "github.com/playnux/core/game"
	"github.com/playnux/core/plugins/api"
)

type gameDataConsumerPlugin struct{ api pluginapi.GameDataAPI }

func (p *gameDataConsumerPlugin) Manifest() pluginapi.Manifest {
	return pluginapi.Manifest{
		APIVersion: pluginapi.SupportedAPIVersion,
		ID:         "aggregator",
		Name:       "Aggregator",
		Version:    "1.0.0",
		Kind:       pluginapi.KindUtility,
		DataFields: []pluginapi.PluginDataField{{
			Key: "steam_app", Entity: pluginapi.EntityGame, Label: "Steam App", Type: pluginapi.ValueJSON,
		}},
	}
}

func (p *gameDataConsumerPlugin) SetGameDataAPI(api pluginapi.GameDataAPI) { p.api = api }

func TestGameDataAPIInjectsAndMergesAcrossNamespaces(t *testing.T) {
	plugin := &gameDataConsumerPlugin{}
	core, err := newApp(":memory:", nil, nil, nil, []pluginapi.Plugin{plugin})
	if err != nil {
		t.Fatal(err)
	}
	defer core.Close()
	if plugin.api == nil {
		t.Fatal("Core did not inject the game-data API")
	}

	ctx := context.Background()
	game := &gamemodel.Game{ID: "game-1", GameID: "123", PluginID: "steam", Name: "Example"}
	if err := core.db.UpsertGames(ctx, []*gamemodel.Game{game}); err != nil {
		t.Fatal(err)
	}

	if _, err := plugin.api.AddGameData(ctx, game.ID, pluginapi.GameDataUpdate{
		Fields: map[string]json.RawMessage{"source": json.RawMessage(`"aggregator"`)},
		Game:   map[string]json.RawMessage{"description": json.RawMessage(`"from aggregator"`)},
		Plugins: map[string]pluginapi.PluginGameData{
			"protondb":  {Fields: map[string]json.RawMessage{"rating": json.RawMessage(`"gold"`)}},
			"anticheat": {Fields: map[string]json.RawMessage{"status": json.RawMessage(`"supported"`)}},
		},
	}); err != nil {
		t.Fatal(err)
	}
	if err := core.db.PutPluginData(ctx, "aggregator", "plugin", "", "api_key", []byte(`"secret"`)); err != nil {
		t.Fatal(err)
	}
	if _, err := core.AddGameData(ctx, game.ID, pluginapi.GameDataUpdate{Plugins: map[string]pluginapi.PluginGameData{
		"aggregator": {Fields: map[string]json.RawMessage{
			"steam_app": json.RawMessage(`{"app_id":"456","name":"Linked game"}`),
		}},
	}}); err != nil {
		t.Fatal(err)
	}

	if _, err := plugin.api.AddGameData(ctx, game.ID, pluginapi.GameDataUpdate{
		Plugins: map[string]pluginapi.PluginGameData{
			"protondb": {Fields: map[string]json.RawMessage{"tier": json.RawMessage(`"playable"`)}},
		},
	}); err != nil {
		t.Fatal(err)
	}

	all, err := plugin.api.GetGameData(ctx, game.ID)
	if err != nil {
		t.Fatal(err)
	}
	if string(all.Game["description"]) != `"from aggregator"` {
		t.Fatalf("game field not saved: %s", all.Game["description"])
	}
	protonDB := all.Plugins["protondb"].Fields
	if string(protonDB["rating"]) != `"gold"` || string(protonDB["tier"]) != `"playable"` {
		t.Fatalf("partial update lost namespace data: %s", protonDB)
	}
	if string(all.Plugins["anticheat"].Fields["status"]) != `"supported"` {
		t.Fatalf("cross-namespace write missing: %+v", all.Plugins)
	}
	if string(all.Plugins["aggregator"].Fields["source"]) != `"aggregator"` {
		t.Fatalf("implicit caller namespace missing: %+v", all.Plugins)
	}
	var steamApp map[string]string
	if err := json.Unmarshal(all.Plugins["aggregator"].Fields["steam_app"], &steamApp); err != nil {
		t.Fatalf("declared game property missing from plugin data view: %v", err)
	}
	if steamApp["app_id"] != "456" {
		t.Fatalf("wrong linked Steam AppID in plugin data view: %+v", steamApp)
	}
	if _, leaked := all.Plugins["aggregator"].Fields["api_key"]; leaked {
		t.Fatal("plugin settings leaked into the game-data view")
	}

	selected, err := plugin.api.GetGameData(ctx, game.ID, "protondb")
	if err != nil {
		t.Fatal(err)
	}
	if len(selected.Plugins) != 1 || selected.Plugins["protondb"].Fields["rating"] == nil {
		t.Fatalf("selective read returned wrong namespaces: %+v", selected.Plugins)
	}
	aggregator, err := plugin.api.GetGameData(ctx, game.ID, "aggregator")
	if err != nil {
		t.Fatal(err)
	}
	if string(aggregator.Plugins["aggregator"].Fields["steam_app"]) == "" {
		t.Fatalf("selective read omitted declared game property: %+v", aggregator.Plugins)
	}
}

func TestGameDataAddReturnsUpdatedViewAndNullResetsFields(t *testing.T) {
	plugin := &gameDataConsumerPlugin{}
	core, err := newApp(":memory:", nil, nil, nil, []pluginapi.Plugin{plugin})
	if err != nil {
		t.Fatal(err)
	}
	defer core.Close()

	ctx := context.Background()
	game := &gamemodel.Game{ID: "game-reset", GameID: "124", PluginID: "steam", Name: "Example"}
	if err := core.db.UpsertGames(ctx, []*gamemodel.Game{game}); err != nil {
		t.Fatal(err)
	}
	expires := time.Now().UTC().Add(time.Hour).Truncate(time.Second)
	view, err := plugin.api.AddGameData(ctx, game.ID, pluginapi.GameDataUpdate{
		Fields: map[string]json.RawMessage{
			"rating": json.RawMessage(`"gold"`),
			"tier":   json.RawMessage(`"playable"`),
		},
		Game:      map[string]json.RawMessage{"description": json.RawMessage(`"first"`)},
		ExpiresAt: &expires,
	})
	if err != nil {
		t.Fatal(err)
	}
	if string(view.Game["description"]) != `"first"` {
		t.Fatalf("AddGameData did not return the updated game fields: %s", view.Game["description"])
	}
	if string(view.Plugins["aggregator"].Fields["rating"]) != `"gold"` ||
		string(view.Plugins["aggregator"].Fields["tier"]) != `"playable"` {
		t.Fatalf("AddGameData did not return the updated plugin fields: %+v", view.Plugins["aggregator"])
	}

	view, err = plugin.api.AddGameData(ctx, game.ID, pluginapi.GameDataUpdate{
		Fields: map[string]json.RawMessage{
			"rating": json.RawMessage(`"silver"`),
			"tier":   json.RawMessage(`null`),
		},
		Game: map[string]json.RawMessage{"description": json.RawMessage(`null`)},
	})
	if err != nil {
		t.Fatal(err)
	}
	group := view.Plugins["aggregator"]
	if string(group.Fields["rating"]) != `"silver"` {
		t.Fatalf("partial update did not change the sent field: %+v", group.Fields)
	}
	if _, exists := group.Fields["tier"]; exists {
		t.Fatalf("JSON null did not remove the plugin field: %+v", group.Fields)
	}
	if value := view.Game["description"]; value != nil && string(value) != `null` && string(value) != `""` {
		t.Fatalf("JSON null did not reset the game field: %s", value)
	}
	if group.ExpiresAt == nil || !group.ExpiresAt.Equal(expires) {
		t.Fatalf("omitted ExpiresAt did not preserve the stored expiry: %v", group.ExpiresAt)
	}
}

func TestSystemGameDataUpdateDoesNotCreatePluginNamespace(t *testing.T) {
	core, err := newApp(":memory:", nil, nil, nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer core.Close()

	ctx := context.Background()
	game := &gamemodel.Game{ID: "system-game-data", GameID: "125", PluginID: "steam", Name: "Example"}
	if err := core.db.UpsertGames(ctx, []*gamemodel.Game{game}); err != nil {
		t.Fatal(err)
	}

	view, err := core.AddGameData(ctx, game.ID, pluginapi.GameDataUpdate{
		Game: map[string]json.RawMessage{"description": json.RawMessage(`"system update"`)},
	})
	if err != nil {
		t.Fatalf("system game-field update failed: %v", err)
	}
	if string(view.Game["description"]) != `"system update"` {
		t.Fatalf("updated game field missing from response: %s", view.Game["description"])
	}
	if _, exists := view.Plugins[""]; exists {
		t.Fatalf("system game-field update created an empty plugin namespace: %+v", view.Plugins[""])
	}
	if len(view.Plugins) != 0 {
		t.Fatalf("system game-field update unexpectedly wrote plugin data: %+v", view.Plugins)
	}
}
