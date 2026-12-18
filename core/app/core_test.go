package app

import (
	"context"
	"os"
	"path/filepath"
	"reflect"
	"testing"

	"github.com/playnux/core/api/system"
	emutypes "github.com/playnux/core/emulation/types"
	gamemodel "github.com/playnux/core/game"
	pluginapi "github.com/playnux/core/plugins/api"
	store "github.com/playnux/core/sources/contracts"
)

func findGame(games []*gamemodel.Game, name, source string) *gamemodel.Game {
	for _, game := range games {
		if game.Name == name && game.Source == source {
			return game
		}
	}
	return nil
}

func TestRomFolderAddsGames(t *testing.T) {
	root := t.TempDir()
	dir := filepath.Join(root, "ps2")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "Shadow of the Colossus.iso"), []byte("rom"), 0o644); err != nil {
		t.Fatal(err)
	}

	core, err := NewWithProviders(":memory:", nil, nil, &fakeLocalProvider{}, &fakeEmulationProvider{})
	if err != nil {
		t.Fatal(err)
	}
	defer core.Close()

	ctx := context.Background()
	if err := core.SaveEmulator(ctx, emutypes.CustomEmulator{
		ID:         "pcsx2-test",
		Name:       "PCSX2 Test",
		Executable: "/usr/bin/pcsx2",
		Profiles: []emutypes.EmulatorProfile{{
			ProfileID:    "pcsx2-test:ps2",
			Name:         "PCSX2 - Fast Boot",
			Platforms:    []string{"PlayStation 2"},
			Extensions:   []string{"iso"},
			ArgsTemplate: `--fullscreen --batch "{ImagePath}"`,
		}},
	}); err != nil {
		t.Fatal(err)
	}
	if _, err := core.AddEmulationFolder(ctx, root, "pcsx2-test:ps2"); err != nil {
		t.Fatal(err)
	}
	games, err := core.ListGames(ctx, "all")
	if err != nil {
		t.Fatal(err)
	}
	rom := findGame(games, "Shadow of the Colossus", "Emulation")
	if rom == nil {
		t.Fatalf("ROM not imported: %+v", games)
	}

	if _, err := core.RemoveRomFolder(ctx, root); err != nil {
		t.Fatal(err)
	}
	games, err = core.ListGames(ctx, "all")
	if err != nil {
		t.Fatal(err)
	}
	if findGame(games, "Shadow of the Colossus", "Emulation") != nil {
		t.Fatalf("ROM should have been removed: %+v", games)
	}
}

func TestManualGameWorksWithoutProviders(t *testing.T) {
	core, err := NewWithProviders(":memory:", nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer core.Close()

	script := filepath.Join(t.TempDir(), "game.sh")
	if err := os.WriteFile(script, []byte("#!/bin/sh\nexit 0\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()
	added, err := core.AddGame(ctx, system.AddGameRequest{Manual: &system.ManualGameInput{
		Executable: script, Name: "Manual Game", LaunchMode: system.LaunchModeAutomatic,
	}})
	if err != nil {
		t.Fatal(err)
	}
	if len(added) != 1 {
		t.Fatalf("added %d games, want 1", len(added))
	}
	game := added[0]
	if game.PluginID != manualPluginID {
		t.Fatalf("manual game plugin = %q", game.PluginID)
	}
	if err := core.LaunchGame(ctx, game); err != nil {
		t.Fatalf("the Core without plugins should launch the manual game: %v", err)
	}
}

func TestAuthoritativeSyncHidesStaleCloudGames(t *testing.T) {
	ctx := context.Background()
	provider := &fakeStoreProvider{games: []*gamemodel.Game{{
		GameID: "1", PluginID: "steam", Source: "Steam", Name: "Current",
	}}}
	core, err := NewWithProviders(":memory:", nil, nil, provider)
	if err != nil {
		t.Fatal(err)
	}
	defer core.Close()

	if _, err := core.SyncStore(ctx, "steam"); err != nil {
		t.Fatal(err)
	}
	if err := core.db.UpsertGames(ctx, []*gamemodel.Game{{
		GameID: "2", PluginID: "steam", Source: "Steam", Name: "Stale",
	}}); err != nil {
		t.Fatal(err)
	}
	games, err := core.ListGames(ctx, "all")
	if err != nil {
		t.Fatal(err)
	}
	if findGame(games, "Stale", "Steam") != nil {
		t.Fatalf("a game outside the last sync should disappear: %+v", games)
	}
	if findGame(games, "Current", "Steam") == nil {
		t.Fatalf("the synced game should remain: %+v", games)
	}
}

func TestLibraryHidesPreviouslyImportedTools(t *testing.T) {
	ctx := context.Background()
	// Tool classification is a capability of the local provider; the
	// composition always registers linux alongside the other stores.
	core, err := NewWithProviders(":memory:", nil, nil, &fakeLocalProvider{})
	if err != nil {
		t.Fatal(err)
	}
	defer core.Close()
	if err := core.db.UpsertGames(ctx, []*gamemodel.Game{
		{GameID: "com.valvesoftware.Steam", Source: "Flatpak", PluginID: "linux", Name: "Steam"},
		{GameID: "org.libretro.RetroArch", Source: "Flatpak", PluginID: "linux", Name: "RetroArch"},
		{GameID: "rom:/games/example.sfc", Source: "Emulation", PluginID: "emulation", Name: "Example ROM", Executable: "/usr/bin/retroarch"},
		{GameID: "123", Source: "Steam", PluginID: "steam", Name: "Example Game"},
	}); err != nil {
		t.Fatal(err)
	}
	games, err := core.ListGames(ctx, "all")
	if err != nil || len(games) != 2 {
		t.Fatalf("library = %v, error = %v", games, err)
	}
	if games, err := core.SearchGames(ctx, "RetroArch"); err != nil || len(games) != 0 {
		t.Fatalf("search = %v, error = %v", games, err)
	}
}

func TestLaunchCommandOverrideAndRestoreDefault(t *testing.T) {
	ctx := context.Background()
	core, err := NewWithProviders(":memory:", nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer core.Close()
	executable := filepath.Join(t.TempDir(), "Code Vein.exe")
	game := &gamemodel.Game{GameID: "local-code-vein", PluginID: manualPluginID, Source: "Manual", Name: "Code Vein", Executable: executable}
	if err := core.db.UpsertGames(ctx, []*gamemodel.Game{game}); err != nil {
		t.Fatal(err)
	}
	override := `gamescope -f -- mangohud "` + executable + `" -windowed`
	if _, err := core.AddGameLaunch(ctx, game.ID, pluginapi.GameLaunchUpdate{Command: &override}); err != nil {
		t.Fatal(err)
	}
	launch, err := core.GetGameLaunch(ctx, game.ID)
	if err != nil {
		t.Fatal(err)
	}
	command := launch.Effective
	if command == nil {
		t.Fatal("GetGameLaunch returned no effective command")
	}
	want := []string{"-f", "--", "mangohud", executable, "-windowed"}
	if command.Command != "gamescope" || !reflect.DeepEqual(command.Arguments, want) {
		t.Fatalf("override = %q %q", command.Command, command.Arguments)
	}
	reimported := *game
	reimported.ID = "new-library-row-id"
	saved, err := core.savedLaunchCommand(ctx, &reimported)
	if err != nil {
		t.Fatal(err)
	}
	if saved != `gamescope -f -- mangohud "`+executable+`" -windowed` {
		t.Fatalf("reimported command override = %q", saved)
	}
	clear := ""
	if _, err := core.AddGameLaunch(ctx, game.ID, pluginapi.GameLaunchUpdate{Command: &clear}); err != nil {
		t.Fatal(err)
	}
	launch, err = core.GetGameLaunch(ctx, game.ID)
	if err != nil {
		t.Fatal(err)
	}
	if launch.Effective == nil || launch.Effective.Command != executable {
		t.Fatalf("restored command = %+v, want %q", launch.Effective, executable)
	}
}

type changingLaunchProvider struct{ command string }

func (*changingLaunchProvider) ID() string   { return "steam" }
func (*changingLaunchProvider) Name() string { return "Steam test" }
func (*changingLaunchProvider) UseCredentials(context.Context, store.Credentials) error {
	return nil
}
func (*changingLaunchProvider) ListOwnedGames(context.Context) ([]*gamemodel.Game, error) {
	return nil, nil
}
func (p *changingLaunchProvider) LaunchCommand(*gamemodel.Game) (string, []string, error) {
	return p.command, nil, nil
}
func (*changingLaunchProvider) InstallCommand(*gamemodel.Game) (string, []string, error) {
	return "", nil, nil
}
func (*changingLaunchProvider) UninstallCommand(*gamemodel.Game) (string, []string, error) {
	return "", nil, nil
}

func TestLaunchCommandResetResolvesCurrentStoreCommandEachTime(t *testing.T) {
	provider := &changingLaunchProvider{command: "steam://rungameid/123"}
	core, err := NewWithProviders(":memory:", nil, nil, provider)
	if err != nil {
		t.Fatal(err)
	}
	defer core.Close()
	ctx := context.Background()
	game := &gamemodel.Game{GameID: "123", PluginID: "steam", Source: "Steam", Name: "Example"}
	if err := core.db.UpsertGames(ctx, []*gamemodel.Game{game}); err != nil {
		t.Fatal(err)
	}
	first, err := core.GetGameLaunch(ctx, game.ID)
	if err != nil {
		t.Fatal(err)
	}
	if first.Effective == nil || first.Effective.Command != "steam://rungameid/123" {
		t.Fatalf("initial store command = %+v", first.Effective)
	}
	custom := "/custom/proton run game.exe"
	if _, err := core.AddGameLaunch(ctx, game.ID, pluginapi.GameLaunchUpdate{Command: &custom}); err != nil {
		t.Fatal(err)
	}
	launch, err := core.GetGameLaunch(ctx, game.ID)
	if err != nil {
		t.Fatal(err)
	}
	if launch.Effective == nil || launch.Effective.Command != "/custom/proton" {
		t.Fatalf("override command = %+v", launch.Effective)
	}

	provider.command = "steam://rungameid/456"
	clear := ""
	if _, err := core.AddGameLaunch(ctx, game.ID, pluginapi.GameLaunchUpdate{Command: &clear}); err != nil {
		t.Fatal(err)
	}
	first, err = core.GetGameLaunch(ctx, game.ID)
	if err != nil {
		t.Fatal(err)
	}
	if first.Effective == nil || first.Effective.Command != "steam://rungameid/456" {
		t.Fatalf("reset did not resolve current store command: %+v", first.Effective)
	}
	provider.command = "steam://rungameid/789"
	second, err := core.GetGameLaunch(ctx, game.ID)
	if err != nil {
		t.Fatal(err)
	}
	if second.Effective == nil || second.Effective.Command != "steam://rungameid/789" {
		t.Fatalf("preview reused stale default: %+v", second.Effective)
	}
}
