// Package auth connects store sign-in to encrypted sessions and library sync.
// Store providers authenticate through the embedded WebView bridge.
package auth

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/url"
	"strings"

	"github.com/playnux/core/database"
	"github.com/playnux/core/models"
	"github.com/playnux/core/store"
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
	UpsertStoreGames(ctx context.Context, games []*models.Game) error
	SaveSession(ctx context.Context, session *models.Session) error
	LoadSession(ctx context.Context, pluginID string) (*models.Session, error)
}

// Manager connects the store providers to the database and the WebView.
type Manager struct {
	db        dataStore
	view      WebView
	providers map[string]store.StoreProvider
}

func NewManager(db dataStore, view WebView, providers ...store.StoreProvider) *Manager {
	byID := make(map[string]store.StoreProvider, len(providers))
	for _, provider := range providers {
		byID[provider.ID()] = provider
	}
	return &Manager{db: db, view: view, providers: byID}
}

// Login opens the store's official window, persists the encrypted session,
// and syncs that store's entire library.
func (m *Manager) Login(ctx context.Context, pluginID string) (*models.Session, []*models.Game, error) {
	provider, ok := m.providers[pluginID]
	if !ok {
		return nil, nil, fmt.Errorf("store %q is not registered", pluginID)
	}
	if m.view == nil {
		return nil, nil, fmt.Errorf("login for %s: WebView is not connected to the UI", provider.Name())
	}
	web, ok := provider.(store.WebAuthenticator)
	if !ok {
		return nil, nil, fmt.Errorf("store %s does not support WebView login", provider.Name())
	}
	spec := web.WebLogin()
	if spec.UnavailableReason != "" {
		return nil, nil, errors.New(spec.UnavailableReason)
	}
	if spec.URL == "" {
		return nil, nil, fmt.Errorf("store %s did not set the login URL", provider.Name())
	}

	result, err := m.view.OpenLogin(ctx, LoginRequest{
		PluginID:          pluginID,
		URL:               spec.URL,
		CookieNames:       spec.CookieNames,
		RedirectURLPrefix: spec.RedirectURLPrefix,
	})
	if err != nil {
		return nil, nil, fmt.Errorf("login for %s failed: %w", provider.Name(), err)
	}

	auth, err := credentials(ctx, provider, spec, result)
	if err != nil {
		return nil, nil, err
	}
	return m.saveLogin(ctx, provider, auth)
}

func (m *Manager) saveLogin(ctx context.Context, provider store.StoreProvider, auth store.StoreAuth) (*models.Session, []*models.Game, error) {
	pluginID := provider.ID()
	// A first login may even return a refresh token, but the plugin only needs
	// the access token. The Core stores the refresh token encrypted.
	pluginAuth := auth
	pluginAuth.RefreshToken = ""
	if err := provider.Authenticate(ctx, pluginAuth); err != nil {
		return nil, nil, fmt.Errorf("invalid credentials for %s: %w", provider.Name(), err)
	}

	session := store.SessionFromAuth(pluginID, auth)
	if err := m.db.SaveSession(ctx, session); err != nil {
		return nil, nil, err
	}

	games, err := provider.FetchLibrary(ctx)
	if err != nil {
		return session, nil, fmt.Errorf("session saved, but syncing %s failed: %w",
			provider.Name(), err)
	}
	if err := m.db.UpsertStoreGames(ctx, games); err != nil {
		return session, nil, err
	}

	if refreshed, err := m.persistRefreshed(ctx, pluginID, provider); err == nil && refreshed != nil {
		session = refreshed
	}
	return session, games, nil
}

// Sync reuses the saved session, renews the token when needed, and updates the
// library (used on app startup and by the "sync" button).
func (m *Manager) Sync(ctx context.Context, pluginID string) ([]*models.Game, error) {
	provider, ok := m.providers[pluginID]
	if !ok {
		return nil, fmt.Errorf("store %q is not registered", pluginID)
	}

	if local, ok := provider.(store.LocalProvider); ok && local.IsLocal() {
		if err := provider.Authenticate(ctx, store.StoreAuth{}); err != nil {
			return nil, fmt.Errorf("prepare %s: %w", provider.Name(), err)
		}
	} else {
		session, err := m.db.LoadSession(ctx, pluginID)
		if errors.Is(err, database.ErrSessionNotFound) {
			return nil, fmt.Errorf("store %s is not authenticated", provider.Name())
		}
		if err != nil {
			return nil, err
		}
		auth, err := m.sessionAuth(ctx, provider, session)
		if err != nil {
			return nil, err
		}
		if err := provider.Authenticate(ctx, auth); err != nil {
			return nil, fmt.Errorf("session for %s is invalid: %w", provider.Name(), err)
		}
	}

	games, err := provider.FetchLibrary(ctx)
	if err != nil {
		return nil, err
	}
	if err := m.db.UpsertStoreGames(ctx, games); err != nil {
		return nil, err
	}

	// A failure to persist renewed tokens does not invalidate the sync.
	_, _ = m.persistRefreshed(ctx, pluginID, provider)
	return games, nil
}

// ImportInstalled reads only the locally installed games, without opening a
// WebView or requiring a digital session. It is the fallback path when web
// login does not capture cookies (Steam/WebKitGTK) or the user does not want to
// sign in right now.
func (m *Manager) ImportInstalled(ctx context.Context, pluginID string) ([]*models.Game, error) {
	provider, ok := m.providers[pluginID]
	if !ok {
		return nil, fmt.Errorf("store %q is not registered", pluginID)
	}
	importer, ok := provider.(store.InstalledImporter)
	if !ok {
		return nil, fmt.Errorf("store %s does not support importing installed games only", provider.Name())
	}
	games, err := importer.FetchInstalled(ctx)
	if err != nil {
		return nil, fmt.Errorf("import installed games from %s: %w", provider.Name(), err)
	}
	if err := m.db.UpsertStoreGames(ctx, games); err != nil {
		return nil, err
	}
	return games, nil
}

// ConnectAccount connects a store by the account's public ID, with no
// password. It is currently used by SteamID64 and keeps the local scanner
// working.
func (m *Manager) ConnectAccount(ctx context.Context, pluginID, accountID string) ([]*models.Game, error) {
	provider, ok := m.providers[pluginID]
	if !ok {
		return nil, fmt.Errorf("store %q is not registered", pluginID)
	}
	connector, ok := provider.(store.AccountIDAuthenticator)
	if !ok {
		return nil, fmt.Errorf("store %s does not accept connecting by account ID", provider.Name())
	}
	if err := connector.AuthenticateAccountID(ctx, accountID); err != nil {
		return nil, err
	}

	auth := store.StoreAuth{AccountID: strings.TrimSpace(accountID)}
	if snapshotter, ok := provider.(store.AuthSnapshotter); ok {
		auth = snapshotter.AuthSnapshot()
	}
	if err := m.db.SaveSession(ctx, store.SessionFromAuth(pluginID, auth)); err != nil {
		return nil, err
	}

	games, err := provider.FetchLibrary(ctx)
	if err != nil {
		return nil, fmt.Errorf("account connected, but the import failed: %w", err)
	}
	if err := m.db.UpsertStoreGames(ctx, games); err != nil {
		return nil, err
	}
	return games, nil
}

// persistRefreshed writes tokens renewed during the sync.
func (m *Manager) persistRefreshed(ctx context.Context, pluginID string, provider store.StoreProvider) (*models.Session, error) {
	snapshotter, ok := provider.(store.AuthSnapshotter)
	if !ok {
		return nil, nil
	}
	snapshot := snapshotter.AuthSnapshot()
	// The plugin does not receive the refresh token; keep the encrypted one.
	if snapshot.RefreshToken == "" {
		if existing, err := m.db.LoadSession(ctx, pluginID); err == nil {
			snapshot.RefreshToken = existing.RefreshToken
			if snapshot.AccountID == "" {
				snapshot.AccountID = existing.AccountID
			}
		}
	}
	session := store.SessionFromAuth(pluginID, snapshot)
	return session, m.db.SaveSession(ctx, session)
}

func credentials(ctx context.Context, provider store.StoreProvider, spec store.WebLoginSpec, result LoginResult) (store.StoreAuth, error) {
	if exchanger, ok := provider.(store.CodeExchanger); ok {
		if code := extractAuthorizationCode(result); code != "" {
			spec := exchanger.CodeExchangeSpec()
			form := url.Values{
				"grant_type": {"authorization_code"},
				"code":       {code},
			}
			if spec.RedirectURI != "" {
				form.Set("redirect_uri", spec.RedirectURI)
			}
			auth, err := requestToken(ctx, endpointFromExchange(spec), form)
			if err != nil {
				return store.StoreAuth{}, fmt.Errorf("code exchange for %s failed: %w", provider.Name(), err)
			}
			if auth.AccessToken == "" {
				return store.StoreAuth{}, fmt.Errorf("code exchange for %s: response without access_token", provider.Name())
			}
			auth.Cookies = store.FormatCookies(result.Cookies)
			return auth, nil
		}
		cookieNames := append([]string{"access_token"}, spec.TokenCookies...)
		if token := firstCookie(result.Cookies, cookieNames...); token != "" {
			return store.StoreAuth{
				AccessToken: token,
				Cookies:     store.FormatCookies(result.Cookies),
			}, nil
		}
		return store.StoreAuth{}, fmt.Errorf("login for %s: authorization code not found", provider.Name())
	}

	if cookieAuth, ok := provider.(store.CookieAuthenticator); ok {
		return cookieAuth.AuthFromCookies(result.Cookies)
	}
	return store.StoreAuth{}, fmt.Errorf("login for %s: store does not support WebView authentication", provider.Name())
}

// extractAuthorizationCode looks for the code in the redirect (?code=...), in
// the Epic JSON body ({"authorizationCode": "..."}), or in the session cookies.
func extractAuthorizationCode(result LoginResult) string {
	if result.RedirectURL != "" {
		for _, key := range []string{"code", "authorizationCode", "exchange_code"} {
			if value := queryValue(result.RedirectURL, key); value != "" {
				return value
			}
		}
	}

	body := strings.TrimSpace(result.Body)
	if body != "" {
		var payload map[string]any
		if json.Unmarshal([]byte(body), &payload) == nil {
			for _, key := range []string{"authorizationCode", "code", "exchange_code"} {
				if value, ok := payload[key].(string); ok && value != "" {
					return value
				}
			}
		}
		for _, key := range []string{"authorizationCode", "exchange_code"} {
			if value := jsonStringField(body, key); value != "" {
				return value
			}
		}
	}

	for _, name := range []string{"exchange_code", "code"} {
		if value := result.Cookies[name]; value != "" {
			return value
		}
	}
	return ""
}

func firstCookie(cookies map[string]string, names ...string) string {
	for _, name := range names {
		if value := cookies[name]; value != "" {
			return value
		}
	}
	return ""
}

func queryValue(rawURL, key string) string {
	parsed, err := url.Parse(rawURL)
	if err != nil {
		return ""
	}
	return parsed.Query().Get(key)
}

func jsonStringField(body, key string) string {
	idx := strings.Index(body, `"`+key+`"`)
	if idx < 0 {
		return ""
	}
	rest := strings.TrimSpace(body[idx+len(key)+2:])
	colon := strings.Index(rest, ":")
	if colon < 0 {
		return ""
	}
	rest = strings.TrimSpace(rest[colon+1:])
	if !strings.HasPrefix(rest, `"`) {
		return ""
	}
	rest = rest[1:]
	end := strings.Index(rest, `"`)
	if end < 0 {
		return ""
	}
	return rest[:end]
}
