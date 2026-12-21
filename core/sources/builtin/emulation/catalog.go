// Package emulation detects installed emulators and builds a library from ROM
// folders. Profiles describe the launch command template, supported platforms
// and extensions, following the Playnite EmulatorProfile model.
package emulation

import (
	"fmt"
	"sort"
	"strings"

	emutypes "github.com/playnux/core/emulation/types"
)

// Emulator describes an installed emulator, either native or Flatpak.
type Emulator struct {
	ID        string
	Name      string
	Binary    string
	FlatpakID string
}

// Command returns the executable and arguments used to open a ROM.
func (e Emulator) Command(rom string) (string, []string) {
	if e.Binary != "" {
		return e.Binary, []string{rom}
	}
	if e.FlatpakID != "" {
		return "flatpak", []string{"run", e.FlatpakID, rom}
	}
	return "", nil
}

// EmulatorProfile, EmulatorDefinition and CustomEmulator live in models so
// the Core can read the catalog without importing this implementation. The
// aliases keep the package API for existing consumers.
type EmulatorProfile = emutypes.EmulatorProfile
type EmulatorDefinition = emutypes.EmulatorDefinition
type CustomEmulator = emutypes.CustomEmulator

// System associates a ROM folder family with preferred emulators.
type ConsoleSystem struct {
	Key        string
	Name       string
	Extensions []string
	Emulators  []string
}

var systems = []ConsoleSystem{
	{Key: "ps2", Name: "PlayStation 2", Extensions: []string{".iso", ".chd", ".bin", ".cue", ".zso"}, Emulators: []string{"pcsx2", "retroarch"}},
	{Key: "ps3", Name: "PlayStation 3", Extensions: []string{".iso", ".pkg", ".dec"}, Emulators: []string{"rpcs3"}},
	{Key: "switch", Name: "Nintendo Switch", Extensions: []string{".nsp", ".xci", ".nro"}, Emulators: []string{"ryujinx"}},
	{Key: "gamecube", Name: "Nintendo GameCube", Extensions: []string{".iso", ".gcm", ".rvz"}, Emulators: []string{"dolphin", "retroarch"}},
	{Key: "wii", Name: "Nintendo Wii", Extensions: []string{".iso", ".wbfs", ".rvz"}, Emulators: []string{"dolphin", "retroarch"}},
	{Key: "wiiu", Name: "Nintendo Wii U", Extensions: []string{".wud", ".wux", ".rpx"}, Emulators: []string{"cemu"}},
	{Key: "psp", Name: "PlayStation Portable", Extensions: []string{".iso", ".cso", ".chd"}, Emulators: []string{"ppsspp"}},
	{Key: "ps1", Name: "PlayStation", Extensions: []string{".bin", ".cue", ".chd", ".iso", ".pbp", ".m3u"}, Emulators: []string{"duckstation", "retroarch"}},
	{Key: "snes", Name: "Super Nintendo", Extensions: []string{".sfc", ".smc", ".fig", ".swc"}, Emulators: []string{"retroarch"}},
	{Key: "nes", Name: "Nintendo Entertainment System", Extensions: []string{".nes", ".fds", ".unf"}, Emulators: []string{"retroarch"}},
	{Key: "gba", Name: "Game Boy Advance", Extensions: []string{".gba"}, Emulators: []string{"retroarch"}},
	{Key: "gb", Name: "Game Boy", Extensions: []string{".gb", ".gbc"}, Emulators: []string{"retroarch"}},
	{Key: "n64", Name: "Nintendo 64", Extensions: []string{".n64", ".z64", ".v64"}, Emulators: []string{"retroarch"}},
	{Key: "nds", Name: "Nintendo DS", Extensions: []string{".nds"}, Emulators: []string{"melonds", "retroarch"}},
	{Key: "genesis", Name: "Mega Drive / Genesis", Extensions: []string{".md", ".gen", ".smd"}, Emulators: []string{"retroarch"}},
	{Key: "dreamcast", Name: "Dreamcast", Extensions: []string{".gdi", ".cdi", ".chd"}, Emulators: []string{"retroarch"}},
	{Key: "saturn", Name: "Sega Saturn", Extensions: []string{".chd", ".cue", ".bin"}, Emulators: []string{"retroarch"}},
	{Key: "arcade", Name: "Arcade", Extensions: []string{".zip", ".7z"}, Emulators: []string{"retroarch"}},
}

var aliases = map[string]string{
	"ps2": "ps2", "playstation2": "ps2",
	"ps3": "ps3", "playstation3": "ps3",
	"switch": "switch", "yuzu": "switch", "ryujinx": "switch",
	"gamecube": "gamecube", "gc": "gamecube", "ngc": "gamecube",
	"wii":  "wii",
	"wiiu": "wiiu", "cemu": "wiiu",
	"psp": "psp", "playstationportable": "psp",
	"ps1": "ps1", "psx": "ps1", "playstation": "ps1",
	"snes": "snes", "supernintendo": "snes",
	"nes": "nes", "famicom": "nes",
	"gba": "gba", "gameboyadvance": "gba",
	"gb": "gb", "gbc": "gb", "gameboy": "gb",
	"n64": "n64", "nintendo64": "n64",
	"nds": "nds", "ds": "nds", "melonds": "nds",
	"genesis": "genesis", "megadrive": "genesis", "mega-drive": "genesis",
	"dreamcast": "dreamcast",
	"saturn":    "saturn",
	"arcade":    "arcade", "mame": "arcade", "fbneo": "arcade",
}

type emulatorDef struct {
	Emulator
	Binaries   []string
	FlatpakIDs []string
}

var emulatorDefs = []emulatorDef{
	{Emulator: Emulator{ID: "retroarch", Name: "RetroArch"}, Binaries: []string{"retroarch"}, FlatpakIDs: []string{"org.libretro.RetroArch"}},
	{Emulator: Emulator{ID: "pcsx2", Name: "PCSX2"}, Binaries: []string{"pcsx2", "PCSX2"}, FlatpakIDs: []string{"net.pcsx2.PCSX2"}},
	{Emulator: Emulator{ID: "rpcs3", Name: "RPCS3"}, Binaries: []string{"rpcs3"}, FlatpakIDs: []string{"net.rpcs3.RPCS3"}},
	{Emulator: Emulator{ID: "dolphin", Name: "Dolphin"}, Binaries: []string{"dolphin-emu", "dolphin"}, FlatpakIDs: []string{"org.DolphinEmu.dolphin-emu"}},
	{Emulator: Emulator{ID: "duckstation", Name: "DuckStation"}, Binaries: []string{"duckstation-qt", "duckstation"}, FlatpakIDs: []string{"org.duckstation.DuckStation"}},
	{Emulator: Emulator{ID: "ryujinx", Name: "Ryujinx"}, Binaries: []string{"ryujinx", "Ryujinx"}, FlatpakIDs: []string{"io.github.ryujinx.Ryujinx", "org.ryujinx.Ryujinx"}},
	{Emulator: Emulator{ID: "ppsspp", Name: "PPSSPP"}, Binaries: []string{"ppsspp", "PPSSPPSDL", "PPSSPPQt"}, FlatpakIDs: []string{"org.ppsspp.PPSSPP"}},
	{Emulator: Emulator{ID: "cemu", Name: "Cemu"}, Binaries: []string{"cemu", "Cemu"}, FlatpakIDs: []string{"info.cemu.Cemu"}},
	{Emulator: Emulator{ID: "melonds", Name: "melonDS"}, Binaries: []string{"melonds", "melonDS"}, FlatpakIDs: []string{"net.kuribo64.melonDS"}},
}

// Argument templates used by detected emulators. {ImagePath} and %ROM% are
// replaced with the absolute ROM path; if neither is present the ROM is
// appended at the end.
var argsTemplates = map[string]string{
	"retroarch":   `-f "{ImagePath}"`,
	"pcsx2":       `--fullscreen --batch "{ImagePath}"`,
	"rpcs3":       `"{ImagePath}"`,
	"dolphin":     `-b -e "{ImagePath}"`,
	"duckstation": `-fullscreen "{ImagePath}"`,
	"ryujinx":     `"{ImagePath}"`,
	"ppsspp":      `--fullscreen "{ImagePath}"`,
	"cemu":        `-f -g "{ImagePath}"`,
	"melonds":     `"{ImagePath}"`,
}

// IsBuiltInEmulator reports whether an emulator ID belongs to the catalog
// shipped with Playnux.
func IsBuiltInEmulator(id string) bool {
	id = normalizeID(id)
	for _, def := range emulatorDefs {
		if def.ID == id {
			return true
		}
	}
	return false
}

// IsEmulatorApplication identifies installed emulator applications, separately
// from ROMs, so they are not imported as regular desktop games.
func IsEmulatorApplication(id string) bool {
	for _, emulator := range emulatorDefs {
		for _, names := range [][]string{emulator.Binaries, emulator.FlatpakIDs} {
			for _, name := range names {
				if strings.EqualFold(id, name) {
					return true
				}
			}
		}
	}
	return false
}

// Catalog combines detected built-in emulators with user-defined ones.
// Built-in emulators are ONLY included if they are actually detected on the host
// system, ensuring no phantom emulators or uninstalled software are displayed.
func Catalog(available map[string]Emulator, custom []EmulatorDefinition) []EmulatorDefinition {
	definitions := make([]EmulatorDefinition, 0, len(available)+len(custom))
	for _, system := range systems {
		for rank, emulatorID := range system.Emulators {
			// If the emulator is not installed/detected, do not create or show it!
			if _, ok := available[emulatorID]; !ok {
				continue
			}
			def := definitionFor(emulatorID, available)
			if def == nil || !def.Detected() || hasProfileFor(def.Profiles, system.Key) {
				continue
			}
			profile := profileFor(def, system, rank)
			for index := range definitions {
				if definitions[index].ID == def.ID {
					definitions[index].Profiles = append(definitions[index].Profiles, profile)
					def = nil
					break
				}
			}
			if def == nil {
				continue
			}
			def.Profiles = []EmulatorProfile{profile}
			definitions = append(definitions, *def)
		}
	}
	// Emulators detected on the system without an auto-mapped system are listed
	// so the user can bind folders or custom profiles to them.
	for _, def := range emulatorDefs {
		emulator, isAvailable := available[def.ID]
		if !isAvailable || (emulator.Binary == "" && emulator.FlatpakID == "") {
			continue
		}
		found := false
		for _, existing := range definitions {
			if existing.ID == def.ID {
				found = true
				break
			}
		}
		if found {
			continue
		}
		definitions = append(definitions, EmulatorDefinition{
			ID:         emulator.ID,
			Name:       emulator.Name,
			Executable: emulator.Binary,
			FlatpakID:  emulator.FlatpakID,
		})
	}
	for _, customDef := range custom {
		normalized, err := normalizeCustom(customDef)
		if err != nil {
			continue
		}
		definitions = append(definitions, normalized)
	}
	sort.SliceStable(definitions, func(i, j int) bool {
		if definitions[i].Detected() != definitions[j].Detected() {
			return definitions[i].Detected()
		}
		return strings.ToLower(definitions[i].Name) < strings.ToLower(definitions[j].Name)
	})
	return definitions
}

func definitionFor(id string, available map[string]Emulator) *EmulatorDefinition {
	for _, def := range emulatorDefs {
		if def.ID != id {
			continue
		}
		emulator := available[id]
		if emulator.ID == "" {
			emulator = def.Emulator
		}
		return &EmulatorDefinition{
			ID:         emulator.ID,
			Name:       emulator.Name,
			Executable: emulator.Binary,
			FlatpakID:  emulator.FlatpakID,
		}
	}
	return nil
}

func profileFor(def *EmulatorDefinition, system ConsoleSystem, rank int) EmulatorProfile {
	return EmulatorProfile{
		ProfileID:     fmt.Sprintf("%s:%s", def.ID, system.Key),
		EmulatorID:    def.ID,
		Name:          fmt.Sprintf("%s - %s", def.Name, system.Name),
		Platforms:     []string{system.Name},
		Extensions:    append([]string(nil), system.Extensions...),
		Executable:    def.Executable,
		FlatpakID:     def.FlatpakID,
		ArgsTemplate:  argsTemplates[def.ID],
		FolderAliases: folderAliases(system.Key),
		Priority:      rank,
		Builtin:       true,
	}
}

func hasProfileFor(profiles []EmulatorProfile, key string) bool {
	suffix := ":" + key
	for _, profile := range profiles {
		if strings.HasSuffix(profile.ProfileID, suffix) {
			return true
		}
	}
	return false
}

func folderAliases(key string) []string {
	result := []string{key}
	for alias, target := range aliases {
		if target == key && alias != key {
			result = append(result, alias)
		}
	}
	sort.Strings(result)
	return result
}

// FindEmulatorProfile returns a profile from the catalog by its ID.
func FindEmulatorProfile(catalog []EmulatorDefinition, profileID string) (EmulatorProfile, bool) {
	return emutypes.FindEmulatorProfile(catalog, profileID)
}
