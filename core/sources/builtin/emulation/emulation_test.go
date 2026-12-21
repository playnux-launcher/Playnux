package emulation

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	gamemodel "github.com/playnux/core/game"
	"github.com/playnux/core/plugins/api"
)

func writeROM(t *testing.T, path string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte("rom-data"), 0o644); err != nil {
		t.Fatal(err)
	}
}

func TestScanCatalogMapsFoldersToProfiles(t *testing.T) {
	root := t.TempDir()
	writeROM(t, filepath.Join(root, "ps2", "Shadow of the Colossus.iso"))
	writeROM(t, filepath.Join(root, "switch", "Zelda.nsp"))
	writeROM(t, filepath.Join(root, "snes", "Chrono Trigger.sfc"))
	writeROM(t, filepath.Join(root, "unknown", "ignored.iso"))
	writeROM(t, filepath.Join(root, "ps2", "notes.txt"))

	available := map[string]Emulator{
		"pcsx2":     {ID: "pcsx2", Name: "PCSX2", Binary: "/usr/bin/pcsx2"},
		"ryujinx":   {ID: "ryujinx", Name: "Ryujinx", FlatpakID: "io.github.ryujinx.Ryujinx"},
		"retroarch": {ID: "retroarch", Name: "RetroArch", Binary: "/usr/bin/retroarch"},
	}
	games := scanCatalog([]string{root}, nil, Catalog(available, nil))
	if len(games) != 3 {
		t.Fatalf("expected 3 ROMs, got %d: %+v", len(games), games)
	}

	for _, game := range games {
		switch game.Name {
		case "Shadow of the Colossus":
			if game.Executable != "/usr/bin/pcsx2" || len(game.Arguments) < 2 {
				t.Fatalf("PS2 command = %q %v", game.Executable, game.Arguments)
			}
		case "Zelda":
			if game.Executable != "flatpak" || len(game.Arguments) < 3 ||
				game.Arguments[0] != "run" || game.Arguments[1] != "io.github.ryujinx.Ryujinx" {
				t.Fatalf("Switch command = %q %v", game.Executable, game.Arguments)
			}
		case "Chrono Trigger":
			if game.Executable != "/usr/bin/retroarch" {
				t.Fatalf("SNES executable = %q", game.Executable)
			}
		default:
			t.Fatalf("unexpected ROM: %+v", game)
		}
		if len(game.Platforms) != 1 {
			t.Fatalf("platforms = %v", game.Platforms)
		}
	}
}

func TestScanCatalogAcceptsDirectSystemFolder(t *testing.T) {
	root := filepath.Join(t.TempDir(), "PS2")
	writeROM(t, filepath.Join(root, "God of War.iso"))
	catalog := Catalog(map[string]Emulator{
		"pcsx2": {ID: "pcsx2", Name: "PCSX2", Binary: "pcsx2"},
	}, nil)
	games := scanCatalog([]string{root}, nil, catalog)
	if len(games) != 1 || games[0].Name != "God of War" {
		t.Fatalf("games = %+v", games)
	}
}

func TestROMNameStripsTrailingDumpTags(t *testing.T) {
	got := romName("Mario_Kart_8_Deluxe_[0100152000022000][v0].xci")
	if got != "Mario Kart 8 Deluxe" {
		t.Fatalf("romName = %q", got)
	}
}

func TestMappedFolderUsesChosenCustomProfile(t *testing.T) {
	root := t.TempDir()
	writeROM(t, filepath.Join(root, "whatever", "Custom Game.bin"))

	custom := EmulatorDefinition{
		ID:         "myemu",
		Name:       "My Emulator",
		Executable: "/usr/bin/myemu",
		Profiles: []EmulatorProfile{{
			ProfileID:    "myemu:custom",
			Name:         "My Emulator - Custom",
			Platforms:    []string{"Custom System"},
			Extensions:   []string{"bin"},
			ArgsTemplate: `--rom "%ROM%" --fullscreen`,
		}},
	}
	catalog := Catalog(nil, []EmulatorDefinition{custom})
	games := scanCatalog([]string{root}, map[string]string{root: "myemu:custom"}, catalog)
	if len(games) != 1 {
		t.Fatalf("games = %+v", games)
	}
	got := games[0]
	if got.Executable != "/usr/bin/myemu" {
		t.Fatalf("executable = %q", got.Executable)
	}
	wantArgs := []string{"--rom", filepath.Join(root, "whatever", "Custom Game.bin"), "--fullscreen"}
	if len(got.Arguments) != len(wantArgs) {
		t.Fatalf("arguments = %v", got.Arguments)
	}
	for index := range wantArgs {
		if got.Arguments[index] != wantArgs[index] {
			t.Fatalf("arguments = %v, want %v", got.Arguments, wantArgs)
		}
	}
}

func TestDetectorPrefersNativeThenFlatpak(t *testing.T) {
	detector := EmulatorDetector{
		LookPath: func(name string) (string, error) {
			if name == "pcsx2" {
				return "/usr/bin/pcsx2", nil
			}
			return "", os.ErrNotExist
		},
		FlatpakInfo: func(id string) bool {
			return id == "org.libretro.RetroArch"
		},
		checkFlatpaks: true,
	}
	available := detector.Detect()
	if available["pcsx2"].Binary != "/usr/bin/pcsx2" {
		t.Fatalf("PCSX2 = %+v", available["pcsx2"])
	}
	if available["retroarch"].FlatpakID != "org.libretro.RetroArch" {
		t.Fatalf("RetroArch = %+v", available["retroarch"])
	}
	if _, ok := available["rpcs3"]; ok {
		t.Fatal("RPCS3 should not be available")
	}
}

func TestNormalizeCustomValidatesProfiles(t *testing.T) {
	if _, err := NormalizeCustom(EmulatorDefinition{ID: "x"}); err == nil {
		t.Fatal("expected an error for a custom emulator without executable")
	}
	def, err := NormalizeCustom(EmulatorDefinition{
		ID:         "My Emu",
		Name:       "My Emulator",
		Executable: "/usr/bin/myemu",
		Profiles: []EmulatorProfile{{
			Name:       "Fast",
			Platforms:  []string{"PlayStation 2"},
			Extensions: []string{"iso", ".CHD"},
		}},
	})
	if err != nil {
		t.Fatal(err)
	}
	if def.ID != "myemu" || def.Profiles[0].ProfileID != "myemu:1" {
		t.Fatalf("normalized = %+v", def)
	}
	if len(def.Profiles[0].Extensions) != 2 || def.Profiles[0].Extensions[0] != ".iso" {
		t.Fatalf("extensions = %v", def.Profiles[0].Extensions)
	}
	if def.Profiles[0].ArgsTemplate != `"{ImagePath}"` {
		t.Fatalf("default template = %q", def.Profiles[0].ArgsTemplate)
	}
}

func TestLaunchCommandReportsMissingEmulator(t *testing.T) {
	provider := NewProvider()
	if _, _, err := provider.LaunchCommand(nil); err == nil {
		t.Fatal("expected an error for an invalid game")
	}
}

func TestScanCatalogRespectsProfileOnNestedFolder(t *testing.T) {
	root := filepath.Join(t.TempDir(), "ps2")
	manual := filepath.Join(root, "collection")
	writeROM(t, filepath.Join(root, "PS2 Game.iso"))
	writeROM(t, filepath.Join(manual, "Manual Game.iso"))
	writeROM(t, filepath.Join(manual, "Different Extension.chd"))

	catalog := Catalog(
		map[string]Emulator{"pcsx2": {ID: "pcsx2", Name: "PCSX2", Binary: "pcsx2"}},
		[]EmulatorDefinition{{
			ID: "manual", Name: "Manual", Executable: "/usr/bin/manual",
			Profiles: []EmulatorProfile{{ProfileID: "manual:iso", Extensions: []string{"iso"}}},
		}},
	)
	games := scanCatalog([]string{root, manual}, map[string]string{manual: "manual:iso"}, catalog)
	if len(games) != 2 || games[0].Executable != "/usr/bin/manual" || games[1].Executable != "pcsx2" {
		for _, game := range games {
			t.Logf("%s: %s", game.Name, game.Executable)
		}
		t.Fatalf("expected two games with the profiles of their folders, got %d", len(games))
	}
}

func TestManifestAndEmbeddedPage(t *testing.T) {
	var manifest pluginapi.Manifest
	if err := json.Unmarshal(EmbeddedManifestJSON(), &manifest); err != nil {
		t.Fatalf("embedded manifest JSON: %v", err)
	}
	if err := manifest.Validate(); err != nil {
		t.Fatalf("manifest validation: %v", err)
	}
	if manifest.ID != "emulation" || manifest.APIVersion != pluginapi.SupportedAPIVersion {
		t.Fatalf("manifest = %+v", manifest)
	}
	if len(manifest.Actions) != 5 || manifest.Screens[0].Page != "pages/emulation.html" {
		t.Fatalf("manifest = %+v", manifest)
	}
	page, ok := (&Provider{}).Asset("pages/emulation.html")
	if !ok || len(page) == 0 || !strings.Contains(string(page), "Playnux") {
		t.Fatalf("embedded page missing or unexpected: ok=%v len=%d", ok, len(page))
	}
	if _, ok := (&Provider{}).Asset("../plugin.json"); ok {
		t.Fatal("asset traversal should not be served")
	}
}

type fakePluginDataAPI struct{ fields map[string]json.RawMessage }

func (f *fakePluginDataAPI) GetPluginData(context.Context) (pluginapi.PluginData, error) {
	if f.fields == nil {
		f.fields = map[string]json.RawMessage{}
	}
	return pluginapi.PluginData{Fields: f.fields}, nil
}
func (f *fakePluginDataAPI) AddPluginData(_ context.Context, update pluginapi.PluginDataUpdate) (pluginapi.PluginData, error) {
	if f.fields == nil {
		f.fields = map[string]json.RawMessage{}
	}
	for key, value := range update.Fields {
		f.fields[key] = value
	}
	return pluginapi.PluginData{Fields: f.fields}, nil
}

type fakeLibraryAPI struct {
	page           gamemodel.GamePage
	syncs, removed int
	removedIDs     []string
}

func (f *fakeLibraryAPI) GetGames(context.Context, gamemodel.GameQuery) (gamemodel.GamePage, error) {
	return f.page, nil
}
func (f *fakeLibraryAPI) SyncLibrary(context.Context) (int, error) { f.syncs++; return 3, nil }
func (f *fakeLibraryAPI) RemoveGames(_ context.Context, ids []string) (int, error) {
	f.removedIDs = append(f.removedIDs, ids...)
	f.removed += len(ids)
	return len(ids), nil
}

func TestRunActionDispatchesEmulationActions(t *testing.T) {
	provider := NewProvider()
	if _, err := provider.RunAction(context.Background(), "emulation.state", json.RawMessage(`{}`)); err == nil {
		t.Fatal("state without generic APIs should fail")
	}
	dataAPI := &fakePluginDataAPI{fields: map[string]json.RawMessage{
		"folders": json.RawMessage(`["/roms"]`), "folder_profiles": json.RawMessage(`{}`), "custom_emulators": json.RawMessage(`[]`),
	}}
	folder := t.TempDir()
	libraryAPI := &fakeLibraryAPI{page: gamemodel.GamePage{Items: []map[string]any{{"id": "internal-rom", "plugin_id": "emulation", "game_id": "rom:" + folder + "/game.iso"}}}}
	provider.SetPluginDataAPI(dataAPI)
	provider.SetGameLibraryAPI(libraryAPI)
	result, err := provider.RunAction(context.Background(), "emulation.state", json.RawMessage(`{}`))
	if err != nil || !strings.Contains(string(result), `"folders":["/roms"]`) {
		t.Fatalf("state = %s, %v", result, err)
	}
	result, err = provider.RunAction(context.Background(), "emulation.add-folder", mustJSON(t, map[string]string{"path": folder}))
	if err != nil || !strings.Contains(string(result), `"games":3`) {
		t.Fatalf("add-folder = %s, %v", result, err)
	}
	var folders []string
	if err := json.Unmarshal(dataAPI.fields["folders"], &folders); err != nil || len(folders) != 2 || libraryAPI.syncs != 1 {
		t.Fatalf("saved folders = %v, %v; syncs=%d", folders, err, libraryAPI.syncs)
	}
	custom := json.RawMessage(`{"id":"myemu","executable":"/usr/bin/emulator","profiles":[{"profile_id":"myemu:iso","extensions":["iso"]}]}`)
	if _, err := provider.RunAction(context.Background(), "emulation.save-emulator", custom); err != nil {
		t.Fatalf("save-emulator: %v", err)
	}
	if len(provider.Catalog()) == 0 {
		t.Fatal("custom emulator was not applied")
	}
	removeFolder := mustJSON(t, map[string]string{"path": folder})
	result, err = provider.RunAction(context.Background(), "emulation.remove-folder", removeFolder)
	if err != nil || !strings.Contains(string(result), `"games":1`) || len(libraryAPI.removedIDs) != 1 || libraryAPI.removedIDs[0] != "internal-rom" {
		t.Fatalf("remove-folder = %s, %v; removed=%v", result, err, libraryAPI.removedIDs)
	}
	if _, err := provider.RunAction(context.Background(), "emulation.remove-emulator", json.RawMessage(`{"id":"myemu"}`)); err != nil {
		t.Fatalf("remove-emulator: %v", err)
	}
	if _, err := provider.RunAction(context.Background(), "emulation.unknown", json.RawMessage(`{}`)); err == nil {
		t.Fatal("unknown action should fail")
	}
}

func mustJSON(t *testing.T, value any) json.RawMessage {
	t.Helper()
	raw, err := json.Marshal(value)
	if err != nil {
		t.Fatal(err)
	}
	return raw
}
