package wine

import (
	"os"
	"path/filepath"
	"testing"

	gamemodel "github.com/playnux/core/game"
	"github.com/playnux/core/runner/launcher"
	"github.com/playnux/core/sources/contracts"
)

func TestWindowsExecutablePrefersInstalledExecutable(t *testing.T) {
	root := t.TempDir()
	for _, name := range []string{"unins000.exe", "Game.exe"} {
		if err := os.WriteFile(filepath.Join(root, name), []byte("exe"), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	game := &gamemodel.Game{PluginID: "steam", InstallDirectory: root}
	if got := WindowsExecutable(game); got != filepath.Join(root, "Game.exe") {
		t.Fatalf("executable = %q", got)
	}
}

func TestApplyBuildsIsolatedProtonCommand(t *testing.T) {
	root := t.TempDir()
	proton := filepath.Join(root, "GE-Proton9", "proton")
	if err := os.MkdirAll(filepath.Dir(proton), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(proton, []byte("#!/bin/sh\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	exe := filepath.Join(root, "Game.exe")
	if err := os.WriteFile(exe, []byte("exe"), 0o644); err != nil {
		t.Fatal(err)
	}

	game := &gamemodel.Game{ID: "game-1", PluginID: "steam", InstallDirectory: root}
	options := &launcher.Options{Runner: "proton", ProtonPath: proton, Arguments: []string{"--windowed"}}
	dataDir := filepath.Join(root, "data")
	if err := Apply(options, game, dataDir); err != nil {
		t.Fatal(err)
	}
	if options.Command != proton {
		t.Fatalf("command = %q", options.Command)
	}
	if len(options.CommandArgs) != 2 || options.CommandArgs[0] != "run" || options.CommandArgs[1] != exe {
		t.Fatalf("arguments = %v", options.CommandArgs)
	}
	if options.Environment["STEAM_COMPAT_DATA_PATH"] == "" || options.Environment["STEAM_COMPAT_CLIENT_INSTALL_PATH"] == "" {
		t.Fatalf("environment = %v", options.Environment)
	}
	if options.Directory != root {
		t.Fatalf("directory = %q", options.Directory)
	}
}

func TestApplyKeepsNativeLauncherByDefault(t *testing.T) {
	root := t.TempDir()
	if err := os.WriteFile(filepath.Join(root, "Game.exe"), []byte("exe"), 0o644); err != nil {
		t.Fatal(err)
	}
	game := &gamemodel.Game{ID: "game-2", PluginID: "gog", InstallDirectory: root}
	options := &launcher.Options{Runner: "auto"}
	if err := Apply(options, game, filepath.Join(root, "data")); err != nil {
		t.Fatal(err)
	}
	if options.Command != "" {
		t.Fatalf("store game should use its native launcher, got %q", options.Command)
	}
}

func TestAutomaticWindowsGameUsesProtonInSecondarySteamLibrary(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("XDG_CONFIG_HOME", filepath.Join(home, "config"))
	primary := filepath.Join(home, ".local/share/Steam", "steamapps")
	library := filepath.Join(home, "other disk")
	proton := filepath.Join(library, "steamapps", "common", "Proton 10.0", "proton")
	exe := filepath.Join(home, "Game.exe")
	for _, dir := range []string{primary, filepath.Dir(proton)} {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.WriteFile(filepath.Join(primary, "libraryfolders.vdf"), []byte(`"libraryfolders" { "1" {
        "path" "`+library+`"
    } }`), 0o644); err != nil {
		t.Fatal(err)
	}
	for _, path := range []string{exe, proton} {
		if err := os.WriteFile(path, []byte("fixture"), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	game := &gamemodel.Game{ID: "local-game", GameID: "manual:" + exe, PluginID: "manual"}
	var options launcher.Options
	locations := fakeLocations{
		roots:     []string{filepath.Dir(primary)},
		libraries: []string{filepath.Join(library, "steamapps")},
	}
	if err := Apply(&options, game, home, Wiring{Locations: []store.RuntimeLocations{locations}}); err != nil {
		t.Fatal(err)
	}
	if options.Command != proton || len(options.CommandArgs) != 2 || options.CommandArgs[1] != exe {
		t.Fatalf("automatic command = %+v", options)
	}
	if options.Environment["STEAM_COMPAT_CLIENT_INSTALL_PATH"] != filepath.Dir(primary) {
		t.Fatalf("Steam client = %q", options.Environment["STEAM_COMPAT_CLIENT_INSTALL_PATH"])
	}
}

type fakeLocations struct {
	roots     []string
	libraries []string
}

func (f fakeLocations) Roots() []string              { return f.roots }
func (f fakeLocations) LibraryDirectories() []string { return f.libraries }

func TestDiscoverProtonUsesManifestAndExactBuild(t *testing.T) {
	base := t.TempDir()
	dir := filepath.Join(base, "custom-runner")
	if err := os.Mkdir(dir, 0o700); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(dir, "proton")
	for name, content := range map[string]string{
		"proton":                "#!/bin/sh\n",
		"version":               "1792432585 GE-Proton11-11-x86_64_v3\n",
		"compatibilitytool.vdf": "\"display_name\" \"GE-Proton11-11\"\n",
	} {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(content), 0o700); err != nil {
			t.Fatal(err)
		}
	}
	runners := DiscoverRunners([]string{base})
	for _, runner := range runners {
		if runner.Kind == "proton" && runner.Path == path {
			if runner.Name != "GE-Proton11-11" || runner.Version != "GE-Proton11-11" || RunnerName(path) != runner.Version {
				t.Fatalf("unexpected Proton build: %+v", runner)
			}
			return
		}
	}
	t.Fatalf("installed Proton was not found: %+v", runners)
}
