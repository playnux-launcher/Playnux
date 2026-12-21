package plugins

import (
	"context"
	"errors"
	"fmt"
	"strings"

	authsession "github.com/playnux/core/auth/session"
	"github.com/playnux/core/database"
	"github.com/playnux/core/plugins/api"
)

const settingsPrefix = "plugin:"
const metadataSettingsPrefix = "metadata:"

type SessionStore interface {
	SaveSession(context.Context, *authsession.Session) error
	LoadSession(context.Context, string) (*authsession.Session, error)
	DeleteSession(context.Context, string) error
}

type PluginSettings struct {
	Plugin     pluginapi.Manifest `json:"plugin"`
	Values     map[string]string  `json:"values,omitempty"`
	Saved      map[string]bool    `json:"saved,omitempty"`
	Configured bool               `json:"configured"`
}

type Settings struct {
	Registry Registry
	Store    SessionStore
}

func (s Settings) Read(ctx context.Context, id string, configured bool) (PluginSettings, error) {
	registered, ok := s.Registry.Get(id)
	if !ok {
		return PluginSettings{}, fmt.Errorf("unknown plugin")
	}
	manifest := registered.Manifest()
	values, err := LoadSettings(ctx, s.Store, manifest)
	if err != nil {
		return PluginSettings{}, err
	}
	result := PluginSettings{Plugin: manifest, Values: make(map[string]string), Saved: make(map[string]bool), Configured: configured}
	for _, field := range manifest.SettingFields() {
		if field.Secret {
			result.Saved[field.Key] = strings.TrimSpace(values[field.Key]) != ""
			continue
		}
		result.Values[field.Key] = values[field.Key]
	}
	return result, nil
}

// Add merges values and explicitly removes the listed keys. Keys not provided
// keep their stored value; secret fields with an empty value also keep it
// unless the key is listed in remove.
func (s Settings) Add(ctx context.Context, id string, values map[string]string, remove []string, retry func(), reload func() error) error {
	registered, ok := s.Registry.Get(id)
	if !ok {
		return fmt.Errorf("unknown plugin")
	}
	manifest := registered.Manifest()
	fields := manifest.SettingFields()
	known := make(map[string]bool, len(fields))
	for _, field := range fields {
		known[field.Key] = true
	}
	removed := make(map[string]bool, len(remove))
	for _, key := range remove {
		if !known[key] {
			return fmt.Errorf("unknown setting: %s", key)
		}
		removed[key] = true
	}
	for key := range values {
		if !known[key] {
			return fmt.Errorf("unknown setting: %s", key)
		}
	}
	existing, err := LoadSettings(ctx, s.Store, manifest)
	if err != nil {
		return err
	}
	saved := make(map[string]string, len(fields))
	for _, field := range fields {
		if removed[field.Key] {
			saved[field.Key] = ""
			continue
		}
		value, provided := values[field.Key]
		if !provided {
			value = existing[field.Key]
		} else {
			value = strings.TrimSpace(value)
		}
		if field.Secret && value == "" {
			value = existing[field.Key]
		}
		saved[field.Key] = value
	}
	for _, field := range fields {
		if field.Required && !removed[field.Key] && saved[field.Key] == "" {
			return fmt.Errorf("fill in all required settings")
		}
	}
	if err := SaveSettings(ctx, s.Store, manifest, saved); err != nil {
		return err
	}
	if retry != nil {
		retry()
	}
	if reload != nil {
		return reload()
	}
	return nil
}

func SessionKey(manifest pluginapi.Manifest) string {
	if manifest.Kind == pluginapi.KindStore {
		return manifest.ID
	}
	if manifest.Kind == pluginapi.KindMetadata {
		return metadataSettingsPrefix + manifest.ID
	}
	return settingsPrefix + manifest.ID
}

func LoadSettings(ctx context.Context, store SessionStore, manifest pluginapi.Manifest) (map[string]string, error) {
	session, err := store.LoadSession(ctx, SessionKey(manifest))
	if errors.Is(err, database.ErrSessionNotFound) {
		return map[string]string{}, nil
	}
	if err != nil {
		return nil, err
	}
	return ValuesFromSession(manifest, session), nil
}

func ValuesFromSession(manifest pluginapi.Manifest, session *authsession.Session) map[string]string {
	settings := make(map[string]string, len(manifest.SettingFields()))
	if len(session.Settings) > 0 {
		for _, field := range manifest.SettingFields() {
			settings[field.Key] = session.Settings[field.Key]
		}
		return settings
	}
	for _, field := range manifest.SettingFields() {
		if field.Secret {
			settings[field.Key] = session.APIKey
		} else if field.Key == "account_id" {
			settings[field.Key] = session.AccountID
		} else if field.Default != "" {
			settings[field.Key] = field.Default
		} else {
			settings[field.Key] = ""
		}
	}
	return settings
}

func ValuesFromCredentials(manifest pluginapi.Manifest, clientID, key string) map[string]string {
	settings := make(map[string]string, len(manifest.SettingFields()))
	for _, field := range manifest.SettingFields() {
		if field.Secret {
			settings[field.Key] = key
		} else {
			settings[field.Key] = clientID
		}
	}
	return settings
}

func SaveSettings(ctx context.Context, store SessionStore, manifest pluginapi.Manifest, values map[string]string) error {
	empty := true
	for _, value := range values {
		if strings.TrimSpace(value) != "" {
			empty = false
			break
		}
	}
	key := SessionKey(manifest)
	if empty {
		return store.DeleteSession(ctx, key)
	}
	session, err := store.LoadSession(ctx, key)
	if errors.Is(err, database.ErrSessionNotFound) {
		session = &authsession.Session{PluginID: key}
	} else if err != nil {
		return err
	}
	if session == nil {
		session = &authsession.Session{PluginID: key}
	}
	session.Settings = values
	// Keep compatibility with store providers and metadata code still using the legacy fields.
	for _, field := range manifest.SettingFields() {
		value := strings.TrimSpace(values[field.Key])
		if field.Secret {
			session.APIKey = value
		} else if field.Key == "account_id" {
			session.AccountID = value
		}
	}
	return store.SaveSession(ctx, session)
}
