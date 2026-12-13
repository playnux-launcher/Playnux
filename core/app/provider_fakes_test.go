package app

import (
	"context"
	"os"
	"path/filepath"
	"strings"

	emutypes "github.com/playnux/core/emulation/types"
	gamemodel "github.com/playnux/core/game"
	"github.com/playnux/core/sources/contracts"
)

// fakeLocalProvider reproduces only what is needed to test the app's
// orchestration. The real desktop/Flatpak scan lives in the Linux plugin.
type fakeLocalProvider struct {
	folders   []string
	selection []string
}

func (f *fakeLocalProvider) ID() string   { return "linux" }
func (f *fakeLocalProvider) Name() string { return "Local fake" }
func (f *fakeLocalProvider) Authenticate(context.Context, store.StoreAuth) error {
	return nil
}
func (f *fakeLocalProvider) IsAuthenticated() bool { return true }
func (f *fakeLocalProvider) IsLocal() bool         { return true }
func (f *fakeLocalProvider) FetchLibrary(context.Context) ([]*gamemodel.Game, error) {
	games := make([]*gamemodel.Game, 0)
	for _, folder := range f.folders {
		_ = filepath.WalkDir(folder, func(path string, entry os.DirEntry, err error) error {
			if err != nil || entry.IsDir() || !strings.HasSuffix(entry.Name(), ".sh") {
				return nil
			}
			games = append(games, &gamemodel.Game{
				GameID:      "local:" + path,
				PluginID:    "linux",
				Source:      "Local",
				Name:        strings.TrimSuffix(entry.Name(), ".sh"),
				IsInstalled: true,
				Executable:  path,
			})
			return nil
		})
	}
	return games, nil
}
func (f *fakeLocalProvider) LaunchCommand(game *gamemodel.Game) (string, []string, error) {
	return game.Executable, nil, nil
}
func (f *fakeLocalProvider) InstallCommand(*gamemodel.Game) (string, []string, error) {
	return "", nil, nil
}
func (f *fakeLocalProvider) UninstallCommand(*gamemodel.Game) (string, []string, error) {
	return "", nil, nil
}
func (f *fakeLocalProvider) AllowsLocalLaunch() bool     { return true }
func (f *fakeLocalProvider) SupportsCompatibility() bool { return true }
func (f *fakeLocalProvider) Unifiable() bool             { return true }
func (f *fakeLocalProvider) FolderScope(folder string) store.FolderScope {
	return store.FolderScope{Source: "Local", GameIDPrefix: "local:" + folder + "/"}
}
func (f *fakeLocalProvider) Folders() []string { return append([]string(nil), f.folders...) }
func (f *fakeLocalProvider) SetFolders(folders []string) {
	f.folders = append([]string(nil), folders...)
}
func (f *fakeLocalProvider) Candidates() []*gamemodel.Game { return nil }
func (f *fakeLocalProvider) Selection() []string           { return append([]string(nil), f.selection...) }
func (f *fakeLocalProvider) SetSelection(ids []string)     { f.selection = append([]string(nil), ids...) }

// IsLibraryExtra mimics the classification of imported tools; the complete
// rules (desktop, Flatpak, paths) are tested in the Linux plugin.
func (f *fakeLocalProvider) IsLibraryExtra(game *gamemodel.Game) bool {
	if game == nil || game.PluginID != "linux" {
		return false
	}
	return strings.Contains(game.Name, "Steam") || strings.Contains(game.Name, "RetroArch")
}

// fakeStoreProvider covers a minimal remote store for orchestration tests.
type fakeStoreProvider struct {
	games []*gamemodel.Game
}

func (f *fakeStoreProvider) ID() string   { return "steam" }
func (f *fakeStoreProvider) Name() string { return "Steam fake" }
func (f *fakeStoreProvider) Authenticate(context.Context, store.StoreAuth) error {
	return nil
}
func (f *fakeStoreProvider) IsAuthenticated() bool { return true }
func (f *fakeStoreProvider) IsLocal() bool         { return true }
func (f *fakeStoreProvider) FetchLibrary(context.Context) ([]*gamemodel.Game, error) {
	return f.games, nil
}
func (f *fakeStoreProvider) LaunchCommand(*gamemodel.Game) (string, []string, error) {
	return "", nil, nil
}
func (f *fakeStoreProvider) InstallCommand(*gamemodel.Game) (string, []string, error) {
	return "", nil, nil
}
func (f *fakeStoreProvider) UninstallCommand(*gamemodel.Game) (string, []string, error) {
	return "", nil, nil
}
func (f *fakeStoreProvider) AllowsLocalLaunch() bool     { return true }
func (f *fakeStoreProvider) SupportsCompatibility() bool { return true }
func (f *fakeStoreProvider) Unifiable() bool             { return true }
func (f *fakeStoreProvider) SyncIsAuthoritative() bool   { return true }

// fakeEmulationProvider covers the emulation contract without depending on the builtin.
type fakeEmulationProvider struct {
	folders  []string
	profiles map[string]string
	custom   []emutypes.EmulatorDefinition
}

func (f *fakeEmulationProvider) ID() string   { return "emulation" }
func (f *fakeEmulationProvider) Name() string { return "Emulation fake" }
func (f *fakeEmulationProvider) Authenticate(context.Context, store.StoreAuth) error {
	return nil
}
func (f *fakeEmulationProvider) IsAuthenticated() bool { return true }
func (f *fakeEmulationProvider) IsLocal() bool         { return true }
func (f *fakeEmulationProvider) FetchLibrary(context.Context) ([]*gamemodel.Game, error) {
	games := make([]*gamemodel.Game, 0)
	for _, folder := range f.folders {
		profile, found := f.FindEmulatorProfile(f.profiles[folder])
		if !found {
			continue
		}
		_ = filepath.WalkDir(folder, func(path string, entry os.DirEntry, err error) error {
			if err != nil || entry.IsDir() || !profile.Supports(path) {
				return nil
			}
			name := strings.TrimSuffix(entry.Name(), filepath.Ext(entry.Name()))
			games = append(games, &gamemodel.Game{
				GameID:      "rom:" + path,
				PluginID:    "emulation",
				Source:      "Emulation",
				Name:        name,
				IsInstalled: true,
				Executable:  profile.Executable,
				Arguments:   []string{path},
			})
			return nil
		})
	}
	return games, nil
}
func (f *fakeEmulationProvider) LaunchCommand(game *gamemodel.Game) (string, []string, error) {
	return game.Executable, game.Arguments, nil
}
func (f *fakeEmulationProvider) InstallCommand(*gamemodel.Game) (string, []string, error) {
	return "", nil, nil
}
func (f *fakeEmulationProvider) UninstallCommand(*gamemodel.Game) (string, []string, error) {
	return "", nil, nil
}
func (f *fakeEmulationProvider) AllowsLocalLaunch() bool     { return true }
func (f *fakeEmulationProvider) SupportsCompatibility() bool { return false }
func (f *fakeEmulationProvider) Unifiable() bool             { return false }
func (f *fakeEmulationProvider) FolderScope(folder string) store.FolderScope {
	return store.FolderScope{Source: "Emulation", GameIDPrefix: "rom:" + folder + "/"}
}
func (f *fakeEmulationProvider) Folders() []string { return append([]string(nil), f.folders...) }
func (f *fakeEmulationProvider) SetFolders(folders []string) {
	f.folders = append([]string(nil), folders...)
}
func (f *fakeEmulationProvider) FolderProfiles() map[string]string {
	result := make(map[string]string, len(f.profiles))
	for folder, profile := range f.profiles {
		result[folder] = profile
	}
	return result
}
func (f *fakeEmulationProvider) SetFolderProfiles(profiles map[string]string) {
	f.profiles = make(map[string]string, len(profiles))
	for folder, profile := range profiles {
		f.profiles[folder] = profile
	}
}
func (f *fakeEmulationProvider) Catalog() []emutypes.EmulatorDefinition {
	return append([]emutypes.EmulatorDefinition(nil), f.custom...)
}
func (f *fakeEmulationProvider) SetCustom(definitions []emutypes.EmulatorDefinition) {
	f.custom = append([]emutypes.EmulatorDefinition(nil), definitions...)
}
func (f *fakeEmulationProvider) IsBuiltIn(string) bool { return false }
func (f *fakeEmulationProvider) Normalize(def emutypes.EmulatorDefinition) (emutypes.EmulatorDefinition, error) {
	for index := range def.Profiles {
		if def.Profiles[index].Executable == "" {
			def.Profiles[index].Executable = def.Executable
		}
		if def.Profiles[index].FlatpakID == "" {
			def.Profiles[index].FlatpakID = def.FlatpakID
		}
		for ext := range def.Profiles[index].Extensions {
			value := def.Profiles[index].Extensions[ext]
			if !strings.HasPrefix(value, ".") {
				def.Profiles[index].Extensions[ext] = "." + value
			}
		}
	}
	return def, nil
}
func (f *fakeEmulationProvider) FindEmulatorProfile(profileID string) (emutypes.EmulatorProfile, bool) {
	if profileID == "" {
		return emutypes.EmulatorProfile{}, false
	}
	return emutypes.FindEmulatorProfile(f.Catalog(), profileID)
}
