package session

import (
	"encoding/json"
	"time"
)

// Session is the persisted digital session of a store. Sensitive by nature:
// the database package stores this record encrypted (AES-GCM) in SQLite.
type Session struct {
	PluginID     string            `json:"plugin_id"`
	AccountID    string            `json:"account_id,omitempty"`
	AccessToken  string            `json:"access_token,omitempty"`
	RefreshToken string            `json:"refresh_token,omitempty"`
	ExpiresAt    time.Time         `json:"expires_at"`
	Cookies      string            `json:"cookies,omitempty"`
	APIKey       string            `json:"api_key,omitempty"`
	Extension    json.RawMessage   `json:"extension,omitempty"`
	Settings     map[string]string `json:"settings,omitempty"`
	UpdatedAt    time.Time         `json:"updated_at"`
}
