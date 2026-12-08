package app

import (
	"context"
	"testing"

	"github.com/playnux/core/models"
	"github.com/playnux/core/pluginapi"
)

type compatibilityState struct {
	seen pluginapi.GameRef
}

type fakeCompatibilityPlugin struct {
	secret string
	value  map[string]any
	state  *compatibilityState
}

func (f *fakeCompatibilityPlugin) Manifest() pluginapi.Manifest {
	return pluginapi.Manifest{
		APIVersion:   pluginapi.SupportedAPIVersion,
		ID:           "fake-compat",
		Name:         "Fake compatibility",
		Version:      "1.0.0",
		Kind:         pluginapi.KindCompatibility,
		Capabilities: []pluginapi.Capability{pluginapi.CapabilityCompatibility},
		Settings: []pluginapi.SettingField{
			{Key: "token", Label: "Token", Type: pluginapi.SettingPassword, Required: true, Secret: true},
		},
		Slots: []pluginapi.Slot{{ID: "compatibility", Label: "Compatibility"}},
		DataFields: []pluginapi.PluginDataField{
			{Key: "info", Entity: pluginapi.EntityGame, Label: "Compatibility", Type: pluginapi.ValueText, Slot: "compatibility", Priority: 5},
		},
	}
}

func (f *fakeCompatibilityPlugin) WithSettings(settings map[string]string) pluginapi.CompatibilityPlugin {
	return &fakeCompatibilityPlugin{secret: settings["token"], value: f.value, state: f.state}
}

func (f *fakeCompatibilityPlugin) Configured() bool { return f.secret != "" }

func (f *fakeCompatibilityPlugin) Lookup(_ context.Context, game pluginapi.GameRef) (map[string]any, error) {
	if f.state != nil {
		f.state.seen = game
	}
	if game.PluginID != "steam" {
		return nil, nil
	}
	return f.value, nil
}

func TestCompatibilityBlocksComeFromRegisteredPlugins(t *testing.T) {
	state := &compatibilityState{}
	plugin := &fakeCompatibilityPlugin{value: map[string]any{"info": "works"}, state: state}
	core, err := newApp(":memory:", nil, nil, nil, []pluginapi.Plugin{plugin})
	if err != nil {
		t.Fatal(err)
	}
	defer core.Close()

	ctx := context.Background()
	game := &models.Game{ID: "game-1", GameID: "123", PluginID: "steam", Name: "Example", Platforms: []string{"linux"}}
	if err := core.db.UpsertGames(ctx, []*models.Game{game}); err != nil {
		t.Fatal(err)
	}

	result, err := core.GameCompatibility(ctx, game.ID)
	if err != nil {
		t.Fatal(err)
	}
	if len(result.Blocks) != 1 {
		t.Fatalf("blocks = %+v", result.Blocks)
	}
	block := result.Blocks[0]
	if block.PluginID != "fake-compat" || len(block.Fields) != 1 {
		t.Fatalf("unexpected block: %+v", block)
	}
	field := block.Fields[0]
	if field.Key != "info" || field.Slot != "compatibility" || field.Value != "works" {
		t.Fatalf("unexpected field: %+v", field)
	}
	if state.seen.GameID != "123" || state.seen.Name != "Example" {
		t.Fatalf("game handed to the plugin = %+v", state.seen)
	}
}

func TestPluginSettingsAreGenericAndKeepSecrets(t *testing.T) {
	core, err := newApp(":memory:", nil, nil, nil, []pluginapi.Plugin{&fakeMetadataPlugin{}})
	if err != nil {
		t.Fatal(err)
	}
	defer core.Close()
	ctx := context.Background()

	settings, err := core.PluginSettings(ctx, "fake-metadata")
	if err != nil {
		t.Fatal(err)
	}
	if settings.Configured || settings.Saved["api_key"] || len(settings.Plugin.Settings) != 1 {
		t.Fatalf("unexpected initial state: %+v", settings)
	}

	if err := core.SavePluginSettings(ctx, "fake-metadata", map[string]string{"api_key": "secret"}); err != nil {
		t.Fatal(err)
	}
	settings, err = core.PluginSettings(ctx, "fake-metadata")
	if err != nil {
		t.Fatal(err)
	}
	if !settings.Configured || !settings.Saved["api_key"] {
		t.Fatalf("settings not applied: %+v", settings)
	}
	if _, leaked := settings.Values["api_key"]; leaked {
		t.Fatal("the secret value came back to the interface")
	}

	// An empty secret field keeps the saved value.
	if err := core.SavePluginSettings(ctx, "fake-metadata", map[string]string{"api_key": ""}); err != nil {
		t.Fatal(err)
	}
	settings, err = core.PluginSettings(ctx, "fake-metadata")
	if err != nil {
		t.Fatal(err)
	}
	if !settings.Saved["api_key"] {
		t.Fatalf("the secret was cleared by an empty field: %+v", settings)
	}

	if err := core.SavePluginSettings(ctx, "fake-metadata", map[string]string{"unknown": "x"}); err == nil {
		t.Fatal("an unknown key should be refused")
	}

	if err := core.ClearPluginSettings(ctx, "fake-metadata"); err != nil {
		t.Fatal(err)
	}
	settings, err = core.PluginSettings(ctx, "fake-metadata")
	if err != nil {
		t.Fatal(err)
	}
	if settings.Configured || settings.Saved["api_key"] {
		t.Fatalf("settings not removed: %+v", settings)
	}
}
