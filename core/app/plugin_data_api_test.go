package app

import (
	"context"
	"encoding/json"
	"strings"
	"testing"

	"github.com/playnux/core/database"
	pluginapi "github.com/playnux/core/plugins/api"
	sourcebuiltin "github.com/playnux/core/sources/builtin"
)

func TestPluginDataAPIIsScopedAndPartial(t *testing.T) {
	core, err := newApp(":memory:", nil, nil, nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer core.Close()
	ctx := context.Background()
	first := core.pluginDataClient("plugin-one")
	second := core.pluginDataClient("plugin-two")

	if _, err := first.AddPluginData(ctx, pluginapi.PluginDataUpdate{Fields: map[string]json.RawMessage{
		"folders": json.RawMessage(`["/roms"]`), "profiles": json.RawMessage(`{"/roms":"ps2"}`),
	}}); err != nil {
		t.Fatal(err)
	}
	if _, err := second.AddPluginData(ctx, pluginapi.PluginDataUpdate{Fields: map[string]json.RawMessage{
		"folders": json.RawMessage(`[]`),
	}}); err != nil {
		t.Fatal(err)
	}
	data, err := first.GetPluginData(ctx)
	if err != nil || string(data.Fields["folders"]) != `["/roms"]` || len(data.Fields) != 2 {
		t.Fatalf("first plugin data = %+v, %v", data, err)
	}
	data, err = second.GetPluginData(ctx)
	if err != nil || string(data.Fields["folders"]) != `[]` || len(data.Fields) != 1 {
		t.Fatalf("second plugin data = %+v, %v", data, err)
	}
	if _, err := first.AddPluginData(ctx, pluginapi.PluginDataUpdate{Fields: map[string]json.RawMessage{
		"profiles": json.RawMessage("  null  "), "new": json.RawMessage(`true`),
	}}); err != nil {
		t.Fatal(err)
	}
	data, err = first.GetPluginData(ctx)
	if err != nil || len(data.Fields) != 2 || data.Fields["new"] == nil || data.Fields["profiles"] != nil {
		t.Fatalf("partial update/null removal = %+v, %v", data, err)
	}
}

func TestPluginDataUpdateValidatesBeforeWriting(t *testing.T) {
	core, err := newApp(":memory:", nil, nil, nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer core.Close()
	client := core.pluginDataClient("plugin-one")
	_, err = client.AddPluginData(context.Background(), pluginapi.PluginDataUpdate{Fields: map[string]json.RawMessage{
		"good": json.RawMessage(`true`), "bad": json.RawMessage(`{`),
	}})
	if err == nil {
		t.Fatal("invalid JSON should fail")
	}
	data, err := client.GetPluginData(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if len(data.Fields) != 0 {
		t.Fatalf("partial write occurred before validation: %+v", data)
	}
	_, err = client.AddPluginData(context.Background(), pluginapi.PluginDataUpdate{Fields: map[string]json.RawMessage{
		"large": json.RawMessage(`"` + strings.Repeat("x", 1<<20) + `"`),
	}})
	if err == nil {
		t.Fatal("oversized plugin data update should fail")
	}
}

func TestLegacyBuiltinGlobalSettingsAreCopiedWithoutDeletion(t *testing.T) {
	core, err := newApp(":memory:", nil, nil, nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer core.Close()
	ctx := context.Background()
	if err := core.db.SetSetting(ctx, "local.selected", `["desktop.one"]`); err != nil {
		t.Fatal(err)
	}
	if err := core.db.SetSetting(ctx, "emulation.folders", `["/roms"]`); err != nil {
		t.Fatal(err)
	}
	if err := core.db.SaveCustomEmulator(ctx, database.EmulatorRecord{ID: "custom", Name: "Custom", Executable: "/usr/bin/emulator", ProfilesJSON: `[]`}); err != nil {
		t.Fatal(err)
	}
	if err := sourcebuiltin.MigrateLegacyData(ctx, core.db); err != nil {
		t.Fatal(err)
	}
	local, err := core.db.GetPluginData(ctx, "linux", "plugin", pluginGlobalEntityID, "selected_game_ids")
	if err != nil || string(local) != `["desktop.one"]` {
		t.Fatalf("migrated local selection = %s, %v", local, err)
	}
	folders, err := core.db.GetPluginData(ctx, "emulation", "plugin", pluginGlobalEntityID, "folders")
	if err != nil || string(folders) != `["/roms"]` {
		t.Fatalf("migrated folders = %s, %v", folders, err)
	}
	custom, err := core.db.GetPluginData(ctx, "emulation", "plugin", pluginGlobalEntityID, "custom_emulators")
	if err != nil || !strings.Contains(string(custom), `"custom"`) {
		t.Fatalf("migrated custom emulators = %s, %v", custom, err)
	}
	legacy, err := core.db.GetSetting(ctx, "local.selected")
	if err != nil || legacy != `["desktop.one"]` {
		t.Fatalf("legacy setting was changed: %s, %v", legacy, err)
	}
}
