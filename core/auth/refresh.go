package auth

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	authsession "github.com/playnux/core/auth/session"
	"github.com/playnux/core/sources/contracts"
)

// sessionCredentials prepares the credentials the plugin is allowed to see. The
// refresh token is never handed to the plugin: when the store declares an
// OAuthRefreshSpec, the Core renews the access token over HTTP and returns only
// the short-lived credential package.
func (m *Manager) sessionCredentials(ctx context.Context, provider store.StoreProvider, session *authsession.Session) (store.Credentials, error) {
	credentials := store.AuthFromSession(session)
	// Contract rule: the plugin only sees the access token.
	credentials.RefreshToken = ""

	refresher, ok := provider.(store.OAuthRefresher)
	if !ok {
		return credentials, nil
	}
	var spec store.OAuthRefreshSpec
	var declared bool
	if err := m.callProvider(provider, "oauth refresh spec", func() error {
		spec, declared = refresher.OAuthRefreshSpec()
		return nil
	}); err != nil {
		return store.Credentials{}, err
	}
	ok = declared
	if !ok || spec.URL == "" || session.RefreshToken == "" || tokenFresh(session.ExpiresAt) {
		return credentials, nil
	}

	form := url.Values{
		"grant_type":    {"refresh_token"},
		"refresh_token": {session.RefreshToken},
	}
	refreshed, err := requestToken(ctx, endpointFromRefresh(spec), form)
	if err != nil {
		return store.Credentials{}, fmt.Errorf("refresh session for %s: %w", provider.Name(), err)
	}
	if refreshed.AccessToken == "" {
		return store.Credentials{}, fmt.Errorf("refresh session for %s: response without access_token", provider.Name())
	}
	if refreshed.RefreshToken == "" {
		refreshed.RefreshToken = session.RefreshToken
	}
	if refreshed.AccountID == "" {
		refreshed.AccountID = session.AccountID
	}
	refreshed.Cookies = session.Cookies
	refreshed.APIKey = session.APIKey
	refreshed.Extension = session.Extension

	updated := store.SessionFromAuth(provider.ID(), refreshed)
	updated.Settings = session.Settings
	if err := m.db.SaveSession(ctx, updated); err != nil {
		return store.Credentials{}, err
	}

	// The plugin receives only the access token; the refresh token stays in the encrypted database.
	refreshed.RefreshToken = ""
	return refreshed, nil
}

func endpointFromRefresh(spec store.OAuthRefreshSpec) tokenEndpoint {
	return tokenEndpoint{
		URL:             spec.URL,
		HTTPMethod:      spec.HTTPMethod,
		ClientID:        spec.ClientID,
		ClientSecret:    spec.ClientSecret,
		BasicAuth:       spec.BasicAuth,
		ClientIDInBody:  spec.ClientIDInBody,
		ExtraParameters: spec.ExtraParameters,
	}
}

func tokenFresh(expiresAt time.Time) bool {
	if expiresAt.IsZero() {
		return false
	}
	return time.Until(expiresAt) > time.Minute
}

// tokenEndpoint describes an OAuth call declared by a plugin. The Core executes
// the request: the plugin never receives or sends session tokens.
type tokenEndpoint struct {
	URL             string
	HTTPMethod      string
	ClientID        string
	ClientSecret    string
	BasicAuth       bool
	ClientIDInBody  bool
	ExtraParameters map[string]string
}

// requestToken performs the OAuth call and normalizes the response into
// Credentials. It serves both authorization_code and refresh_token.
func requestToken(ctx context.Context, spec tokenEndpoint, form url.Values) (store.Credentials, error) {
	if strings.TrimSpace(spec.URL) == "" {
		return store.Credentials{}, fmt.Errorf("token endpoint is not declared")
	}
	for key, value := range spec.ExtraParameters {
		form.Set(key, value)
	}
	if spec.ClientIDInBody && spec.ClientID != "" {
		form.Set("client_id", spec.ClientID)
	}

	method := spec.HTTPMethod
	if method == "" {
		method = http.MethodPost
	}
	endpoint := spec.URL
	var body io.Reader
	if method == http.MethodGet {
		query := form
		if !spec.ClientIDInBody {
			query.Set("client_id", spec.ClientID)
			query.Set("client_secret", spec.ClientSecret)
		}
		endpoint += "?" + query.Encode()
	} else {
		body = strings.NewReader(form.Encode())
	}

	req, err := http.NewRequestWithContext(ctx, method, endpoint, body)
	if err != nil {
		return store.Credentials{}, err
	}
	if method != http.MethodGet {
		req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	}
	if spec.BasicAuth {
		req.SetBasicAuth(spec.ClientID, spec.ClientSecret)
	}

	client := &http.Client{Timeout: 20 * time.Second}
	resp, err := client.Do(req)
	if err != nil {
		return store.Credentials{}, err
	}
	defer resp.Body.Close()
	payload, err := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	if err != nil {
		return store.Credentials{}, err
	}
	if resp.StatusCode != http.StatusOK {
		var oauthErr struct {
			Error            string `json:"error"`
			ErrorDescription string `json:"error_description"`
		}
		_ = json.Unmarshal(payload, &oauthErr)
		if oauthErr.Error != "" {
			return store.Credentials{}, fmt.Errorf("token server error: %s (%s)", oauthErr.Error, resp.Status)
		}
		return store.Credentials{}, fmt.Errorf("token server returned status %d", resp.StatusCode)
	}

	var token struct {
		AccessToken  string `json:"access_token"`
		RefreshToken string `json:"refresh_token"`
		ExpiresIn    int64  `json:"expires_in"`
		ExpiresAt    string `json:"expires_at"`
		AccountID    string `json:"account_id"`
		UserID       any    `json:"user_id"`
	}
	if err := json.Unmarshal(payload, &token); err != nil {
		return store.Credentials{}, err
	}

	expiresAt := time.Time{}
	if token.ExpiresIn > 0 {
		expiresAt = time.Now().Add(time.Duration(token.ExpiresIn) * time.Second)
	} else if token.ExpiresAt != "" {
		if parsed, err := time.Parse(time.RFC3339, token.ExpiresAt); err == nil {
			expiresAt = parsed
		}
	}
	accountID := token.AccountID
	if accountID == "" && token.UserID != nil {
		accountID = fmt.Sprint(token.UserID)
		if number, ok := token.UserID.(float64); ok {
			accountID = strconv.FormatInt(int64(number), 10)
		}
	}

	return store.Credentials{
		AccountID:    accountID,
		AccessToken:  token.AccessToken,
		RefreshToken: token.RefreshToken,
		ExpiresAt:    expiresAt,
	}, nil
}
