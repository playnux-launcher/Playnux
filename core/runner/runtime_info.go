package runner

import (
	"io"
	"os"
	"path/filepath"
	"strings"

	gamemodel "github.com/playnux/core/game"
)

// InstalledPlatform inspects a shallow portion of an installed game directory
// and identifies executable formats. It returns an empty string when both or
// neither platform is present.
func InstalledPlatform(game *gamemodel.Game) string {
	if game == nil || !game.IsInstalled || game.InstallDirectory == "" {
		return ""
	}
	var linux, windows bool
	_ = filepath.WalkDir(game.InstallDirectory, func(path string, entry os.DirEntry, err error) error {
		if err != nil {
			return nil
		}
		if entry.IsDir() {
			relative, _ := filepath.Rel(game.InstallDirectory, path)
			if relative != "." && strings.Count(relative, string(filepath.Separator)) >= 2 {
				return filepath.SkipDir
			}
			return nil
		}
		if !entry.Type().IsRegular() {
			return nil
		}
		name := strings.ToLower(entry.Name())
		for _, helper := range []string{"crash", "setup", "unins", "redist", "vcredist", "steamerror"} {
			if strings.Contains(name, helper) {
				return nil
			}
		}
		switch {
		case strings.HasSuffix(name, ".exe"):
			windows = windows || hasSignature(path, "MZ")
		case !strings.Contains(name, ".so") && !strings.HasSuffix(name, ".dll"):
			if info, err := entry.Info(); err == nil && info.Mode().Perm()&0111 != 0 {
				linux = linux || hasSignature(path, "\x7fELF")
			}
		}
		if linux && windows {
			return filepath.SkipAll
		}
		return nil
	})
	if linux && !windows {
		return "linux"
	}
	if windows && !linux {
		return "windows"
	}
	return ""
}

// RunnerNameFromPath extracts a display name for common Wine and Proton paths.
func RunnerNameFromPath(path string) string {
	if path == "" || strings.HasPrefix(path, "-") {
		return ""
	}
	leaf := filepath.Base(path)
	switch strings.ToLower(leaf) {
	case "wine", "wine64", "wine-preloader", "wine64-preloader", "wineserver":
		for dir := filepath.Dir(path); dir != "." && dir != "/"; dir = filepath.Dir(dir) {
			name := filepath.Base(dir)
			lower := strings.ToLower(name)
			if strings.Contains(lower, "proton") || strings.HasPrefix(lower, "wine-") {
				return name
			}
		}
		return "Wine"
	case "proton":
		name := filepath.Base(filepath.Dir(path))
		if strings.Contains(strings.ToLower(name), "proton") {
			return name
		}
		return "Proton · version undetected"
	}
	lower := strings.ToLower(leaf)
	if strings.HasPrefix(lower, "proton ") || strings.HasPrefix(lower, "proton-") ||
		strings.HasPrefix(lower, "ge-proton") || strings.HasPrefix(lower, "wine-") {
		return leaf
	}
	return ""
}

func hasSignature(path, signature string) bool {
	file, err := os.Open(path)
	if err != nil {
		return false
	}
	defer file.Close()
	header := make([]byte, len(signature))
	_, err = io.ReadFull(file, header)
	return err == nil && string(header) == signature
}
