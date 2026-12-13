package app

import (
	"context"
	"testing"

	"github.com/playnux/core/plugins/api"
)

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
	if err := core.SavePluginSettings(ctx, "fake-metadata", map[string]string{"api_key": ""}); err != nil {
		t.Fatal(err)
	}
	settings, err = core.PluginSettings(ctx, "fake-metadata")
	if err != nil || !settings.Saved["api_key"] {
		t.Fatalf("the secret was cleared by an empty field: %+v, %v", settings, err)
	}
	if err := core.SavePluginSettings(ctx, "fake-metadata", map[string]string{"unknown": "x"}); err == nil {
		t.Fatal("an unknown key should be refused")
	}
	if err := core.ClearPluginSettings(ctx, "fake-metadata"); err != nil {
		t.Fatal(err)
	}
	settings, err = core.PluginSettings(ctx, "fake-metadata")
	if err != nil || settings.Configured || settings.Saved["api_key"] {
		t.Fatalf("settings not removed: %+v, %v", settings, err)
	}
}
