package emulation

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"

	emutypes "github.com/playnux/core/emulation/types"
	gamemodel "github.com/playnux/core/game"
	"github.com/playnux/core/plugins/api"
	"github.com/playnux/core/sources/contracts"
)

// IsBuiltIn reports whether an emulator belongs to the catalog shipped with
// Playnux. Exposed as a method for the EmulationLibrary contract.
func (p *Provider) IsBuiltIn(id string) bool { return IsBuiltInEmulator(id) }

// Normalize validates a user-defined emulator.
func (p *Provider) Normalize(def EmulatorDefinition) (EmulatorDefinition, error) {
	return NormalizeCustom(def)
}

// FindEmulatorProfile looks up a profile in the provider's current catalog.
func (p *Provider) FindEmulatorProfile(profileID string) (EmulatorProfile, bool) {
	return emutypes.FindEmulatorProfile(p.Catalog(), profileID)
}

// Provider is the local source of emulation games.
type Provider struct {
	mu             sync.RWMutex
	actionMu       sync.Mutex
	folders        []string
	folderProfiles map[string]string
	custom         []EmulatorDefinition
	catalog        []EmulatorDefinition
	catalogReady   bool
	detector       EmulatorDetector
	dataAPI        pluginapi.PluginDataAPI
	libraryAPI     pluginapi.GameLibraryAPI
}

func NewProvider() *Provider {
	return &Provider{
		detector:       defaultDetector(),
		folderProfiles: make(map[string]string),
	}
}

func (p *Provider) ID() string   { return "emulation" }
func (p *Provider) Name() string { return "Emulators" }

func (p *Provider) IsLocal() bool                                           { return true }
func (p *Provider) UseCredentials(context.Context, store.Credentials) error { return nil }
func (p *Provider) IsAuthenticated() bool                                   { return true }

// SetFolders replaces extra ROM folders. Standard EmuDeck folders are always
// checked, and mapped folders use their chosen emulator profile.
func (p *Provider) SetFolders(folders []string) {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.folders = cleanFolders(folders)
}

func (p *Provider) Folders() []string {
	p.mu.RLock()
	defer p.mu.RUnlock()
	return append([]string(nil), p.folders...)
}

// SetFolderProfiles maps extra ROM folders to a specific emulator profile.
func (p *Provider) SetFolderProfiles(mapping map[string]string) {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.folderProfiles = make(map[string]string, len(mapping))
	for folder, profileID := range mapping {
		if folder = filepath.Clean(strings.TrimSpace(folder)); folder != "" {
			p.folderProfiles[folder] = profileID
		}
	}
}

func (p *Provider) FolderProfiles() map[string]string {
	p.mu.RLock()
	defer p.mu.RUnlock()
	result := make(map[string]string, len(p.folderProfiles))
	for folder, profileID := range p.folderProfiles {
		result[folder] = profileID
	}
	return result
}

// SetCustom replaces the user-defined emulators and refreshes the catalog.
func (p *Provider) SetCustom(definitions []EmulatorDefinition) {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.custom = normalizeCustomList(definitions)
	p.catalogReady = false
}

func normalizeCustomList(definitions []EmulatorDefinition) []EmulatorDefinition {
	result := make([]EmulatorDefinition, 0, len(definitions))
	for _, definition := range definitions {
		normalized, err := normalizeCustom(definition)
		if err == nil {
			result = append(result, normalized)
		}
	}
	return result
}

// Catalog returns detected and custom emulators with their profiles.
func (p *Provider) Catalog() []EmulatorDefinition {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.ensureCatalogLocked()
	return cloneCatalog(p.catalog)
}

func (p *Provider) ensureCatalogLocked() {
	if p.catalogReady {
		return
	}
	p.catalog = Catalog(p.detector.Detect(), p.custom)
	p.catalogReady = true
}

func cloneCatalog(catalog []EmulatorDefinition) []EmulatorDefinition {
	result := make([]EmulatorDefinition, len(catalog))
	for index, definition := range catalog {
		result[index] = definition
		result[index].Profiles = append([]EmulatorProfile(nil), definition.Profiles...)
	}
	return result
}

// DefaultRoots returns the usual Linux ROM locations.
func DefaultRoots() []string {
	home, err := os.UserHomeDir()
	if err != nil {
		return nil
	}
	return []string{
		filepath.Join(home, "ROMs"),
		filepath.Join(home, "Emulation/roms"),
		filepath.Join(home, "Emulation"),
		filepath.Join(home, ".local/share/Emulation/roms"),
	}
}

func (p *Provider) ListOwnedGames(ctx context.Context) ([]*gamemodel.Game, error) {
	if p.pluginDataAPI() != nil {
		if _, err := p.savedState(ctx); err != nil {
			return nil, err
		}
	}
	p.mu.Lock()
	extra := append([]string(nil), p.folders...)
	folderProfiles := make(map[string]string, len(p.folderProfiles))
	for folder, profileID := range p.folderProfiles {
		folderProfiles[folder] = profileID
	}
	p.ensureCatalogLocked()
	catalog := cloneCatalog(p.catalog)
	p.mu.Unlock()

	roots := append(DefaultRoots(), extra...)
	return scanCatalog(roots, folderProfiles, catalog), nil
}

func (p *Provider) LaunchCommand(game *gamemodel.Game) (string, []string, error) {
	if game == nil {
		return "", nil, fmt.Errorf("emulation: invalid game")
	}
	if strings.TrimSpace(game.Executable) == "" {
		return "", nil, fmt.Errorf("emulation: no emulator available for %s", game.Name)
	}
	return game.Executable, append([]string(nil), game.Arguments...), nil
}

func (p *Provider) UninstallCommand(*gamemodel.Game) (string, []string, error) {
	return "", nil, fmt.Errorf("emulation: remove the ROM manually from its folder")
}

func (p *Provider) InstallCommand(*gamemodel.Game) (string, []string, error) {
	return "", nil, fmt.Errorf("emulation: copy the ROM into its folder")
}

// FolderScope lets the Core clean up the cards of a removed folder.
func (p *Provider) FolderScope(folder string) store.FolderScope {
	return store.FolderScope{Source: "Emulation", GameIDPrefix: "rom:" + folder + "/"}
}

func (p *Provider) Unifiable() bool { return false }
