package linux

import (
	"os"
	"path/filepath"
	"testing"

	gamemodel "github.com/playnux/core/game"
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
