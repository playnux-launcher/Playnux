package app

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"github.com/playnux/core/database"
	"github.com/playnux/core/models"
	"github.com/playnux/core/pluginapi"
)

const pluginSettingsPrefix = "plugin:"

// PluginSettings hands the frontend the schema of a plugin's settings screen
// plus the values the Core already knows. Secret fields never come back with a
// value: only the flag that a saved secret exists.
type PluginSettings struct {
	Plugin     pluginapi.Manifest `json:"plugin"`
	Values     map[string]string  `json:"values,omitempty"`
	Saved      map[string]bool    `json:"saved,omitempty"`
	Configured bool               `json:"configured"`
}

// Plugins lists the registered manifests. This is where the interface learns
// which screens to build and which fields each one needs.
func (c *App) Plugins() []pluginapi.Manifest {
	return c.plugins.Manifests()
}

// PluginSettings returns the plugin's manifest and non-secret values. The
// frontend builds the form with the theme's standard components from the
// declared types, without importing HTML from the plugin.
func (c *App) PluginSettings(ctx context.Context, id string) (PluginSettings, error) {
	registered, ok := c.plugins.Get(id)
	if !ok {
		return PluginSettings{}, fmt.Errorf("unknown plugin")
	}
	manifest := registered.Manifest()
	values, err := c.loadPluginSettings(ctx, manifest)
	if err != nil {
		return PluginSettings{}, err
	}
	c.metadataMu.Lock()
	configured := c.configured[id]
	c.metadataMu.Unlock()

	result := PluginSettings{
		Plugin:     manifest,
		Values:     make(map[string]string),
		Saved:      make(map[string]bool),
		Configured: configured,
	}
	for _, field := range manifest.Settings {
		if field.Secret {
			result.Saved[field.Key] = strings.TrimSpace(values[field.Key]) != ""
			continue
		}
		result.Values[field.Key] = values[field.Key]
	}
	return result, nil
}

// SavePluginSettings validates the values against the manifest and applies the
// plugin right away, without restarting Playnux. A secret field sent empty
// keeps the current secret; ClearPluginSettings removes it.
func (c *App) SavePluginSettings(ctx context.Context, id string, values map[string]string) error {
	c.metadataMu.Lock()
	defer c.metadataMu.Unlock()
	registered, ok := c.plugins.Get(id)
	if !ok {
		return fmt.Errorf("unknown plugin")
	}
	manifest := registered.Manifest()
	known := make(map[string]bool, len(manifest.Settings))
	for _, field := range manifest.Settings {
		known[field.Key] = true
	}
	for key := range values {
		if !known[key] {
			return fmt.Errorf("unknown setting: %s", key)
		}
	}
	existing, err := c.loadPluginSettings(ctx, manifest)
	if err != nil {
		return err
	}
	saved := make(map[string]string, len(manifest.Settings))
	for _, field := range manifest.Settings {
		value := strings.TrimSpace(values[field.Key])
		if field.Secret && value == "" {
			value = existing[field.Key]
		}
		saved[field.Key] = value
	}
	for _, field := range manifest.Settings {
		if field.Required && saved[field.Key] == "" {
			return fmt.Errorf("fill in all required settings")
		}
	}
	if err := c.storePluginSettings(ctx, manifest, saved); err != nil {
		return err
	}
	return c.loadPlugins(ctx)
}

// ClearPluginSettings removes everything the plugin saved in the vault.
func (c *App) ClearPluginSettings(ctx context.Context, id string) error {
	c.metadataMu.Lock()
	defer c.metadataMu.Unlock()
	registered, ok := c.plugins.Get(id)
	if !ok {
		return fmt.Errorf("unknown plugin")
	}
	if err := c.db.DeleteSession(ctx, pluginSessionKey(registered.Manifest())); err != nil {
		return err
	}
	return c.loadPlugins(ctx)
}

func (c *App) loadPluginSettings(ctx context.Context, manifest pluginapi.Manifest) (map[string]string, error) {
	session, err := c.db.LoadSession(ctx, pluginSessionKey(manifest))
	if errors.Is(err, database.ErrSessionNotFound) {
		return map[string]string{}, nil
	}
	if err != nil {
		return nil, err
	}
	return settingsFromSession(manifest, session), nil
}

func (c *App) storePluginSettings(ctx context.Context, manifest pluginapi.Manifest, values map[string]string) error {
	empty := true
	for _, value := range values {
		if strings.TrimSpace(value) != "" {
			empty = false
			break
		}
	}
	key := pluginSessionKey(manifest)
	if empty {
		return c.db.DeleteSession(ctx, key)
	}
	session := &models.Session{PluginID: key, Settings: values}
	// Legacy fields stay filled for the screens and routines that still read
	// AccountID/APIKey directly.
	for _, field := range manifest.Settings {
		value := strings.TrimSpace(values[field.Key])
		if field.Secret {
			if session.APIKey == "" {
				session.APIKey = value
			}
		} else if session.AccountID == "" {
			session.AccountID = value
		}
	}
	return c.db.SaveSession(ctx, session)
}

// pluginSessionKey keeps metadata credentials under the key already used by
// earlier versions and reserves "plugin:" for the other plugins.
func pluginSessionKey(manifest pluginapi.Manifest) string {
	if manifest.Kind == pluginapi.KindMetadata {
		return metadataSessionPrefix + manifest.ID
	}
	return pluginSettingsPrefix + manifest.ID
}
