package auth

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"
	"time"

	authsession "github.com/playnux/core/auth/session"
	"github.com/playnux/core/database"
	"github.com/playnux/core/sources/contracts"
)

type refreshProvider struct {
	*fakeProvider
	spec store.OAuthRefreshSpec
	ok   bool
}

func (p *refreshProvider) OAuthRefreshSpec() (store.OAuthRefreshSpec, bool) {
	return p.spec, p.ok
}

func newRefreshDB(t *testing.T) *database.DB {
	t.Helper()
	db, err := database.Open(filepath.Join(t.TempDir(), "refresh.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { db.Close() })
	return db
}

func TestSessionCredentialsRefreshesWithoutRevealingRefreshToken(t *testing.T) {
	var seenGrant, seenRefresh, seenExtra string
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if err := r.ParseForm(); err != nil {
			t.Errorf("form: %v", err)
		}
		seenGrant = r.Form.Get("grant_type")
		seenRefresh = r.Form.Get("refresh_token")
		seenExtra = r.Form.Get("token_type")
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"access_token":"new-access","refresh_token":"new-refresh","expires_in":3600,"account_id":"acc-1"}`))
	}))
	defer server.Close()

	db := newRefreshDB(t)
	ctx := context.Background()
	extension := json.RawMessage(`{"version":1,"x":1}`)
	session := &authsession.Session{
		PluginID:     "epic",
		AccountID:    "acc-1",
		AccessToken:  "old-access",
		RefreshToken: "old-refresh",
		ExpiresAt:    time.Now().Add(-time.Hour),
		Cookies:      "sid=xyz",
		APIKey:       "key-1",
		Extension:    extension,
		Settings:     map[string]string{"theme": "dark"},
	}
	if err := db.SaveSession(ctx, session); err != nil {
		t.Fatal(err)
	}

	provider := &refreshProvider{
		fakeProvider: &fakeProvider{id: "epic", name: "Epic"},
		ok:           true,
		spec: store.OAuthRefreshSpec{
			URL:             server.URL,
			HTTPMethod:      http.MethodPost,
			ClientID:        "client",
			ClientSecret:    "secret",
			BasicAuth:       true,
			ExtraParameters: map[string]string{"token_type": "eg1"},
		},
	}
	manager := NewManager(db, nil, provider)
	credentials, err := manager.sessionCredentials(ctx, provider, session)
	if err != nil {
		t.Fatal(err)
	}
	if seenGrant != "refresh_token" || seenRefresh != "old-refresh" || seenExtra != "eg1" {
		t.Fatalf("refresh request = %q/%q/%q", seenGrant, seenRefresh, seenExtra)
	}
	if credentials.AccessToken != "new-access" || credentials.RefreshToken != "" {
		t.Fatalf("credentials = %+v", credentials)
	}
	if credentials.Cookies != "sid=xyz" || credentials.APIKey != "key-1" || string(credentials.Extension) != string(extension) {
		t.Fatalf("standard credentials lost during refresh: %+v", credentials)
	}
	saved, err := db.LoadSession(ctx, "epic")
	if err != nil {
		t.Fatal(err)
	}
	if saved.RefreshToken != "new-refresh" || saved.AccessToken != "new-access" {
		t.Fatalf("saved session = %+v", saved)
	}
	if saved.Settings["theme"] != "dark" || string(saved.Extension) != string(extension) {
		t.Fatalf("session metadata lost during refresh: %+v", saved)
	}
}

func TestSessionCredentialsDoesNotRefreshFreshToken(t *testing.T) {
	db := newRefreshDB(t)
	provider := &refreshProvider{
		fakeProvider: &fakeProvider{id: "epic", name: "Epic"},
		ok:           true,
		spec: store.OAuthRefreshSpec{
			URL:        "http://127.0.0.1:1/should-not-be-called",
			HTTPMethod: http.MethodPost,
		},
	}
	manager := NewManager(db, nil, provider)
	credentials, err := manager.sessionCredentials(context.Background(), provider, &authsession.Session{
		PluginID:     "epic",
		AccessToken:  "valid",
		RefreshToken: "kept-secret",
		ExpiresAt:    time.Now().Add(time.Hour),
	})
	if err != nil {
		t.Fatal(err)
	}
	if credentials.AccessToken != "valid" || credentials.RefreshToken != "" {
		t.Fatalf("credentials = %+v", credentials)
	}
}

func TestSessionCredentialsReportsInvalidGrantWithoutOverwritingSession(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusBadRequest)
		_, _ = w.Write([]byte(`{"error":"invalid_grant","error_description":"refresh token expired"}`))
	}))
	defer server.Close()
	db := newRefreshDB(t)
	ctx := context.Background()
	original := &authsession.Session{
		PluginID: "epic", AccessToken: "old", RefreshToken: "expired-refresh",
		ExpiresAt: time.Now().Add(-time.Hour),
	}
	if err := db.SaveSession(ctx, original); err != nil {
		t.Fatal(err)
	}
	provider := &refreshProvider{
		fakeProvider: &fakeProvider{id: "epic", name: "Epic"},
		ok:           true,
		spec: store.OAuthRefreshSpec{
			URL: server.URL, HTTPMethod: http.MethodPost,
		},
	}
	manager := NewManager(db, nil, provider)
	if _, err := manager.sessionCredentials(ctx, provider, original); err == nil || !strings.Contains(err.Error(), "invalid_grant") {
		t.Fatalf("invalid_grant not reported: %v", err)
	}
	saved, err := db.LoadSession(ctx, "epic")
	if err != nil {
		t.Fatal(err)
	}
	if saved.AccessToken != "old" || saved.RefreshToken != "expired-refresh" {
		t.Fatalf("failed refresh changed the saved session: %+v", saved)
	}
}

func TestSessionCredentialsReportsTemporaryFailureWithoutOverwritingSession(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusServiceUnavailable)
	}))
	defer server.Close()
	db := newRefreshDB(t)
	ctx := context.Background()
	original := &authsession.Session{
		PluginID: "epic", AccessToken: "old", RefreshToken: "refresh",
		ExpiresAt: time.Now().Add(-time.Hour),
	}
	if err := db.SaveSession(ctx, original); err != nil {
		t.Fatal(err)
	}
	provider := &refreshProvider{
		fakeProvider: &fakeProvider{id: "epic", name: "Epic"},
		ok:           true,
		spec: store.OAuthRefreshSpec{
			URL: server.URL, HTTPMethod: http.MethodPost,
		},
	}
	manager := NewManager(db, nil, provider)
	if _, err := manager.sessionCredentials(ctx, provider, original); err == nil || !strings.Contains(err.Error(), "503") {
		t.Fatalf("temporary failure not reported: %v", err)
	}
	saved, err := db.LoadSession(ctx, "epic")
	if err != nil {
		t.Fatal(err)
	}
	if saved.AccessToken != "old" || saved.RefreshToken != "refresh" {
		t.Fatalf("failed refresh changed the saved session: %+v", saved)
	}
}

func TestSessionCredentialsStripsRefreshTokenEvenWithoutOAuthSpec(t *testing.T) {
	db := newRefreshDB(t)
	provider := &refreshProvider{
		fakeProvider: &fakeProvider{id: "custom", name: "Custom"},
		ok:           false,
	}
	manager := NewManager(db, nil, provider)
	credentials, err := manager.sessionCredentials(context.Background(), provider, &authsession.Session{
		PluginID: "custom", AccessToken: "a", RefreshToken: "secret", APIKey: "key",
	})
	if err != nil {
		t.Fatal(err)
	}
	if credentials.RefreshToken != "" || credentials.APIKey != "key" {
		t.Fatalf("credentials = %+v", credentials)
	}
}

func TestPersistRefreshedKeepsEncryptedRefreshTokenAndExtension(t *testing.T) {
	db := newRefreshDB(t)
	ctx := context.Background()
	if err := db.SaveSession(ctx, &authsession.Session{
		PluginID: "custom", AccountID: "acc", RefreshToken: "secret-refresh",
		APIKey: "key-1", Extension: json.RawMessage(`{"v":1}`),
	}); err != nil {
		t.Fatal(err)
	}
	provider := &refreshProvider{
		fakeProvider: &fakeProvider{
			id: "custom", name: "Custom",
			auth: store.StoreAuth{AccessToken: "new-access", APIKey: "key-2"},
		},
		ok: true,
	}
	provider.fakeProvider.loginFunc = nil
	// Implement UpdatedCredentials through a dedicated wrapper.
	wrapped := &snapshotProvider{refreshProvider: provider}
	manager := NewManager(db, nil, wrapped)
	if err := manager.PersistProviderSession(ctx, "custom"); err != nil {
		t.Fatal(err)
	}
	saved, err := db.LoadSession(ctx, "custom")
	if err != nil {
		t.Fatal(err)
	}
	if saved.RefreshToken != "secret-refresh" || saved.AccessToken != "new-access" || saved.APIKey != "key-2" {
		t.Fatalf("persisted session = %+v", saved)
	}
	if string(saved.Extension) != `{"v":1}` {
		t.Fatalf("extension lost: %s", saved.Extension)
	}
}

type snapshotProvider struct{ *refreshProvider }

func (p *snapshotProvider) UpdatedCredentials() store.Credentials {
	return store.Credentials{AccessToken: "new-access", APIKey: "key-2"}
}

func TestAuthenticateRejectsMissingSession(t *testing.T) {
	db := newRefreshDB(t)
	provider := &refreshProvider{fakeProvider: &fakeProvider{id: "custom", name: "Custom"}}
	manager := NewManager(db, nil, provider)
	if err := manager.Authenticate(context.Background(), "custom"); err == nil || !errors.Is(err, err) {
		t.Fatalf("missing session accepted: %v", err)
	}
}
