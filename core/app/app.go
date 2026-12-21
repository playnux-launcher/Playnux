// Package app is the composition root and service facade of the Playnux Core.
// It wires domain services together and exposes the operations used by the UI.
// Domain processing belongs in focused packages such as library, artwork, and
// emulation; the host package translates Wails calls and owns the WebView.
package app

import (
	"context"
	"crypto/ed25519"
	"fmt"
	"github.com/playnux/core/api/system"
	"io/fs"
	"net/http"
	"os"
	"path/filepath"
	"reflect"
	"sort"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/playnux/core/artwork"
	"github.com/playnux/core/auth"
	"github.com/playnux/core/database"
	gameLibrary "github.com/playnux/core/library"
	"github.com/playnux/core/metadata"
	"github.com/playnux/core/plugins/api"
	pluginhost "github.com/playnux/core/plugins/host"
	"github.com/playnux/core/runner/applications"
	"github.com/playnux/core/runner/launcher"
	coreSettings "github.com/playnux/core/settings"
	coreSources "github.com/playnux/core/sources"
	sourcebuiltin "github.com/playnux/core/sources/builtin"
	"github.com/playnux/core/sources/contracts"
)

type StoreInfo = system.StoreInfo
type ApplicationStatus = system.ApplicationStatus

// App is the facade used by the Wails service.
type App struct {
	builtinThemeAssets fs.FS
	artworkDir         string
	dataDir            string
	db                 database.Persistence
	manager            *auth.Manager
	providers          map[string]store.StoreProvider
	builtinPlugins     map[string]struct{}
	plugins            *pluginhost.Registry
	apps               *applications.Registry
	launcher           *launcher.Launcher
	gameplayMu         sync.RWMutex
	gameplaySink       GameplaySink
	sessionsMu         sync.Mutex
	sessions           map[string]*playSession
	sessionsWG         sync.WaitGroup
	closing            atomic.Bool
	metadataMu         sync.Mutex
	preferencesMu      sync.RWMutex
	pickOneMu          sync.RWMutex
	pickOneHandler     func(context.Context, pluginapi.PickMode, []pluginapi.PickOption) (pluginapi.PickOption, error)
	imageSearchMu      sync.RWMutex
	imageSearchHandler ImageSearchHandler
	disabledPlugins    sync.Map
	gameDataJobs       chan gameDataJob
	gameDataQueueMu    sync.Mutex
	queuedGameData     map[string]struct{}
	gameDataAttempted  map[string]time.Time
	expiryScanRunning  bool
	downloadMu         sync.Mutex
	artwork            *artwork.Manager
	libraryService     *gameLibrary.Service
	storeService       *coreSources.Service
	metadataService    *metadata.Service
	settingsService    *coreSettings.Service
	gameDataRefreshers map[string]pluginapi.GameDataRefresher
	artworkActions     map[string]pluginapi.ArtworkActionProvider
	configured         map[string]bool
	catalogClient      *http.Client
	catalogSigningKeys map[string]ed25519.PublicKey
	catalogWarningMu   sync.Mutex
	catalogWarning     string
}

// SetBuiltinThemeAssets supplies the embedded theme package created by the
// frontend build. It must be set during app bootstrap before theme discovery
// or asset requests begin.
func (c *App) SetBuiltinThemeAssets(assets fs.FS) {
	if c != nil {
		c.builtinThemeAssets = assets
	}
}

// DefaultDBPath returns an explicit development override or
// ~/.config/playnux/playnux.db (the XDG equivalent).
func DefaultDBPath() (string, error) {
	if path := strings.TrimSpace(os.Getenv("PLAYNUX_DB_PATH")); path != "" {
		return filepath.Abs(path)
	}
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
	if err := sourcebuiltin.MigrateLegacyData(context.Background(), db); err != nil {
		_ = db.Close()
		return nil, err
	}

	artworkDir := ""
	if dbPath != ":memory:" && !strings.Contains(dbPath, "mode=memory") {
		artworkDir = filepath.Join(filepath.Dir(dbPath), "artwork")
	}
	byID := make(map[string]store.StoreProvider, len(providers))
	externalPluginIDs := make(map[string]struct{}, len(plugins))
	for _, plugin := range plugins {
		if plugin != nil {
			externalPluginIDs[plugin.Manifest().ID] = struct{}{}
		}
	}
	builtinPlugins := make(map[string]struct{})
	for _, provider := range providers {
		if _, isPlugin := provider.(pluginapi.Plugin); !isPlugin {
			continue
		}
		if _, external := externalPluginIDs[provider.ID()]; !external {
			builtinPlugins[provider.ID()] = struct{}{}
		}
	}
	apps := applications.NewRegistry()
	core := &App{
		artworkDir:        artworkDir,
		dataDir:           filepath.Dir(dbPath),
		db:                db,
		manager:           auth.NewManager(db, view, providers...),
		providers:         byID,
		builtinPlugins:    builtinPlugins,
		plugins:           registry,
		apps:              apps,
		configured:        make(map[string]bool),
		libraryService:    gameLibrary.New(db, byID),
		gameDataJobs:      make(chan gameDataJob, 2048),
		queuedGameData:    make(map[string]struct{}),
		gameDataAttempted: make(map[string]time.Time),
		sessions:          make(map[string]*playSession),
	}
	core.launcher = launcher.New(byID, processChecker{core: core}, sink)
	core.launcher.SetSessionSink(core)
	core.launcher.SetFailureHandler(core.launchFailed)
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
	storeGuard := storeCallGuard{app: core}
	core.manager.SetProviderCallGuard(storeGuard)
	core.storeService = coreSources.New(core.manager, providers, core.db, core.apps, core.libraryService, storeGuard)
	core.artwork = &artwork.Manager{Dir: artworkDir}
	core.metadataService = metadata.NewService(core.db, core.artwork, core.refreshMetadataSource, &core.downloadMu)
	core.metadataService.SetLocalSourcePredicate(func(id string) bool {
		provider := core.providers[id]
		local, ok := provider.(store.LocalProvider)
		return ok && local.IsLocal()
	})
	core.settingsService = coreSettings.New(core.db)
	if err := core.libraryService.Load(context.Background()); err != nil {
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
	c.closing.Store(true)
	c.launcher.Close()
	c.stopSessions()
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
