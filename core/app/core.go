// Package app é o serviço mestre do Core do Playnux. Ele orquestra banco,
// provedores, metadados e runners sem depender de Wails ou CGO.
//
// Toda a lógica de banco, provedores, login e lançamento fica aqui para que
// possa ser testada com `go test` normal; o pacote host só traduz chamadas
// Wails e cuida da WebView.
package app

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"

	"github.com/playnux/core/auth"
	"github.com/playnux/core/database"
	"github.com/playnux/core/metadata"
	"github.com/playnux/core/metadata/anticheat"
	"github.com/playnux/core/metadata/protondb"
	"github.com/playnux/core/metadata/steamgriddb"
	"github.com/playnux/core/runner/applications"
	"github.com/playnux/core/runner/gameproc"
	"github.com/playnux/core/runner/launcher"
	"github.com/playnux/core/store"
	"github.com/playnux/core/store/builtins/emulation"
	"github.com/playnux/core/store/builtins/epic"
	"github.com/playnux/core/store/builtins/gog"
	"github.com/playnux/core/store/builtins/linux"
	"github.com/playnux/core/store/builtins/steam"
	"github.com/playnux/core/store/builtins/xbox"
)

const (
	settingLocalFolders = "local.folders"
	settingROMFolders   = "emulation.folders"
)

// StoreInfo é o estado resumido de uma loja para a barra lateral.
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

// Core é a fachada usada pelo serviço Wails.
type App struct {
	artworkDir string
	dataDir    string
	db         dataStore
	manager    *auth.Manager
	providers  map[string]store.StoreProvider
	launcher   *launcher.Launcher
	metadataMu sync.Mutex
	downloadMu sync.Mutex
	libraryMu  sync.RWMutex
	library    LibrarySettings
	metadata   *metadata.Service
	artwork    *metadata.ArtworkManager
	linux      *linux.Provider
	emulation  *emulation.Provider
	protonDB   *protondb.Client
	antiCheat  *anticheat.Client
}

// DefaultDBPath devolve ~/.config/playnux/playnux.db (ou o equivalente XDG).
func DefaultDBPath() (string, error) {
	dir, err := os.UserConfigDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(dir, "playnux", "playnux.db"), nil
}

// DefaultProviders registra todas as lojas suportadas pelo Playnux.
func DefaultProviders() []store.StoreProvider {
	return []store.StoreProvider{
		steam.NewSteamProvider(),
		epic.NewEpicProvider(),
		gog.NewGOGProvider(),
		xbox.NewXboxProvider(),
		linux.NewProvider(),
		emulation.NewProvider(),
	}
}

// New abre o banco e monta o Core com os provedores padrão.
func New(dbPath string, view auth.WebView, sink launcher.Sink) (*App, error) {
	return NewWithProviders(dbPath, view, sink, DefaultProviders()...)
}

// NewWithProviders permite injetar provedores fakes nos testes.
func NewWithProviders(dbPath string, view auth.WebView, sink launcher.Sink, providers ...store.StoreProvider) (*App, error) {
	if dbPath != ":memory:" && !strings.Contains(dbPath, "mode=memory") {
		if err := os.MkdirAll(filepath.Dir(dbPath), 0o700); err != nil {
			return nil, fmt.Errorf("criar diretório do banco: %w", err)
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
	core := &App{
		artworkDir: artworkDir,
		dataDir:    filepath.Dir(dbPath),
		db:         db,
		manager:    auth.NewManager(db, view, providers...),
		providers:  byID,
		launcher:   launcher.New(byID, gameproc.NewScanner(), sink),
		protonDB:   protondb.NewClient(),
		antiCheat:  anticheat.NewClient(),
	}
	for _, provider := range providers {
		byID[provider.ID()] = provider
		if managed, ok := provider.(store.ApplicationProvider); ok {
			managed.SetApplicationCommand(applications.Command)
		}
		switch typed := provider.(type) {
		case *linux.Provider:
			core.linux = typed
		case *emulation.Provider:
			core.emulation = typed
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
			core.metadataMu.Lock()
			provider, ok := core.metadata.Art.(interface {
				SearchImages(context.Context, string, string) ([]steamgriddb.ImageChoice, error)
			})
			core.metadataMu.Unlock()
			if !ok {
				return nil, fmt.Errorf("cadastre a chave em Configurações → SteamGridDB")
			}
			items, err := provider.SearchImages(ctx, query, field)
			if err != nil {
				return nil, err
			}
			results := make([]metadata.WebImage, 0, 24)
			for _, item := range items {
				if len(results) == 24 {
					break
				}
				results = append(results, metadata.WebImage{URL: item.URL, Thumbnail: item.Thumb, Width: item.Width, Height: item.Height})
			}
			return results, nil
		},
		Lookup: func(ctx context.Context, id, field string) (string, error) {
			game, err := core.db.GetGame(ctx, id)
			if err != nil {
				return "", err
			}
			core.metadataMu.Lock()
			provider, ok := core.metadata.Art.(interface {
				LookupImage(context.Context, string, string) (string, error)
			})
			core.metadataMu.Unlock()
			if !ok {
				return "", fmt.Errorf("cadastre a chave em Configurações → SteamGridDB")
			}
			return provider.LookupImage(ctx, game.Name, field)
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
	if err := core.loadMetadataProviders(context.Background()); err != nil {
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
