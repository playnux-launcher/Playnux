package app

import (
	"context"
	"encoding/json"
	"strings"
	"testing"

	"github.com/playnux/core/plugins/api"
	"github.com/playnux/core/sources/builtin/linux"
	"github.com/playnux/core/sources/contracts"
)

type actionMetadataPlugin struct{ *fakeMetadataPlugin }

func (p *actionMetadataPlugin) Manifest() pluginapi.Manifest {
	manifest := p.fakeMetadataPlugin.Manifest()
	manifest.Actions = []pluginapi.UIAction{{ID: "fake-metadata.save-credentials", Type: "metadata_credentials"}}
	return manifest
}

func TestDeclaredActionTypesDispatchToCoreOperations(t *testing.T) {
	local := linux.NewProvider()
	core, err := newApp(":memory:", nil, nil, []store.StoreProvider{local}, []pluginapi.Plugin{&actionMetadataPlugin{fakeMetadataPlugin: &fakeMetadataPlugin{}}})
	if err != nil {
		t.Fatal(err)
	}
	defer core.Close()
	ctx := context.Background()

	result, err := core.Run(ctx, "fake-metadata.save-credentials", json.RawMessage(`{"api_key":"secret"}`))
	if err != nil {
		t.Fatalf("metadata_credentials action: %v", err)
	}
	if !strings.Contains(string(result), `"configured":true`) || !core.MetadataConfigured() {
		t.Fatalf("metadata action result = %s configured=%v", result, core.MetadataConfigured())
	}
	result, err = core.Run(ctx, "linux.list-candidates", json.RawMessage(`{}`))
	if err != nil {
		t.Fatalf("list_candidates action: %v", err)
	}
	if !json.Valid(result) || !strings.HasPrefix(strings.TrimSpace(string(result)), "[") {
		t.Fatalf("candidate action result = %s", result)
	}
	if _, err := core.Run(ctx, "unknown.action", json.RawMessage(`{}`)); err == nil {
		t.Fatal("unknown action should fail")
	}
}

func TestPluginSettingsAreGenericAndKeepSecrets(t *testing.T) {
	core, err := newApp(":memory:", nil, nil, nil, []pluginapi.Plugin{&fakeMetadataPlugin{}})
	if err != nil {
		t.Fatal(err)
	}
	defer core.Close()
	ctx := context.Background()

	settings, err := core.GetPluginSettings(ctx, "fake-metadata")
	if err != nil {
		t.Fatal(err)
	}
	if settings.Configured || settings.Saved["api_key"] || len(settings.Plugin.Settings) != 1 {
		t.Fatalf("unexpected initial state: %+v", settings)
	}

	if err := core.AddPluginSettings(ctx, "fake-metadata", PluginSettingsUpdate{Values: map[string]string{"api_key": "secret"}}); err != nil {
		t.Fatal(err)
	}
	settings, err = core.GetPluginSettings(ctx, "fake-metadata")
	if err != nil {
		t.Fatal(err)
	}
	if !settings.Configured || !settings.Saved["api_key"] {
		t.Fatalf("settings not applied: %+v", settings)
	}
	if _, leaked := settings.Values["api_key"]; leaked {
		t.Fatal("the secret value came back to the interface")
	}
	if err := core.AddPluginSettings(ctx, "fake-metadata", PluginSettingsUpdate{Values: map[string]string{"api_key": ""}}); err != nil {
		t.Fatal(err)
	}
	settings, err = core.GetPluginSettings(ctx, "fake-metadata")
	if err != nil || !settings.Saved["api_key"] {
		t.Fatalf("the secret was cleared by an empty field: %+v, %v", settings, err)
	}
	if err := core.AddPluginSettings(ctx, "fake-metadata", PluginSettingsUpdate{Values: map[string]string{"unknown": "x"}}); err == nil {
		t.Fatal("an unknown key should be refused")
	}
	if err := core.AddPluginSettings(ctx, "fake-metadata", PluginSettingsUpdate{Remove: []string{"api_key"}}); err != nil {
		t.Fatal(err)
	}
	settings, err = core.GetPluginSettings(ctx, "fake-metadata")
	if err != nil || settings.Configured || settings.Saved["api_key"] {
		t.Fatalf("settings not removed: %+v, %v", settings, err)
	}
	if err := core.AddPluginSettings(ctx, "fake-metadata", PluginSettingsUpdate{Remove: []string{"unknown"}}); err == nil {
		t.Fatal("an unknown removal key should be refused")
	}
}

func TestGetPluginsFiltersByKindAndHidesSecrets(t *testing.T) {
	core, err := newApp(":memory:", nil, nil, nil, []pluginapi.Plugin{&fakeMetadataPlugin{}})
	if err != nil {
		t.Fatal(err)
	}
	defer core.Close()
	ctx := context.Background()

	if err := core.AddPluginSettings(ctx, "fake-metadata", PluginSettingsUpdate{Values: map[string]string{"api_key": "secret"}}); err != nil {
		t.Fatal(err)
	}
	all, err := core.GetPlugins(ctx, "")
	if err != nil {
		t.Fatal(err)
	}
	foundMetadata := false
	for _, info := range all {
		if info.ID == "fake-metadata" {
			foundMetadata = true
			if info.Kind != pluginapi.KindMetadata || !info.Loaded || !info.Installed || !info.Enabled || !info.Configured {
				t.Fatalf("metadata info = %+v", info)
			}
		}
		if info.ID == "theme-playnite-dark" && info.Theme == nil {
			t.Fatal("builtin theme entry has no theme details")
		}
	}
	if !foundMetadata {
		t.Fatal("registered metadata plugin not listed")
	}
	metadata, err := core.GetPlugins(ctx, string(pluginapi.KindMetadata))
	if err != nil {
		t.Fatal(err)
	}
	if len(metadata) != 1 || metadata[0].ID != "fake-metadata" {
		t.Fatalf("metadata filter = %+v", metadata)
	}
	themes, err := core.GetPlugins(ctx, string(pluginapi.KindTheme))
	if err != nil {
		t.Fatal(err)
	}
	if len(themes) == 0 {
		t.Fatal("theme filter returned no themes")
	}
	for _, info := range themes {
		if info.Kind != pluginapi.KindTheme || info.Theme == nil {
			t.Fatalf("theme info = %+v", info)
		}
	}
	if _, err := core.GetPlugins(ctx, "unknown"); err == nil {
		t.Fatal("unknown kind should be refused")
	}
}

func TestPluginStatusSetEnabledAndNotifications(t *testing.T) {
	core, err := newApp(":memory:", nil, nil, nil, []pluginapi.Plugin{&fakeMetadataPlugin{}})
	if err != nil {
		t.Fatal(err)
	}
	defer core.Close()
	ctx := context.Background()

	status, err := core.GetPluginStatus(ctx, "fake-metadata")
	if err != nil {
		t.Fatal(err)
	}
	if !status.Loaded || !status.Installed || !status.Enabled || status.Failure != nil {
		t.Fatalf("initial status = %+v", status)
	}
	if _, err := core.GetPluginStatus(ctx, "missing-plugin"); err == nil {
		t.Fatal("unknown plugin status should fail")
	}
	if err := core.SetPluginEnabled(ctx, "fake-metadata", false); err != nil {
		t.Fatal(err)
	}
	status, err = core.GetPluginStatus(ctx, "fake-metadata")
	if err != nil {
		t.Fatal(err)
	}
	if status.Enabled || status.Failure == nil {
		t.Fatalf("disabled status = %+v", status)
	}
	notifications, err := core.GetNotifications(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if len(notifications) != 1 || notifications[0].Kind != "plugin_failure" || notifications[0].PluginID != "fake-metadata" {
		t.Fatalf("notifications = %+v", notifications)
	}
	if err := core.SetPluginEnabled(ctx, "fake-metadata", true); err != nil {
		t.Fatal(err)
	}
	status, err = core.GetPluginStatus(ctx, "fake-metadata")
	if err != nil {
		t.Fatal(err)
	}
	if !status.Enabled || status.Failure != nil {
		t.Fatalf("re-enabled status = %+v", status)
	}
	core.catalogWarningMu.Lock()
	core.catalogWarning = "catalog unavailable"
	core.catalogWarningMu.Unlock()
	notifications, err = core.GetNotifications(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if len(notifications) != 1 || notifications[0].Kind != "catalog" || notifications[0].Message != "catalog unavailable" {
		t.Fatalf("catalog notification = %+v", notifications)
	}
}
