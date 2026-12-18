// Package auth handles store sign-in, credentials, and encrypted sessions.
// The plugin conducts its own login; the Core stores the credential package
// and supplies only generic UI capabilities.
package auth

import (
	"context"
	"errors"
	"fmt"
	"strings"

	authsession "github.com/playnux/core/auth/session"
	"github.com/playnux/core/database"
	"github.com/playnux/core/sources/contracts"
)

// LoginRequest is passed to the WebView bridge to open the login window.
type LoginRequest struct {
	PluginID          string
	URL               string
	CookieNames       []string
	RedirectURLPrefix string
}

// LoginResult is returned by the bridge when the user finishes logging in (or
// the window is closed). Cookies maps name -> value.
type LoginResult struct {
	RedirectURL string
	Body        string
	Cookies     map[string]string
}

// WebView is the minimal contract implemented by the UI layer (Wails).
type WebView interface {
	OpenLogin(ctx context.Context, req LoginRequest) (LoginResult, error)
}

// dataStore describes what the login manager consumes from persistence.
// *database.DB satisfies the interface.
type dataStore interface {
	SaveSession(ctx context.Context, session *authsession.Session) error
	LoadSession(ctx context.Context, pluginID string) (*authsession.Session, error)
}

// Manager connects store authentication to the database and the WebView.
type Manager struct {
	db        dataStore
	view      WebView
	providers map[string]store.StoreProvider
	guard     ProviderCallGuard
}

// ProviderCallGuard applies the host's plugin failure policy to plugin calls
// only. Core persistence and orchestration errors must not disable a provider.
type ProviderCallGuard interface {
	CallStore(id, name string, call func() error) error
}

func NewManager(db dataStore, view WebView, providers ...store.StoreProvider) *Manager {
	byID := make(map[string]store.StoreProvider, len(providers))
	for _, provider := range providers {
		byID[provider.ID()] = provider
	}
	return &Manager{db: db, view: view, providers: byID}
}

func (m *Manager) SetProviderCallGuard(guard ProviderCallGuard) { m.guard = guard }

func (m *Manager) callProvider(provider store.StoreProvider, name string, call func() error) (err error) {
	defer func() {
		if recovered := recover(); recovered != nil {
			err = fmt.Errorf("plugin panic: %v", recovered)
		}
	}()
	if m.guard == nil {
		return call()
	}
	return m.guard.CallStore(provider.ID(), name, call)
}

func providerValue[T any](m *Manager, provider store.StoreProvider, name string, read func() T) (value T, err error) {
	err = m.callProvider(provider, name, func() error {
		value = read()
		return nil
	})
	return value, err
}

// pluginLoginUI binds the generic WebView bridge to the provider currently
// authenticating. A plugin cannot select another store's session identity.
type pluginLoginUI struct {
	manager  *Manager
	pluginID string
}

func (u pluginLoginUI) OpenWebLogin(ctx context.Context, spec store.WebLoginSpec) (store.LoginResult, error) {
	if spec.UnavailableReason != "" {
		return store.LoginResult{}, errors.New(spec.UnavailableReason)
	}
	if spec.URL == "" {
		return store.LoginResult{}, fmt.Errorf("login for %s: login URL is empty", u.pluginID)
	}
	if u.manager.view == nil {
		return store.LoginResult{}, fmt.Errorf("login for %s: WebView is not connected to the UI", u.pluginID)
	}
	result, err := u.manager.view.OpenLogin(ctx, LoginRequest{
		PluginID:          u.pluginID,
		URL:               spec.URL,
		CookieNames:       spec.CookieNames,
		RedirectURLPrefix: spec.RedirectURLPrefix,
	})
	if err != nil {
		return store.LoginResult{}, err
	}
	return store.LoginResult{RedirectURL: result.RedirectURL, Body: result.Body, Cookies: result.Cookies}, nil
}

// Login runs the plugin's login flow and persists the encrypted credentials.
// Importing the library is the responsibility of core/sources.
func (m *Manager) Login(ctx context.Context, pluginID string) (*authsession.Session, error) {
	provider, ok := m.providers[pluginID]
	if !ok {
		return nil, fmt.Errorf("store %q is not registered", pluginID)
	}
	loginProvider, ok := provider.(store.LoginProvider)
	if !ok {
		return nil, fmt.Errorf("store %s does not support interactive login", provider.Name())
	}
	var credentials store.Credentials
	err := m.callProvider(provider, "login", func() error {
		var err error
		credentials, err = loginProvider.Login(ctx, pluginLoginUI{manager: m, pluginID: pluginID})
		return err
	})
	if err != nil {
		return nil, fmt.Errorf("login for %s failed: %w", provider.Name(), err)
	}
	return m.saveLogin(ctx, provider, credentials)
}

func (m *Manager) saveLogin(ctx context.Context, provider store.StoreProvider, credentials store.Credentials) (*authsession.Session, error) {
	pluginID := provider.ID()
	// The plugin never receives the refresh token back.
	pluginCredentials := credentials
	pluginCredentials.RefreshToken = ""
	if err := m.callProvider(provider, "use credentials", func() error {
		return provider.UseCredentials(ctx, pluginCredentials)
	}); err != nil {
		return nil, fmt.Errorf("invalid credentials for %s: %w", provider.Name(), err)
	}

	session := store.SessionFromAuth(pluginID, credentials)
	if err := m.db.SaveSession(ctx, session); err != nil {
		return nil, err
	}
	return session, nil
}

// Authenticate prepares a provider for library work using its saved session.
// Local providers are initialized without credentials.
func (m *Manager) Authenticate(ctx context.Context, pluginID string) error {
	provider, ok := m.providers[pluginID]
	if !ok {
		return fmt.Errorf("store %q is not registered", pluginID)
	}
	if local, ok := provider.(store.LocalProvider); ok && local.IsLocal() {
		if err := m.callProvider(provider, "use credentials", func() error {
			return provider.UseCredentials(ctx, store.Credentials{})
		}); err != nil {
			return fmt.Errorf("prepare %s: %w", provider.Name(), err)
		}
		return nil
	}

	session, err := m.db.LoadSession(ctx, pluginID)
	if errors.Is(err, database.ErrSessionNotFound) {
		return fmt.Errorf("store %s is not authenticated", provider.Name())
	}
	if err != nil {
		return err
	}
	credentials, err := m.sessionCredentials(ctx, provider, session)
	if err != nil {
		return err
	}
	if err := m.callProvider(provider, "use credentials", func() error {
		return provider.UseCredentials(ctx, credentials)
	}); err != nil {
		return fmt.Errorf("session for %s is invalid: %w", provider.Name(), err)
	}
	return nil
}

// PersistProviderSession saves refreshed provider credentials after a
// successful sync. A failed save does not invalidate the imported library.
func (m *Manager) PersistProviderSession(ctx context.Context, pluginID string) error {
	provider, ok := m.providers[pluginID]
	if !ok {
		return fmt.Errorf("store %q is not registered", pluginID)
	}
	_, err := m.persistRefreshed(ctx, pluginID, provider)
	return err
}

// ConnectAccount authenticates a provider using an account's public ID and
// stores the resulting session. The stores service performs the library import.
func (m *Manager) ConnectAccount(ctx context.Context, pluginID, accountID string) (*authsession.Session, error) {
	provider, ok := m.providers[pluginID]
	if !ok {
		return nil, fmt.Errorf("store %q is not registered", pluginID)
	}
	connector, ok := provider.(store.AccountIDAuthenticator)
	if !ok {
		return nil, fmt.Errorf("store %s does not accept connecting by account ID", provider.Name())
	}
	if err := m.callProvider(provider, "connect account", func() error {
		return connector.AuthenticateAccountID(ctx, accountID)
	}); err != nil {
		return nil, err
	}

	credentials := store.Credentials{AccountID: strings.TrimSpace(accountID)}
	if snapshotter, ok := provider.(store.CredentialsSnapshotter); ok {
		snapshot, err := providerValue(m, provider, "updated credentials", snapshotter.UpdatedCredentials)
		if err != nil {
			return nil, err
		}
		credentials = snapshot
	}
	session := store.SessionFromAuth(pluginID, credentials)
	if err := m.db.SaveSession(ctx, session); err != nil {
		return nil, err
	}
	return session, nil
}

// ConfigureAccount stores public account credentials without opening a login
// window. It is used for providers that accept an account ID and optional key.
func (m *Manager) ConfigureAccount(ctx context.Context, pluginID, accountID, key string, clearKey bool) error {
	provider, ok := m.providers[pluginID]
	if !ok {
		return fmt.Errorf("store %q is not registered", pluginID)
	}
	if validator, ok := provider.(store.AccountIDValidator); ok {
		if err := m.callProvider(provider, "validate account", func() error {
			return validator.ValidateAccountID(accountID)
		}); err != nil {
			return err
		}
	}
	session, err := m.db.LoadSession(ctx, pluginID)
	if errors.Is(err, database.ErrSessionNotFound) {
		session = &authsession.Session{PluginID: pluginID}
	} else if err != nil {
		return err
	}
	session.AccountID = accountID
	if clearKey {
		session.APIKey = ""
	} else if key != "" {
		session.APIKey = key
	}
	return m.db.SaveSession(ctx, session)
}

// persistRefreshed writes credentials renewed during the sync.
func (m *Manager) persistRefreshed(ctx context.Context, pluginID string, provider store.StoreProvider) (*authsession.Session, error) {
	snapshotter, ok := provider.(store.CredentialsSnapshotter)
	if !ok {
		return nil, nil
	}
	snapshot, err := providerValue(m, provider, "updated credentials", snapshotter.UpdatedCredentials)
	if err != nil {
		return nil, err
	}
	existing, err := m.db.LoadSession(ctx, pluginID)
	if err == nil && existing != nil {
		// The plugin does not receive the refresh token; keep the encrypted one.
		if snapshot.RefreshToken == "" {
			snapshot.RefreshToken = existing.RefreshToken
		}
		if snapshot.AccountID == "" {
			snapshot.AccountID = existing.AccountID
		}
		if len(snapshot.Extension) == 0 {
			snapshot.Extension = existing.Extension
		}
	}
	session := store.SessionFromAuth(pluginID, snapshot)
	if err == nil && existing != nil {
		session.Settings = existing.Settings
		session.Cookies = snapshot.Cookies
		if session.Cookies == "" {
			session.Cookies = existing.Cookies
		}
		if session.APIKey == "" {
			session.APIKey = existing.APIKey
		}
	}
	return session, m.db.SaveSession(ctx, session)
}
