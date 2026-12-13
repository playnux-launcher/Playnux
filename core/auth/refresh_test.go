package auth

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	authsession "github.com/playnux/core/auth/session"
	"github.com/playnux/core/database"
	"github.com/playnux/core/sources/contracts"
)

type refreshProvider struct {
	*fakeProvider
	spec store.TokenRefreshSpec
}

func (p *refreshProvider) TokenRefreshSpec() store.TokenRefreshSpec { return p.spec }

func TestSessionAuthRefreshesWithoutRevealingRefreshToken(t *testing.T) {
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

	db, err := database.Open(":memory:")
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	ctx := context.Background()
	session := &authsession.Session{
		PluginID:     "epic",
		AccountID:    "acc-1",
		AccessToken:  "old-access",
		RefreshToken: "old-refresh",
		ExpiresAt:    time.Now().Add(-time.Hour),
	}
	if err := db.SaveSession(ctx, session); err != nil {
		t.Fatal(err)
	}

	provider := &refreshProvider{
		fakeProvider: &fakeProvider{id: "epic", name: "Epic"},
		spec: store.TokenRefreshSpec{
			URL:             server.URL,
			HTTPMethod:      http.MethodPost,
			ClientID:        "client",
			ClientSecret:    "secret",
			BasicAuth:       true,
			ExtraParameters: map[string]string{"token_type": "eg1"},
		},
	}
	manager := NewManager(db, nil, provider)
	auth, err := manager.sessionAuth(ctx, provider, session)
	if err != nil {
		t.Fatal(err)
	}

	if seenGrant != "refresh_token" || seenRefresh != "old-refresh" || seenExtra != "eg1" {
		t.Fatalf("refresh request = %q/%q/%q", seenGrant, seenRefresh, seenExtra)
	}
	if auth.AccessToken != "new-access" {
		t.Fatalf("access token = %q", auth.AccessToken)
	}
	if auth.RefreshToken != "" {
		t.Fatalf("refresh token leaked to the plugin: %q", auth.RefreshToken)
	}
	saved, err := db.LoadSession(ctx, "epic")
	if err != nil {
		t.Fatal(err)
	}
	if saved.RefreshToken != "new-refresh" || saved.AccessToken != "new-access" {
		t.Fatalf("saved session = %+v", saved)
	}
}

func TestSessionAuthDoesNotRefreshFreshToken(t *testing.T) {
	db, err := database.Open(":memory:")
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	provider := &refreshProvider{
		fakeProvider: &fakeProvider{id: "epic", name: "Epic"},
		spec: store.TokenRefreshSpec{
			URL:        "http://127.0.0.1:1/should-not-be-called",
			HTTPMethod: http.MethodPost,
		},
	}
	manager := NewManager(db, nil, provider)
	auth, err := manager.sessionAuth(context.Background(), provider, &authsession.Session{
		PluginID:     "epic",
		AccessToken:  "valid",
		RefreshToken: "kept-secret",
		ExpiresAt:    time.Now().Add(time.Hour),
	})
	if err != nil {
		t.Fatal(err)
	}
	if auth.AccessToken != "valid" || auth.RefreshToken != "" {
		t.Fatalf("auth = %+v", auth)
	}
}
