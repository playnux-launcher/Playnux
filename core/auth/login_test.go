package auth

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"testing"
	"time"

	authsession "github.com/playnux/core/auth/session"
	"github.com/playnux/core/database"
	gamemodel "github.com/playnux/core/game"
	"github.com/playnux/core/sources/contracts"
)

type fakeProvider struct {
	id        string
	name      string
	auth      store.Credentials
	used      bool
	games     []*gamemodel.Game
	loginFunc func(context.Context, store.LoginUI) (store.Credentials, error)
}

func (f *fakeProvider) ID() string   { return f.id }
func (f *fakeProvider) Name() string { return f.name }

func (f *fakeProvider) UseCredentials(_ context.Context, credentials store.Credentials) error {
	f.used = true
	f.auth = credentials
	return nil
}

func (f *fakeProvider) ListOwnedGames(context.Context) ([]*gamemodel.Game, error) {
	return f.games, nil
}

func (f *fakeProvider) LaunchCommand(*gamemodel.Game) (string, []string, error) {
	return "", nil, nil
}

func (f *fakeProvider) InstallCommand(*gamemodel.Game) (string, []string, error) {
	return "", nil, nil
}

func (f *fakeProvider) UninstallCommand(*gamemodel.Game) (string, []string, error) {
	return "", nil, nil
}

func (p *fakeProvider) Login(ctx context.Context, ui store.LoginUI) (store.Credentials, error) {
	return p.loginFunc(ctx, ui)
}

type accountIDProvider struct{ *fakeProvider }

func (*accountIDProvider) ValidateAccountID(id string) error {
	if id == "valid-account" {
		return nil
	}
	return errors.New("invalid account ID")
}

type fakeView struct {
	req    LoginRequest
	result LoginResult
	err    error
	calls  int
}

func (v *fakeView) OpenLogin(_ context.Context, req LoginRequest) (LoginResult, error) {
	v.calls++
	v.req = req
	return v.result, v.err
}

func newTestDB(t *testing.T) *database.DB {
	t.Helper()
	db, err := database.Open(filepath.Join(t.TempDir(), "playnux.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { db.Close() })
	return db
}

func TestLoginPluginConductsFlowAndCoreStoresCredentials(t *testing.T) {
	db := newTestDB(t)
	ctx := context.Background()

	extension := json.RawMessage(`{"version":1,"profile":"work"}`)
	provider := &fakeProvider{
		id:   "provider-a",
		name: "Provider A",
		games: []*gamemodel.Game{{
			GameID: "1091500", PluginID: "provider-a", Source: "Provider A",
			Name: "Cyberpunk 2077", Platforms: []string{"PC (Linux)"},
		}},
		loginFunc: func(ctx context.Context, ui store.LoginUI) (store.Credentials, error) {
			result, err := ui.OpenWebLogin(ctx, store.WebLoginSpec{
				URL:               "https://login.example/start",
				CookieNames:       []string{"session"},
				RedirectURLPrefix: "https://login.example/done",
			})
			if err != nil {
				return store.Credentials{}, err
			}
			if result.Cookies["session"] == "" {
				return store.Credentials{}, errors.New("missing session cookie")
			}
			return store.Credentials{
				AccountID:    "acc-1",
				AccessToken:  "access-1",
				RefreshToken: "refresh-secret",
				ExpiresAt:    time.Now().Add(time.Hour),
				Cookies:      "session=" + result.Cookies["session"],
				APIKey:       "api-key-1",
				Extension:    extension,
			}, nil
		},
	}
	view := &fakeView{result: LoginResult{Cookies: map[string]string{"session": "cookie-value"}}}
	manager := NewManager(db, view, provider)

	session, err := manager.Login(ctx, "provider-a")
	if err != nil {
		t.Fatal(err)
	}
	if view.req.PluginID != "provider-a" || view.req.URL != "https://login.example/start" {
		t.Fatalf("wrong request sent to the WebView: %+v", view.req)
	}
	if !provider.used {
		t.Fatal("UseCredentials was not called")
	}
	if provider.auth.RefreshToken != "" {
		t.Fatalf("refresh token was handed to the plugin: %q", provider.auth.RefreshToken)
	}
	if provider.auth.Cookies != "session=cookie-value" || provider.auth.APIKey != "api-key-1" || string(provider.auth.Extension) != string(extension) {
		t.Fatalf("plugin did not receive its standard credentials: %+v", provider.auth)
	}
	if session.PluginID != "provider-a" || session.AccountID != "acc-1" || session.RefreshToken != "refresh-secret" {
		t.Fatalf("wrong session: %+v", session)
	}
	if string(session.Extension) != string(extension) {
		t.Fatalf("extension not persisted: %s", session.Extension)
	}
	loaded, err := db.LoadSession(ctx, "provider-a")
	if err != nil {
		t.Fatal(err)
	}
	if loaded.RefreshToken != "refresh-secret" || loaded.APIKey != "api-key-1" || loaded.Cookies != "session=cookie-value" {
		t.Fatalf("wrong persisted session: %+v", loaded)
	}
	found, err := db.SearchGames(ctx, "cyberpunk", 10)
	if err != nil {
		t.Fatal(err)
	}
	if len(found) != 0 {
		t.Fatalf("auth manager should not import library games: %+v", found)
	}

	// Disconnect: after removing the saved session, sync preparation stops.
	if err := db.DeleteSession(ctx, "provider-a"); err != nil {
		t.Fatal(err)
	}
	if err := manager.Authenticate(ctx, "provider-a"); err == nil {
		t.Fatal("authenticate succeeded after disconnect")
	}
}

func TestLoginPropagatesPluginAndViewErrorsWithoutSaving(t *testing.T) {
	db := newTestDB(t)
	ctx := context.Background()
	provider := &fakeProvider{
		id: "provider-a", name: "Provider A",
		loginFunc: func(ctx context.Context, ui store.LoginUI) (store.Credentials, error) {
			_, err := ui.OpenWebLogin(ctx, store.WebLoginSpec{URL: "https://login.example/start"})
			return store.Credentials{}, err
		},
	}
	view := &fakeView{err: errors.New("window closed"), calls: 1}
	manager := NewManager(db, view, provider)
	if _, err := manager.Login(ctx, "provider-a"); err == nil || !stringsContains(err.Error(), "window closed") {
		t.Fatalf("unexpected login error: %v", err)
	}
	if _, err := db.LoadSession(ctx, "provider-a"); !errors.Is(err, database.ErrSessionNotFound) {
		t.Fatalf("failed login saved a session: %v", err)
	}
}

func TestLoginUsesRegisteredProviderID(t *testing.T) {
	db := newTestDB(t)
	ctx := context.Background()
	provider := &fakeProvider{
		id: "registered-id", name: "Registered",
		loginFunc: func(ctx context.Context, ui store.LoginUI) (store.Credentials, error) {
			_, err := ui.OpenWebLogin(ctx, store.WebLoginSpec{URL: "https://login.example/start"})
			return store.Credentials{AccountID: "own-account"}, err
		},
	}
	view := &fakeView{result: LoginResult{}}
	manager := NewManager(db, view, provider)
	session, err := manager.Login(ctx, "registered-id")
	if err != nil {
		t.Fatal(err)
	}
	if view.req.PluginID != "registered-id" || session.PluginID != "registered-id" {
		t.Fatalf("session identity leaked: view=%+v session=%+v", view.req, session)
	}
}

func TestConfigureAccountValidatesAndPreservesOrClearsSecret(t *testing.T) {
	db := newTestDB(t)
	ctx := context.Background()
	provider := &accountIDProvider{&fakeProvider{id: "store", name: "Store"}}
	manager := NewManager(db, nil, provider)
	if err := db.SaveSession(ctx, &authsession.Session{PluginID: "store", AccountID: "old-account", APIKey: "saved-key"}); err != nil {
		t.Fatal(err)
	}
	if err := manager.ConfigureAccount(ctx, "store", "invalid", "", false); err == nil {
		t.Fatal("accepted invalid account ID")
	}
	if err := manager.ConfigureAccount(ctx, "store", "valid-account", "", false); err != nil {
		t.Fatal(err)
	}
	session, err := db.LoadSession(ctx, "store")
	if err != nil {
		t.Fatal(err)
	}
	if session.AccountID != "valid-account" || session.APIKey != "saved-key" {
		t.Fatalf("session after saving account = %+v", session)
	}
	if err := manager.ConfigureAccount(ctx, "store", "valid-account", "", true); err != nil {
		t.Fatal(err)
	}
	session, err = db.LoadSession(ctx, "store")
	if err != nil {
		t.Fatal(err)
	}
	if session.APIKey != "" {
		t.Fatalf("API key was not cleared: %+v", session)
	}
}

func TestConnectAccountUsesProviderSnapshot(t *testing.T) {
	db := newTestDB(t)
	ctx := context.Background()
	provider := &snapshotAccountProvider{fakeProvider: &fakeProvider{id: "store", name: "Store"}}
	manager := NewManager(db, nil, provider)
	session, err := manager.ConnectAccount(ctx, "store", "account-42")
	if err != nil {
		t.Fatal(err)
	}
	if session.AccountID != "account-42" || session.APIKey != "snapshot-key" {
		t.Fatalf("wrong connected session: %+v", session)
	}
}

type snapshotAccountProvider struct{ *fakeProvider }

func (*snapshotAccountProvider) AuthenticateAccountID(context.Context, string) error { return nil }
func (*snapshotAccountProvider) UpdatedCredentials() store.Credentials {
	return store.Credentials{AccountID: "account-42", APIKey: "snapshot-key"}
}

func TestLocalProviderAuthenticatesWithoutSession(t *testing.T) {
	db := newTestDB(t)
	provider := &localFakeProvider{fakeProvider: &fakeProvider{id: "local", name: "Local"}}
	manager := NewManager(db, nil, provider)
	if err := manager.Authenticate(context.Background(), "local"); err != nil {
		t.Fatal(err)
	}
	if !provider.used {
		t.Fatal("local provider did not receive empty credentials")
	}
}

type localFakeProvider struct{ *fakeProvider }

func (*localFakeProvider) IsLocal() bool { return true }

func TestOpenWebLoginRejectsUnavailableAndMissingView(t *testing.T) {
	db := newTestDB(t)
	provider := &fakeProvider{id: "store", name: "Store"}
	manager := NewManager(db, nil, provider)
	ui := pluginLoginUI{manager: manager, pluginID: "store"}
	if _, err := ui.OpenWebLogin(context.Background(), store.WebLoginSpec{URL: "https://x", UnavailableReason: "no login"}); err == nil || !stringsContains(err.Error(), "no login") {
		t.Fatalf("unavailable reason not returned: %v", err)
	}
	if _, err := ui.OpenWebLogin(context.Background(), store.WebLoginSpec{URL: "https://x"}); err == nil {
		t.Fatal("login succeeded without a WebView")
	}
}

func stringsContains(value, part string) bool {
	return len(value) >= len(part) && (value == part || len(part) == 0 || indexOf(value, part) >= 0)
}

func indexOf(value, part string) int {
	for i := 0; i+len(part) <= len(value); i++ {
		if value[i:i+len(part)] == part {
			return i
		}
	}
	return -1
}

var _ = httptest.NewServer
var _ = http.MethodPost
