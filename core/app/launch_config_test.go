package app

import (
	"context"
	"encoding/json"
	"testing"

	gamemodel "github.com/playnux/core/game"
	pluginapi "github.com/playnux/core/plugins/api"
)

type launchConfigPlugin struct{ api pluginapi.GameDataAPI }

func (*launchConfigPlugin) Manifest() pluginapi.Manifest {
	return pluginapi.Manifest{
		APIVersion: pluginapi.SupportedAPIVersion,
		ID:         "compat-test", Name: "Compatibility test", Version: "1.0.0",
		Kind: pluginapi.KindCompatibility,
	}
}
func (p *launchConfigPlugin) SetGameDataAPI(api pluginapi.GameDataAPI) { p.api = api }

func TestGameLaunchReadsAndUpdatesSavedConfigurationWithoutLaunching(t *testing.T) {
	plugin := &launchConfigPlugin{}
	core, err := newApp(":memory:", nil, nil, nil, []pluginapi.Plugin{plugin})
	if err != nil {
		t.Fatal(err)
	}
	defer core.Close()
	if plugin.api == nil {
		t.Fatal("Core did not inject the game data/launch API")
	}
	ctx := context.Background()
	game := &gamemodel.Game{ID: "launch-game", GameID: "77", PluginID: "steam", Name: "Example"}
	if err := core.db.UpsertGames(ctx, []*gamemodel.Game{game}); err != nil {
		t.Fatal(err)
	}

	empty, err := plugin.api.GetGameLaunch(ctx, game.ID)
	if err != nil {
		t.Fatal(err)
	}
	if empty.Command != "" {
		t.Fatalf("new game should have no saved command override: %+v", empty)
	}

	command := `env STEAM_COMPAT_DATA_PATH="/home/user/.config/playnux/prefix" /opt/Proton/proton run "/games/Code Vein.exe" -safe`
	view, err := plugin.api.AddGameLaunch(ctx, game.ID, pluginapi.GameLaunchUpdate{
		Command: &command,
		Game: map[string]json.RawMessage{
			"executable":        json.RawMessage(`"/games/title.exe"`),
			"arguments":         json.RawMessage(`[` + `"-safe"` + `]`),
			"working_directory": json.RawMessage(`"/games"`),
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	if view.Command != command {
		t.Fatalf("saved command = %q", view.Command)
	}
	if string(view.Game["executable"]) != `"/games/title.exe"` ||
		string(view.Game["arguments"]) != `["-safe"]` ||
		string(view.Game["working_directory"]) != `"/games"` {
		t.Fatalf("saved launch game fields = %+v", view.Game)
	}

	// Plugin settings are ordinary game data, separate from the executable
	// command override stored by GameLaunch.
	data, err := plugin.api.AddGameData(ctx, game.ID, pluginapi.GameDataUpdate{Fields: map[string]json.RawMessage{
		"mode": json.RawMessage(`"proton"`), "runner_path": json.RawMessage(`"/opt/Proton/proton"`),
	}})
	if err != nil {
		t.Fatal(err)
	}
	if string(data.Plugins["compat-test"].Fields["mode"]) != `"proton"` {
		t.Fatalf("plugin preferences were not saved as game data: %+v", data.Plugins)
	}

	clear := ""
	view, err = plugin.api.AddGameLaunch(ctx, game.ID, pluginapi.GameLaunchUpdate{
		Command: &clear,
		Game:    map[string]json.RawMessage{"executable": json.RawMessage(`null`)},
	})
	if err != nil {
		t.Fatal(err)
	}
	if view.Command != "" {
		t.Fatalf("empty command did not clear the override: %q", view.Command)
	}
	if value := view.Game["executable"]; value != nil && string(value) != `null` && string(value) != `""` {
		t.Fatalf("null did not reset executable: %s", value)
	}
	if string(view.Game["arguments"]) != `["-safe"]` || string(view.Game["working_directory"]) != `"/games"` {
		t.Fatalf("partial update lost launch game fields: %+v", view.Game)
	}
	data, err = plugin.api.GetGameData(ctx, game.ID, "compat-test")
	if err != nil {
		t.Fatal(err)
	}
	if string(data.Plugins["compat-test"].Fields["mode"]) != `"proton"` {
		t.Fatalf("clearing the launch override changed plugin settings: %+v", data.Plugins)
	}

	badField := "not-a-launch-field"
	if _, err := plugin.api.AddGameLaunch(ctx, game.ID, pluginapi.GameLaunchUpdate{
		Command: &command, Game: map[string]json.RawMessage{badField: json.RawMessage(`true`)},
	}); err == nil {
		t.Fatal("unknown game field was accepted")
	}
	unchanged, err := plugin.api.GetGameLaunch(ctx, game.ID)
	if err != nil {
		t.Fatal(err)
	}
	if unchanged.Command != "" {
		t.Fatalf("invalid game field partially saved command %q", unchanged.Command)
	}

	badCommand := `env "unterminated`
	if _, err := plugin.api.AddGameLaunch(ctx, game.ID, pluginapi.GameLaunchUpdate{Command: &badCommand}); err == nil {
		t.Fatal("malformed command was accepted")
	}
}
