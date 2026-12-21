package emulation

import (
	"os"
	"path/filepath"
	"sort"
	"strings"

	gamemodel "github.com/playnux/core/game"
)

// scanCatalog walks the roots and assigns each ROM to the best profile.
// Folders with an explicit profile are scanned only with that profile.
func scanCatalog(roots []string, folderProfiles map[string]string, catalog []EmulatorDefinition) []*gamemodel.Game {
	seen := make(map[string]bool)
	var games []*gamemodel.Game
	profiles := usableProfiles(catalog)

	for _, root := range cleanFolders(roots) {
		pick := func(path string) (EmulatorProfile, bool) { return bestProfile(path, profiles) }
		if profileID := folderProfiles[root]; profileID != "" {
			profile, found := FindEmulatorProfile(catalog, profileID)
			if !found || (profile.Executable == "" && profile.FlatpakID == "") {
				continue
			}
			pick = func(path string) (EmulatorProfile, bool) { return profile, profile.Supports(path) }
		}
		games = append(games, scanRoot(root, folderProfiles, pick, seen)...)
	}

	sort.Slice(games, func(i, j int) bool {
		return strings.ToLower(games[i].Name) < strings.ToLower(games[j].Name)
	})
	return games
}

func usableProfiles(catalog []EmulatorDefinition) []EmulatorProfile {
	var result []EmulatorProfile
	for _, definition := range catalog {
		for _, profile := range definition.Profiles {
			if profile.Executable == "" && profile.FlatpakID == "" {
				continue
			}
			result = append(result, profile)
		}
	}
	sort.SliceStable(result, func(i, j int) bool { return result[i].Priority < result[j].Priority })
	return result
}

func scanRoot(root string, folderProfiles map[string]string, pick func(string) (EmulatorProfile, bool), seen map[string]bool) []*gamemodel.Game {
	// WalkDir does not follow a symlink at the root. Keep the configured path
	// for game IDs and the launch command even when the root points elsewhere.
	resolved, err := filepath.EvalSymlinks(root)
	if err != nil {
		return nil
	}
	if info, err := os.Stat(resolved); err != nil || !info.IsDir() {
		return nil
	}
	var games []*gamemodel.Game
	_ = filepath.WalkDir(resolved, func(path string, entry os.DirEntry, walkErr error) error {
		if walkErr != nil {
			return nil
		}
		relative, err := filepath.Rel(resolved, path)
		if err != nil {
			return err
		}
		path = filepath.Join(root, relative)
		if entry.IsDir() {
			if path != root && (strings.HasPrefix(entry.Name(), ".") || folderProfiles[path] != "") {
				return filepath.SkipDir
			}
			return nil
		}
		if game, ok := scanFile(path, entry, pick, seen); ok {
			games = append(games, game)
		}
		return nil
	})
	return games
}

func scanFile(path string, entry os.DirEntry, pick func(string) (EmulatorProfile, bool), seen map[string]bool) (*gamemodel.Game, bool) {
	if entry.Type()&os.ModeSymlink != 0 || seen[path] {
		return nil, false
	}
	profile, ok := pick(path)
	if !ok {
		return nil, false
	}
	info, err := entry.Info()
	if err != nil {
		return nil, false
	}
	executable, args, err := profile.Command(path)
	if err != nil {
		return nil, false
	}
	platform := "Emulation"
	platforms := profile.Platforms
	if len(platforms) > 0 {
		platform = platforms[0]
	}
	seen[path] = true
	game := &gamemodel.Game{
		GameID:           "rom:" + path,
		PluginID:         "emulation",
		Source:           "Emulation",
		Name:             romName(path),
		SortingName:      romName(path),
		IsInstalled:      true,
		InstallDirectory: filepath.Dir(path),
		InstallSize:      uint64(info.Size()),
		Platforms:        append([]string(nil), platforms...),
		Tags:             []string{"ROM", platform},
		Executable:       executable,
		Arguments:        args,
	}
	if profile.Name != "" {
		game.Tags = append(game.Tags, profile.Name)
	}
	return game, true
}

func bestProfile(path string, profiles []EmulatorProfile) (EmulatorProfile, bool) {
	components := pathComponents(path)
	var chosen EmulatorProfile
	found := false
	for _, profile := range profiles {
		if !profile.Supports(path) {
			continue
		}
		if !folderMatches(profile.FolderAliases, components) {
			continue
		}
		if !found || profile.Priority < chosen.Priority {
			chosen = profile
			found = true
		}
	}
	return chosen, found
}

func pathComponents(path string) map[string]bool {
	parts := strings.Split(filepath.ToSlash(filepath.Dir(path)), "/")
	result := make(map[string]bool, len(parts))
	for _, part := range parts {
		result[normalizeAlias(part)] = true
	}
	return result
}

func folderMatches(folderAliases []string, components map[string]bool) bool {
	for _, alias := range folderAliases {
		if components[normalizeAlias(alias)] {
			return true
		}
	}
	return false
}

func romName(path string) string {
	base := strings.TrimSuffix(filepath.Base(path), filepath.Ext(path))
	// ROM dump filenames commonly append bracketed catalog IDs, revisions,
	// regions, and hashes. Strip those tags while retaining punctuation that
	// belongs to the title itself (for example, "Mario Kart 8 Deluxe").
	for {
		start := strings.LastIndex(base, "[")
		if start < 0 || !strings.HasSuffix(base, "]") {
			break
		}
		base = strings.TrimSpace(base[:start])
	}
	base = strings.NewReplacer("_", " ", ".", " ").Replace(base)
	return strings.Join(strings.Fields(base), " ")
}

func contains(list []string, value string) bool {
	for _, item := range list {
		if item == value {
			return true
		}
	}
	return false
}

func cleanFolders(folders []string) []string {
	seen := make(map[string]bool)
	result := make([]string, 0, len(folders))
	for _, folder := range folders {
		folder = filepath.Clean(strings.TrimSpace(folder))
		if folder == "" || folder == "." || seen[folder] {
			continue
		}
		seen[folder] = true
		result = append(result, folder)
	}
	sort.Strings(result)
	return result
}
