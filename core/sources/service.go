// Package stores coordinates source synchronization and exposes the registered
// sources' local status. Authentication mechanics remain in core/auth.
package sources

import (
	"context"
	"fmt"
	"sort"

	authsession "github.com/playnux/core/auth/session"
	gamemodel "github.com/playnux/core/game"
	"github.com/playnux/core/sources/contracts"
)

// AuthManager is the authentication and sync surface owned by core/auth.
type AuthManager interface {
	Authenticate(context.Context, string) error
	Login(context.Context, string) (*authsession.Session, error)
	PersistProviderSession(context.Context, string) error
	ConnectAccount(context.Context, string, string) (*authsession.Session, error)
}

// Repository supplies saved account state and persists imported source games.
type Repository interface {
	LoadSession(context.Context, string) (*authsession.Session, error)
	UpsertStoreGames(context.Context, []*gamemodel.Game) error
}

// LibrarySyncRecorder stores authoritative source snapshots after a successful
// sync. It deliberately avoids making stores depend on the library package.
type LibrarySyncRecorder interface {
	RememberSyncedSource(context.Context, string, []*gamemodel.Game, error) ([]*gamemodel.Game, error)
}

// PluginCallGuard runs provider calls with the Core's plugin failure policy.
type PluginCallGuard interface {
	CallStore(string, string, func() error) error
}

// ApplicationRegistry provides installation state for source-declared clients.
type ApplicationRegistry interface {
	Name(store.ApplicationID) string
	Command(store.ApplicationID, ...string) (string, []string, bool)
}

type Client struct {
	Name      string
	Installed bool
}

type Info struct {
	ID                     string
	Name                   string
	Connected              bool
	Clients                []Client
	APIKeySaved            bool
	AccountID              string
	LoginUnavailableReason string
}

type Service struct {
	auth       AuthManager
	providers  map[string]store.StoreProvider
	repository Repository
	apps       ApplicationRegistry
	library    LibrarySyncRecorder
	guard      PluginCallGuard
}

func New(auth AuthManager, providers []store.StoreProvider, repository Repository, apps ApplicationRegistry, library LibrarySyncRecorder, guard PluginCallGuard) *Service {
	byID := make(map[string]store.StoreProvider, len(providers))
	for _, provider := range providers {
		byID[provider.ID()] = provider
	}
	return &Service{
		auth: auth, providers: byID, repository: repository,
		apps: apps, library: library, guard: guard,
	}
}

func (s *Service) Sync(ctx context.Context, id string) ([]*gamemodel.Game, error) {
	games, err := invoke(s.guard, id, func() ([]*gamemodel.Game, error) {
		provider, err := s.provider(id)
		if err != nil {
			return nil, err
		}
		if err := s.auth.Authenticate(ctx, id); err != nil {
			return nil, err
		}
		games, err := provider.FetchLibrary(ctx)
		if err != nil {
			return nil, err
		}
		if err := s.repository.UpsertStoreGames(ctx, games); err != nil {
			return nil, err
		}
		_ = s.auth.PersistProviderSession(ctx, id)
		return games, nil
	})
	return s.remember(ctx, id, games, err)
}

func (s *Service) Login(ctx context.Context, id string) ([]*gamemodel.Game, error) {
	games, err := invoke(s.guard, id, func() ([]*gamemodel.Game, error) {
		provider, err := s.provider(id)
		if err != nil {
			return nil, err
		}
		_, err = s.auth.Login(ctx, id)
		if err != nil {
			return nil, err
		}
		games, err := provider.FetchLibrary(ctx)
		if err != nil {
			return nil, fmt.Errorf("session saved, but syncing %s failed: %w", provider.Name(), err)
		}
		if err := s.repository.UpsertStoreGames(ctx, games); err != nil {
			return nil, err
		}
		_ = s.auth.PersistProviderSession(ctx, id)
		return games, err
	})
	return s.remember(ctx, id, games, err)
}

func (s *Service) ImportInstalled(ctx context.Context, id string) ([]*gamemodel.Game, error) {
	return invoke(s.guard, id, func() ([]*gamemodel.Game, error) {
		provider, err := s.provider(id)
		if err != nil {
			return nil, err
		}
		importer, ok := provider.(store.InstalledImporter)
		if !ok {
			return nil, fmt.Errorf("store %s does not support importing installed games only", provider.Name())
		}
		games, err := importer.FetchInstalled(ctx)
		if err != nil {
			return nil, fmt.Errorf("import installed games from %s: %w", provider.Name(), err)
		}
		if err := s.repository.UpsertStoreGames(ctx, games); err != nil {
			return nil, err
		}
		return games, nil
	})
}

func (s *Service) ConnectAccount(ctx context.Context, id, accountID string) ([]*gamemodel.Game, error) {
	return invoke(s.guard, id, func() ([]*gamemodel.Game, error) {
		provider, err := s.provider(id)
		if err != nil {
			return nil, err
		}
		if _, err := s.auth.ConnectAccount(ctx, id, accountID); err != nil {
			return nil, err
		}
		games, err := provider.FetchLibrary(ctx)
		if err != nil {
			return nil, fmt.Errorf("account connected, but the import failed: %w", err)
		}
		if err := s.repository.UpsertStoreGames(ctx, games); err != nil {
			return nil, err
		}
		return games, nil
	})
}

func (s *Service) DetectAccountID(id string) (string, error) {
	provider, ok := s.providers[id]
	if !ok {
		return "", nil
	}
	detector, ok := provider.(store.LocalAccountDetector)
	if !ok {
		return "", nil
	}
	var accountID string
	err := s.call(id, func() error {
		var err error
		accountID, err = detector.DetectLocalAccountID()
		return err
	})
	return accountID, err
}

func (s *Service) List(ctx context.Context) []Info {
	items := make([]Info, 0, len(s.providers))
	clientStatus := make(map[store.ApplicationID]Client)
	for id, provider := range s.providers {
		info := Info{ID: id, Name: id}
		var name string
		if s.providerCall(id, func() { name = provider.Name() }) == nil && name != "" {
			info.Name = name
		}
		if web, ok := provider.(store.WebAuthenticator); ok {
			var reason string
			if s.providerCall(id, func() { reason = web.WebLogin().UnavailableReason }) == nil {
				info.LoginUnavailableReason = reason
			}
		}
		isLocal := false
		if local, ok := provider.(store.LocalProvider); ok {
			if s.providerCall(id, func() { isLocal = local.IsLocal() }) != nil {
				isLocal = false
			}
		}
		if isLocal {
			info.Connected = true
		} else if s.repository != nil {
			if session, err := s.repository.LoadSession(ctx, id); err == nil && session != nil && info.LoginUnavailableReason == "" {
				info.Connected = true
				info.APIKeySaved = session.APIKey != ""
				info.AccountID = session.AccountID
			}
		}
		if managed, ok := provider.(store.ApplicationProvider); ok {
			var requirements []store.ApplicationSpec
			if s.providerCall(id, func() { requirements = managed.ApplicationRequirements() }) != nil {
				requirements = nil
			}
			for _, required := range requirements {
				status, found := clientStatus[required.ID]
				if !found {
					name, installed := string(required.ID), false
					if s.apps != nil {
						name = s.apps.Name(required.ID)
						_, _, installed = s.apps.Command(required.ID)
					}
					status = Client{Name: name, Installed: installed}
					clientStatus[required.ID] = status
				}
				info.Clients = append(info.Clients, status)
			}
		}
		items = append(items, info)
	}
	sort.Slice(items, func(i, j int) bool { return items[i].Name < items[j].Name })
	return items
}

func (s *Service) remember(ctx context.Context, id string, games []*gamemodel.Game, err error) ([]*gamemodel.Game, error) {
	if s.library == nil {
		return games, err
	}
	return s.library.RememberSyncedSource(ctx, id, games, err)
}

func (s *Service) call(id string, call func() error) (err error) {
	if s.guard == nil {
		return call()
	}
	return s.guard.CallStore(id, id, call)
}

func (s *Service) providerCall(id string, call func()) (err error) {
	defer func() {
		if recovered := recover(); recovered != nil {
			err = fmt.Errorf("plugin panic: %v", recovered)
		}
	}()
	return s.call(id, func() error {
		call()
		return nil
	})
}

func (s *Service) provider(id string) (store.StoreProvider, error) {
	provider, ok := s.providers[id]
	if !ok {
		return nil, fmt.Errorf("store %q is not registered", id)
	}
	return provider, nil
}

func invoke[T any](guard PluginCallGuard, id string, call func() (T, error)) (result T, err error) {
	var callErr error
	run := func() error {
		result, callErr = call()
		return callErr
	}
	if guard != nil {
		err = guard.CallStore(id, id, run)
	} else {
		err = run()
	}
	if err != nil {
		var zero T
		return zero, err
	}
	return result, nil
}
