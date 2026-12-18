package linux

import (
	"path/filepath"
	"slices"
	"strings"

	gamemodel "github.com/playnux/core/game"
)

// emulatorApplications lists known emulator binaries/IDs. They do not enter
// the library as native games; the emulation catalog is an external plugin and
// cannot be imported by the built-in local support.
var emulatorApplications = []string{
	"retroarch", "org.libretro.RetroArch",
	"pcsx2", "PCSX2", "net.pcsx2.PCSX2",
	"rpcs3", "net.rpcs3.RPCS3",
	"dolphin-emu", "dolphin", "org.DolphinEmu.dolphin-emu",
	"duckstation-qt", "duckstation", "org.duckstation.DuckStation",
	"ryujinx", "Ryujinx", "io.github.ryujinx.Ryujinx", "org.ryujinx.Ryujinx",
	"ppsspp", "PPSSPPSDL", "PPSSPPQt", "org.ppsspp.PPSSPP",
	"cemu", "Cemu", "info.cemu.Cemu",
	"melonds", "melonDS", "net.kuribo64.melonDS",
}

func isEmulatorApplication(id string) bool {
	for _, name := range emulatorApplications {
		if strings.EqualFold(id, name) {
			return true
		}
	}
	return false
}

var clientIDs = []string{
	"steam", "steam-native", "steam-runtime", "com.valvesoftware.steam",
	"heroic", "heroic-games-launcher", "com.heroicgameslauncher.hgl",
	"legendary", "lutris", "net.lutris.lutris", "bottles", "com.usebottles.bottles",
	"gog-galaxy", "galaxyclient", "epicgameslauncher",
	"playnux", "org.playnux.playnux",
	"itch", "itch.io", "io.itch.itch",
	"prismlauncher", "org.prismlauncher.prismlauncher", "minecraft-launcher",
	"gdlauncher", "atlauncher", "technic-launcher", "modrinth", "curseforge",
	"emudeck", "retrodeck", "steam-rom-manager", "protonup-qt",
	"protontricks", "mangohud", "goverlay", "gamescope",
}

var toolWords = []string{
	"launcher", "updater", "installer", "uninstaller", "emulator",
	"retroarch", "protonup", "protontricks", "steam rom manager",
	"playonlinux", "portproton", "faugus", "gamehub",
	// Modding/development tools that show up with the Game category in the
	// menu (e.g. The Witcher Redkit) and are not real games.
	"redkit", "modkit", "red kit", "mod kit", "creation kit", "mod manager",
	"mod organizer", "vortex", "wabbajack", "toolkit", "sdk", "editor",
	"benchmark", "dedicated server", "server browser", "game tools",
}

func isLibraryTool(name string) bool {
	name = strings.ToLower(filepath.Base(name))
	for _, suffix := range []string{".desktop", ".appimage", ".sh", ".exe", ".x86_64"} {
		name = strings.TrimSuffix(name, suffix)
	}
	if slices.Contains(clientIDs, name) || isEmulatorApplication(name) {
		return true
	}
	for _, word := range toolWords {
		if strings.Contains(name, word) {
			return true
		}
	}
	return false
}

// isToolCategory recognizes menu entries marked as Game that are actually
// development utilities (editors, mod kits, SDKs).
func isToolCategory(categories []string) bool {
	for _, category := range categories {
		switch strings.ToLower(strings.TrimSpace(category)) {
		case "development", "utility", "settings", "system", "packagemanager":
			return true
		}
	}
	return false
}

// IsImportedLibraryTool also recognizes older scanner entries already stored in the database.
// IsLibraryExtra applies the classification through the LibraryClassifier contract.
func (p *Provider) IsLibraryExtra(game *gamemodel.Game) bool {
	return IsImportedLibraryTool(game)
}

func IsImportedLibraryTool(game *gamemodel.Game) bool {
	if game == nil || game.PluginID != "linux" {
		return false
	}
	switch game.Source {
	case "Linux":
		return isLibraryTool(game.GameID) || (len(game.Arguments) == 0 && isLibraryTool(game.Executable))
	case "Flatpak":
		return isLibraryTool(game.GameID)
	case "Local":
		path, ok := strings.CutPrefix(game.GameID, "local:")
		return !ok || isLibraryTool(path) || isStoreLibraryPath(path)
	default:
		return false
	}
}
