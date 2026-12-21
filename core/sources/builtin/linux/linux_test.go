package linux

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

func writeFile(t *testing.T, path, content string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
}

func TestProviderReadsDesktopAndFlatpakEntries(t *testing.T) {
	root := t.TempDir()
	desktop := filepath.Join(root, "applications")
	flatpak := filepath.Join(root, "flatpak")
	writeFile(t, filepath.Join(desktop, "hades.desktop"), `[Desktop Entry]
Name=Hades
Comment=Rogue-like
Exec="/opt/Hades/Hades" --fullscreen %U
Icon=hades
Categories=Game;Action;
`)
	writeFile(t, filepath.Join(desktop, "editor.desktop"), `[Desktop Entry]
Name=Editor
Exec=editor %F
Categories=Utility;
`)
	writeFile(t, filepath.Join(desktop, "hidden.desktop"), `[Desktop Entry]
Name=Hidden Game
Exec=hidden
Categories=Game;
NoDisplay=true
`)
	writeFile(t, filepath.Join(flatpak, "org.example.Game.desktop"), `[Desktop Entry]
Name=Flatpak Game
Exec=flatpak run org.example.Game %U
X-Flatpak=org.example.Game
Categories=Game;
`)

	writeFile(t, filepath.Join(desktop, "steam.desktop"), `[Desktop Entry]
Name=Steam
Exec=steam %U
Categories=Game;
`)
	writeFile(t, filepath.Join(flatpak, "org.libretro.RetroArch.desktop"), `[Desktop Entry]
Name=RetroArch
Exec=flatpak run org.libretro.RetroArch
X-Flatpak=org.libretro.RetroArch
Categories=Game;
`)

	provider := &Provider{desktopDirs: []string{desktop}, flatpakDirs: []string{flatpak}}
	provider.SetSelection([]string{"hades", "org.example.Game"})
	games, err := provider.ListOwnedGames(nil)
	if err != nil {
		t.Fatal(err)
	}
	if len(games) != 2 {
		t.Fatalf("expected 2 games, got %d: %+v", len(games), games)
	}

	byName := map[string]bool{}
	for _, game := range games {
		byName[game.Name] = true
		if game.Name == "Hades" {
			if game.Executable != "/opt/Hades/Hades" {
				t.Fatalf("executable = %q", game.Executable)
			}
			if len(game.Arguments) != 1 || game.Arguments[0] != "--fullscreen" {
				t.Fatalf("arguments = %v", game.Arguments)
			}
			if len(game.Genres) != 1 || game.Genres[0] != "Action" {
				t.Fatalf("genres = %v", game.Genres)
			}
		}
		if game.Name == "Flatpak Game" {
			if game.Source != "Flatpak" || game.GameID != "org.example.Game" || !game.IsInstalled {
				t.Fatalf("flatpak = %+v", game)
			}
			command, args, err := provider.LaunchCommand(game)
			if err != nil || command != "flatpak" {
				t.Fatalf("command = %q %v %v", command, args, err)
			}
			if len(args) != 2 || args[0] != "run" || args[1] != "org.example.Game" {
				t.Fatalf("flatpak args = %v", args)
			}
		}
	}
	if !byName["Hades"] || !byName["Flatpak Game"] {
		t.Fatalf("games = %+v", games)
	}
}

func TestOldLocalEntriesInsideSteamAreHidden(t *testing.T) {
	game := &gamemodel.Game{
		PluginID: "linux",
		Source:   "Local",
		GameID:   "local:/home/me/.local/share/Steam/steamapps/common/Hades/Hades.sh",
	}
	if !IsImportedLibraryTool(game) {
		t.Fatal("a local entry inside Steam should be ignored")
	}
}

func TestSplitExecRemovesPlaceholders(t *testing.T) {
	got := splitExec(`"/opt/My Game/game" --windowed %U %%`)
	want := []string{"/opt/My Game/game", "--windowed", "%"}
	if len(got) != len(want) {
		t.Fatalf("args = %v", got)
	}
	for index := range want {
		if got[index] != want[index] {
			t.Fatalf("args = %v, want %v", got, want)
		}
	}
}

func TestLaunchCommandRejectsMissingExecutable(t *testing.T) {
	provider := NewProvider()
	if _, _, err := provider.LaunchCommand(nil); err == nil {
		t.Fatal("expected an error for an invalid game")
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
	if manifest.ID != "linux" || manifest.APIVersion != pluginapi.SupportedAPIVersion {
		t.Fatalf("manifest = %+v", manifest)
	}
	if len(manifest.Actions) != 2 || manifest.Screens[0].Page != "pages/local.html" || len(manifest.MenuActions) == 0 {
		t.Fatalf("manifest actions/screens/menu = %+v", manifest)
	}
	page, ok := (&Provider{}).Asset("pages/local.html")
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
		if string(value) == "null" {
			delete(f.fields, key)
		} else {
			f.fields[key] = value
		}
	}
	return pluginapi.PluginData{Fields: f.fields}, nil
}

type fakeGameLibraryAPI struct{ games int }

func (f *fakeGameLibraryAPI) GetGames(context.Context, gamemodel.GameQuery) (gamemodel.GamePage, error) {
	return gamemodel.GamePage{}, nil
}
func (f *fakeGameLibraryAPI) SyncLibrary(context.Context) (int, error) {
	f.games++
	return f.games, nil
}
func (f *fakeGameLibraryAPI) RemoveGames(context.Context, []string) (int, error) { return 0, nil }

func TestRunActionDispatchesLocalActions(t *testing.T) {
	root := t.TempDir()
	writeFile(t, filepath.Join(root, "game.desktop"), "[Desktop Entry]\nName=Game A\nExec=/a %U\nCategories=Game;\n")
	provider := &Provider{desktopDirs: []string{root}}
	candidates := provider.Candidates()
	if len(candidates) != 1 {
		t.Fatalf("candidates = %+v", candidates)
	}
	candidateID := candidates[0].GameID
	if _, err := provider.RunAction(context.Background(), "linux.add-games", json.RawMessage(`{"ids":["`+candidateID+`"]}`)); err == nil {
		t.Fatal("add-games without API should fail")
	}
	dataAPI := &fakePluginDataAPI{}
	libraryAPI := &fakeGameLibraryAPI{}
	provider.SetPluginDataAPI(dataAPI)
	provider.SetGameLibraryAPI(libraryAPI)
	result, err := provider.RunAction(context.Background(), "linux.list-candidates", json.RawMessage(`{}`))
	if err != nil || !strings.Contains(string(result), `"id":"`+candidateID+`"`) {
		t.Fatalf("list-candidates = %s, %v", result, err)
	}
	result, err = provider.RunAction(context.Background(), "linux.add-games", json.RawMessage(`{"ids":["`+candidateID+`"]}`))
	if err != nil || !strings.Contains(string(result), `"games":1`) || libraryAPI.games != 1 {
		t.Fatalf("add-games = %s, %v, syncs=%d", result, err, libraryAPI.games)
	}
	var selected []string
	if err := json.Unmarshal(dataAPI.fields["selected_game_ids"], &selected); err != nil || len(selected) != 1 || selected[0] != candidateID {
		t.Fatalf("saved selection = %v, %v", selected, err)
	}
	if _, err := provider.RunAction(context.Background(), "linux.unknown", json.RawMessage(`{}`)); err == nil {
		t.Fatal("unknown action should fail")
	}
}
