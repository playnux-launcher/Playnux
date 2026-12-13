package app

import (
	"context"
	"os"
	"path/filepath"
	"testing"

	"github.com/playnux/core/api/system"
	emutypes "github.com/playnux/core/emulation/types"
	gamemodel "github.com/playnux/core/game"
)

func writeLocalGame(t *testing.T, root string) {
	t.Helper()
	dir := filepath.Join(root, "Hades")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "Hades.sh"), []byte("#!/bin/sh\nexit 0\n"), 0o755); err != nil {
		t.Fatal(err)
	}
}

func findGame(games []*gamemodel.Game, name, source string) *gamemodel.Game {
	for _, game := range games {
		if game.Name == name && game.Source == source {
			return game
		}
	}
	return nil
}

func TestLocalFolderAddsAndRemovesGames(t *testing.T) {
	root := t.TempDir()
	writeLocalGame(t, root)

	core, err := NewWithProviders(":memory:", nil, nil, &fakeLocalProvider{}, &fakeEmulationProvider{})
	if err != nil {
		t.Fatal(err)
	}
	defer core.Close()

	ctx := context.Background()
	if _, err := core.AddLocalFolder(ctx, root); err != nil {
		t.Fatal(err)
	}
	folders := core.LocalFolders()
	if len(folders) != 1 || folders[0] != root {
		t.Fatalf("folders = %v", folders)
	}

	games, err := core.ListGames(ctx, "all")
	if err != nil {
		t.Fatal(err)
	}
	hades := findGame(games, "Hades", "Local")
	if hades == nil {
		t.Fatalf("local game not imported: %+v", games)
	}

	if _, err := core.RemoveLocalFolder(ctx, root); err != nil {
		t.Fatal(err)
	}
	games, err = core.ListGames(ctx, "all")
	if err != nil {
		t.Fatal(err)
	}
	if findGame(games, "Hades", "Local") != nil {
		t.Fatalf("local game should have been removed: %+v", games)
	}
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
	if _, err := core.LaunchOptions(ctx, game); err != nil {
		t.Fatalf("manual game options: %v", err)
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

func TestLaunchOptionsPersistPerLocalGame(t *testing.T) {
	ctx := context.Background()
	core, err := NewWithProviders(":memory:", nil, nil, &fakeLocalProvider{}, &fakeStoreProvider{})
	if err != nil {
		t.Fatal(err)
	}
	defer core.Close()
	local := &gamemodel.Game{GameID: "local", Source: "Manual", PluginID: "linux", Name: "Local Game"}
	remote := &gamemodel.Game{GameID: "42", Source: "Steam", PluginID: "steam", Name: "Steam Game"}
	if err := core.db.UpsertGames(ctx, []*gamemodel.Game{local, remote}); err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	if err := core.SaveLaunchOptions(ctx, local.ID, dir, []string{"--windowed", "one argument"}, "auto", ""); err != nil {
		t.Fatal(err)
	}
	options, err := core.LaunchOptions(ctx, local)
	if err != nil || options.Directory != dir || len(options.Arguments) != 2 || options.Arguments[1] != "one argument" {
		t.Fatalf("options = %+v, error = %v", options, err)
	}
	if err := core.SaveLaunchOptions(ctx, remote.ID, dir, nil, "auto", ""); err != nil {
		t.Fatalf("PC store games also accept their own options: %v", err)
	}
	remoteOptions, err := core.LaunchOptions(ctx, remote)
	if err != nil || remoteOptions.Directory != dir {
		t.Fatalf("Steam options = %+v, error = %v", remoteOptions, err)
	}
}
