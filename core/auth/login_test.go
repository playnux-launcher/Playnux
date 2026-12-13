package auth

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"testing"

	authsession "github.com/playnux/core/auth/session"
	"github.com/playnux/core/database"
	gamemodel "github.com/playnux/core/game"
	"github.com/playnux/core/sources/contracts"
)

type fakeProvider struct {
	id          string
	name        string
	spec        store.WebLoginSpec
	games       []*gamemodel.Game
	auth        store.StoreAuth
	cookieAuth  store.StoreAuth
	seenCookies map[string]string
}

func (f *fakeProvider) ID() string   { return f.id }
func (f *fakeProvider) Name() string { return f.name }

func (f *fakeProvider) Authenticate(_ context.Context, auth store.StoreAuth) error {
	f.auth = auth
	return nil
}

func (f *fakeProvider) IsAuthenticated() bool {
	return f.auth.AccessToken != "" || f.auth.AccountID != ""
}

func (f *fakeProvider) FetchLibrary(context.Context) ([]*gamemodel.Game, error) {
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

func (f *fakeProvider) WebLogin() store.WebLoginSpec { return f.spec }

type cookieProvider struct{ *fakeProvider }

func (p *cookieProvider) AuthFromCookies(cookies map[string]string) (store.StoreAuth, error) {
	p.seenCookies = cookies
	return p.cookieAuth, nil
}

type codeProvider struct {
	*fakeProvider
	spec store.CodeExchangeSpec
}

func (p *codeProvider) CodeExchangeSpec() store.CodeExchangeSpec { return p.spec }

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
}

func (v *fakeView) OpenLogin(_ context.Context, req LoginRequest) (LoginResult, error) {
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

func TestLoginWithCookieSessionPersistsWithoutImportingLibrary(t *testing.T) {
	db := newTestDB(t)
	ctx := context.Background()

	provider := &cookieProvider{&fakeProvider{
		id:   "steam",
		name: "Steam",
		spec: store.WebLoginSpec{
			URL:               "https://steamcommunity.com/login/home/?goto=",
			CookieNames:       []string{"steamLoginSecure"},
			RedirectURLPrefix: "https://steamcommunity.com/",
		},
		cookieAuth: store.StoreAuth{
			AccountID: "76561198000000000",
			Cookies:   "steamLoginSecure=76561198000000000%7C%7Ctoken",
		},
		games: []*gamemodel.Game{{
			GameID:    "1091500",
			PluginID:  "steam",
			Source:    "Steam",
			Name:      "Cyberpunk 2077",
			Platforms: []string{"PC (Linux)"},
		}},
	}}
	view := &fakeView{result: LoginResult{Cookies: map[string]string{
		"steamLoginSecure": "76561198000000000%7C%7Ctoken",
	}}}

	manager := NewManager(db, view, provider)
	session, err := manager.Login(ctx, "steam")
	if err != nil {
		t.Fatal(err)
	}

	if view.req.PluginID != "steam" || view.req.URL != provider.spec.URL {
		t.Fatalf("wrong request sent to the WebView: %+v", view.req)
	}
	if provider.seenCookies["steamLoginSecure"] == "" {
		t.Fatal("cookies did not reach the provider")
	}
	if session.AccountID != "76561198000000000" {
		t.Fatalf("account id = %q", session.AccountID)
	}
	if provider.auth.AccountID != session.AccountID {
		t.Fatalf("Authenticate did not receive the session: %+v", provider.auth)
	}
	loaded, err := db.LoadSession(ctx, "steam")
	if err != nil {
		t.Fatal(err)
	}
	if loaded.Cookies != session.Cookies || loaded.UpdatedAt.IsZero() {
		t.Fatalf("wrong persisted session: %+v", loaded)
	}

	found, err := db.SearchGames(ctx, "cyberpunk", 10)
	if err != nil {
		t.Fatal(err)
	}
	if len(found) != 0 {
		t.Fatalf("auth manager should not import library games: %+v", found)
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

func TestLoginWithCodeExchange(t *testing.T) {
	db := newTestDB(t)
	ctx := context.Background()

	var seenCode string
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if err := r.ParseForm(); err != nil {
			t.Errorf("form: %v", err)
		}
		seenCode = r.Form.Get("code")
		if r.Form.Get("grant_type") != "authorization_code" {
			t.Errorf("grant_type = %q", r.Form.Get("grant_type"))
		}
		_ = json.NewEncoder(w).Encode(map[string]any{
			"access_token":  "epic-token",
			"refresh_token": "epic-refresh",
			"expires_in":    3600,
		})
	}))
	defer server.Close()

	provider := &codeProvider{
		fakeProvider: &fakeProvider{
			id:   "epic",
			name: "Epic Games Store",
			spec: store.WebLoginSpec{
				URL:               "https://www.epicgames.com/id/login",
				CookieNames:       []string{"EPIC_BEARER_TOKEN"},
				RedirectURLPrefix: "https://www.epicgames.com/id/api/redirect",
			},
			games: []*gamemodel.Game{{
				GameID:    "Sugar",
				PluginID:  "epic",
				Source:    "Epic",
				Name:      "Sugar",
				Platforms: []string{"PC (Windows)"},
			}},
		},
		spec: store.CodeExchangeSpec{URL: server.URL, HTTPMethod: http.MethodPost},
	}
	view := &fakeView{result: LoginResult{
		RedirectURL: "https://www.epicgames.com/id/api/redirect?code=epic%2Bcode",
		Cookies:     map[string]string{"EPIC_BEARER_TOKEN": "cookie-token"},
	}}

	manager := NewManager(db, view, provider)
	_, err := manager.Login(ctx, "epic")
	if err != nil {
		t.Fatal(err)
	}
	if seenCode != "epic+code" {
		t.Fatalf("exchanged code = %q", seenCode)
	}
	if provider.auth.AccessToken != "epic-token" {
		t.Fatalf("access token not applied to the provider: %+v", provider.auth)
	}
	if provider.auth.RefreshToken != "" {
		t.Fatalf("refresh token leaked to the plugin: %q", provider.auth.RefreshToken)
	}
	if provider.auth.Cookies == "" {
		t.Fatal("WebView cookies should be preserved in the session")
	}
	loaded, err := db.LoadSession(ctx, "epic")
	if err != nil {
		t.Fatal(err)
	}
	if loaded.AccessToken != "epic-token" || loaded.ExpiresAt.IsZero() {
		t.Fatalf("wrong persisted Epic session: %+v", loaded)
	}
}

func TestExtractAuthorizationCode(t *testing.T) {
	cases := []struct {
		name   string
		result LoginResult
		want   string
	}{
		{
			name:   "redirect query",
			result: LoginResult{RedirectURL: "https://embed.gog.com/on_login_success?origin=client&code=abc"},
			want:   "abc",
		},
		{
			name:   "epic json body",
			result: LoginResult{Body: `{"authorizationCode":"body-code","redirectUrl":"x"}`},
			want:   "body-code",
		},
		{
			name:   "cookie fallback",
			result: LoginResult{Cookies: map[string]string{"exchange_code": "cookie-code"}},
			want:   "cookie-code",
		},
		{
			name:   "no credentials",
			result: LoginResult{RedirectURL: "https://embed.gog.com/on_login_success"},
			want:   "",
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := extractAuthorizationCode(tc.result); got != tc.want {
				t.Fatalf("code = %q, expected %q", got, tc.want)
			}
		})
	}
}

func TestLoginWebViewErrorSavesNothing(t *testing.T) {
	db := newTestDB(t)
	ctx := context.Background()

	provider := &cookieProvider{&fakeProvider{
		id:   "steam",
		name: "Steam",
		spec: store.WebLoginSpec{URL: "https://steamcommunity.com/login"},
	}}
	manager := NewManager(db, &fakeView{err: errors.New("window closed")}, provider)

	if _, err := manager.Login(ctx, "steam"); err == nil {
		t.Fatal("expected an error when the WebView fails")
	}
	if _, err := db.LoadSession(ctx, "steam"); !errors.Is(err, database.ErrSessionNotFound) {
		t.Fatalf("no session should have been saved, got %v", err)
	}
}
