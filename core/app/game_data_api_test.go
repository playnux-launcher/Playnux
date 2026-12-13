package app

import (
	"context"
	"encoding/json"
	"testing"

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

	if err := plugin.api.AddGameData(ctx, game.ID, pluginapi.GameDataUpdate{
		Fields: map[string]json.RawMessage{"source": json.RawMessage(`"aggregator"`)},
		Game:   map[string]json.RawMessage{"description": json.RawMessage(`"from aggregator"`)},
		Plugins: map[string]pluginapi.PluginGameData{
			"protondb":  {Fields: map[string]json.RawMessage{"rating": json.RawMessage(`"gold"`)}},
			"anticheat": {Fields: map[string]json.RawMessage{"status": json.RawMessage(`"supported"`)}},
		},
	}); err != nil {
		t.Fatal(err)
	}

	if err := plugin.api.AddGameData(ctx, game.ID, pluginapi.GameDataUpdate{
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

	selected, err := plugin.api.GetGameData(ctx, game.ID, "protondb")
	if err != nil {
		t.Fatal(err)
	}
	if len(selected.Plugins) != 1 || selected.Plugins["protondb"].Fields["rating"] == nil {
		t.Fatalf("selective read returned wrong namespaces: %+v", selected.Plugins)
	}
}
