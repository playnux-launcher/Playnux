package store

import (
	"sort"
	"strings"

	authsession "github.com/playnux/core/auth/session"
)

// SessionFromAuth converts credentials into a persistable session.
func SessionFromAuth(pluginID string, auth StoreAuth) *authsession.Session {
	return &authsession.Session{
		PluginID:     pluginID,
		AccountID:    auth.AccountID,
		AccessToken:  auth.AccessToken,
		RefreshToken: auth.RefreshToken,
		ExpiresAt:    auth.ExpiresAt,
		Cookies:      auth.Cookies,
		APIKey:       auth.APIKey,
		Extension:    auth.Extension,
	}
}

// AuthFromSession rebuilds the credentials from a saved session.
func AuthFromSession(s *authsession.Session) StoreAuth {
	return StoreAuth{
		AccountID:    s.AccountID,
		AccessToken:  s.AccessToken,
		RefreshToken: s.RefreshToken,
		ExpiresAt:    s.ExpiresAt,
		Cookies:      s.Cookies,
		APIKey:       s.APIKey,
		Extension:    s.Extension,
	}
}

// FormatCookies serializes cookies deterministically ("a=1; b=2").
func FormatCookies(cookies map[string]string) string {
	if len(cookies) == 0 {
		return ""
	}
	names := make([]string, 0, len(cookies))
	for name := range cookies {
		names = append(names, name)
	}
	sort.Strings(names)

	parts := make([]string, 0, len(names))
	for _, name := range names {
		parts = append(parts, name+"="+cookies[name])
	}
	return strings.Join(parts, "; ")
}
