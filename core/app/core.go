// Package app is the master service of the Playnux Core. It orchestrates the
// database, providers, metadata, and runners without depending on Wails or CGO.
//
// All database, provider, login, and launch logic lives here so it can be tested
// with plain `go test`; the host package only translates Wails calls and takes
// care of the WebView.
package app

import (
	"context"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"reflect"
	"sort"
	"strings"
	"sync"

	"github.com/playnux/core/auth"
	"github.com/playnux/core/database"
	"github.com/playnux/core/metadata"
	"github.com/playnux/core/pluginapi"
	"github.com/playnux/core/pluginhost"
	"github.com/playnux/core/runner/applications"
	"github.com/playnux/core/runner/launcher"
	"github.com/playnux/core/store"
)

const (
	settingLocalFolders = "local.folders"
	settingROMFolders   = "emulation.folders"
)

// StoreInfo is the summarized state of a store for the sidebar.
type StoreInfo struct {
	ID                     string              `json:"id"`
	Name                   string              `json:"name"`
	Connected              bool                `json:"connected"`
	Clients                []ApplicationStatus `json:"clients"`
	APIKeySaved            bool                `json:"api_key_saved"`
	AccountID              string              `json:"account_id,omitempty"`
	LoginUnavailableReason string              `json:"login_unavailable_reason,omitempty"`
}

type ApplicationStatus struct {
	Name      string `json:"name"`
	Installed bool   `json:"installed"`
}

// App is the facade used by the Wails service.
type App struct {
	artworkDir             string
	dataDir                string
	db                     dataStore
	manager                *auth.Manager
	providers              map[string]store.StoreProvider
	plugins                *pluginhost.Registry
	apps                   *applications.Registry
	launcher               *launcher.Launcher
	metadataMu             sync.Mutex
	compatibilityRefreshes sync.Map
	disabledPlugins        sync.Map
	downloadMu             sync.Mutex
	libraryMu              sync.RWMutex
	library                LibrarySettings
	metadata               *metadata.Service
	artwork                *metadata.ArtworkManager
	compatibility          []pluginapi.CompatibilityPlugin
	configured             map[string]bool
	catalogClient          *http.Client
}

// DefaultDBPath returns ~/.config/playnux/playnux.db (or the XDG equivalent).
func DefaultDBPath() (string, error) {
	dir, err := os.UserConfigDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(dir, "playnux", "playnux.db"), nil
}

// New opens the database and builds the Core with the stores and plugins given
// by the composition point. The Core knows no concrete implementation: only the
// pluginapi contracts.
func New(dbPath string, view auth.WebView, sink launcher.Sink, providers []store.StoreProvider, plugins []pluginapi.Plugin) (*App, error) {
	return newApp(dbPath, view, sink, providers, plugins)
}

// NewWithProviders allows injecting fake providers in tests, without plugins.
func NewWithProviders(dbPath string, view auth.WebView, sink launcher.Sink, providers ...store.StoreProvider) (*App, error) {
	return newApp(dbPath, view, sink, providers, nil)
}

func newApp(dbPath string, view auth.WebView, sink launcher.Sink, providers []store.StoreProvider, plugins []pluginapi.Plugin) (*App, error) {
	registry := pluginhost.NewRegistry()
	for _, plugin := range plugins {
		if err := registry.Register(plugin); err != nil {
			return nil, fmt.Errorf("register plugin %q: %w", plugin.Manifest().ID, err)
		}
	}
	// Stores are plugins too: the same manifest that declares capabilities
	// appears in the plugin list, without a second metadata table. A store
	// loaded from a .so arrives in both lists; registering it again would
	// break initialization, so the second pass only checks that it is the
	// same manifest.
	for _, provider := range providers {
		plugin, ok := provider.(pluginapi.Plugin)
		if !ok {
			continue
		}
		manifest := plugin.Manifest()
		if manifest.ID != provider.ID() {
			return nil, fmt.Errorf("store %q declares plugin %q", provider.ID(), manifest.ID)
		}
		if existing, exists := registry.Get(manifest.ID); exists {
			if !reflect.DeepEqual(existing.Manifest(), manifest) {
				return nil, fmt.Errorf("store %q: manifest differs from the already registered plugin", manifest.ID)
			}
			continue
		}
		if err := registry.Register(plugin); err != nil {
			return nil, fmt.Errorf("register store %q: %w", manifest.ID, err)
		}
	}

	if dbPath != ":memory:" && !strings.Contains(dbPath, "mode=memory") {
		if err := os.MkdirAll(filepath.Dir(dbPath), 0o700); err != nil {
			return nil, fmt.Errorf("create database directory: %w", err)
		}
	}
	db, err := database.Open(dbPath)
	if err != nil {
		return nil, err
	}

	artworkDir := ""
	if dbPath != ":memory:" && !strings.Contains(dbPath, "mode=memory") {
		artworkDir = filepath.Join(filepath.Dir(dbPath), "artwork")
	}
	byID := make(map[string]store.StoreProvider, len(providers))
	apps := applications.NewRegistry()
	core := &App{
		artworkDir: artworkDir,
		dataDir:    filepath.Dir(dbPath),
		db:         db,
		manager:    auth.NewManager(db, view, providers...),
		providers:  byID,
		plugins:    registry,
		apps:       apps,
		configured: make(map[string]bool),
	}
	core.launcher = launcher.New(byID, processChecker{core: core}, sink)
	core.launcher.SetPluginFailureHandler(func(id string, err error) {
		name := id
		if plugin, ok := core.plugins.Get(id); ok {
			name = plugin.Manifest().Name
		}
		core.disablePlugin(id, name, err)
	})
	for _, provider := range providers {
		byID[provider.ID()] = provider
		if managed, ok := provider.(store.ApplicationProvider); ok {
			apps.Register(managed.ApplicationRequirements())
			managed.SetApplicationCommand(apps.Command)
		}
	}
	if err := core.loadFolders(context.Background()); err != nil {
		_ = db.Close()
		return nil, err
	}
	if err := core.loadEmulation(context.Background()); err != nil {
		_ = db.Close()
		return nil, err
	}
	core.artwork = &metadata.ArtworkManager{
		Dir:        artworkDir,
		DB:         db,
		DownloadMu: &core.downloadMu,
		Search: func(ctx context.Context, query, field string) ([]metadata.WebImage, error) {
			return core.metadataService().SearchArtwork(ctx, query, field)
		},
		Lookup: func(ctx context.Context, id, field string) (string, error) {
			game, err := core.db.GetGame(ctx, id)
			if err != nil {
				return "", err
			}
			return core.metadataService().LookupArtwork(ctx, game.Name, field)
		},
	}
	if err := core.loadSelection(context.Background()); err != nil {
		_ = db.Close()
		return nil, err
	}
	if err := core.loadLibrarySettings(context.Background()); err != nil {
		_ = db.Close()
		return nil, err
	}
	if err := core.loadPlugins(context.Background()); err != nil {
		_ = db.Close()
		return nil, err
	}
	return core, nil
}

func (c *App) Close() error {
	if c == nil {
		return nil
	}
	c.launcher.Close()
	return c.db.Close()
}

// providerIDs returns the registered IDs in a stable order.
func (c *App) providerIDs() []string {
	ids := make([]string, 0, len(c.providers))
	for id := range c.providers {
		ids = append(ids, id)
	}
	sort.Strings(ids)
	return ids
}

// localLibrary finds the system games source by capability, without depending
// on a plugin ID.
func (c *App) localLibrary() (store.LocalLibrary, string) {
	for _, id := range c.providerIDs() {
		if library, ok := c.providers[id].(store.LocalLibrary); ok {
			return library, id
		}
	}
	return nil, ""
}

// emulationLibrary finds the emulation source by capability.
func (c *App) emulationLibrary() (store.EmulationLibrary, string) {
	for _, id := range c.providerIDs() {
		if library, ok := c.providers[id].(store.EmulationLibrary); ok {
			return library, id
		}
	}
	return nil, ""
}

// metadataService returns the current metadata service. Credentials can change
// at runtime, so every lookup reads the current pointer.
func (c *App) metadataService() *metadata.Service {
	c.metadataMu.Lock()
	defer c.metadataMu.Unlock()
	return c.metadata
}
