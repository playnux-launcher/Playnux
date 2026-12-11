package app

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"

	"github.com/playnux/core/database"
	"github.com/playnux/core/metadata"
	"github.com/playnux/core/models"
	"github.com/playnux/core/pluginapi"
	"github.com/playnux/core/store"
)

const (
	metadataPolicyKey     = "metadata.policy"
	metadataSessionPrefix = "metadata:"
)

type MetadataPolicy struct {
	Automatic bool     `json:"automatic"`
	Sources   []string `json:"sources"`
	Mode      string   `json:"mode"`
}

type MetadataSettings struct {
	Policy      MetadataPolicy  `json:"policy"`
	IGDB        bool            `json:"igdb"`
	SteamGridDB bool            `json:"steamgriddb"`
	SavedKeys   map[string]bool `json:"saved_keys"`
}

func (c *App) MetadataPolicy(ctx context.Context) (MetadataPolicy, error) {
	policy := MetadataPolicy{Sources: c.metadataSources(), Mode: metadata.ModeMissing}
	raw, err := c.db.GetSetting(ctx, metadataPolicyKey)
	if errors.Is(err, database.ErrSettingNotFound) {
		return policy, nil
	}
	if err != nil {
		return policy, err
	}
	// Legacy settings only populate Automatic. Their individual modes are
	// replaced by the conservative default when no global rule was saved.
	err = json.Unmarshal([]byte(raw), &policy)
	return policy, err
}

func (c *App) MetadataSettings(ctx context.Context) (MetadataSettings, error) {
	policy, err := c.MetadataPolicy(ctx)
	if err != nil {
		return MetadataSettings{}, err
	}
	service := c.metadataService()
	saved := make(map[string]bool)
	for _, manifest := range c.plugins.Manifests() {
		if manifest.Kind != pluginapi.KindMetadata {
			continue
		}
		session, err := c.providerCredentials(ctx, manifest.ID)
		if err != nil {
			return MetadataSettings{}, err
		}
		saved[manifest.ID] = session.APIKey != ""
	}
	return MetadataSettings{
		Policy:      policy,
		SavedKeys:   saved,
		IGDB:        service.ConfiguredCapability(pluginapi.CapabilityInfo),
		SteamGridDB: service.ConfiguredCapability(pluginapi.CapabilityArtwork),
	}, nil
}

func (c *App) validateMetadataPolicy(policy MetadataPolicy) error {
	if policy.Mode != metadata.ModeMissing && policy.Mode != metadata.ModeReplace {
		return fmt.Errorf("select a valid update rule")
	}
	if len(policy.Sources) == 0 {
		return fmt.Errorf("select at least one source")
	}
	allowed := make(map[string]bool)
	for _, source := range c.metadataSources() {
		allowed[source] = true
	}
	for _, source := range policy.Sources {
		if !allowed[source] {
			return fmt.Errorf("unknown or duplicate metadata source")
		}
		delete(allowed, source)
	}
	return nil
}

func (c *App) SaveMetadataPolicy(ctx context.Context, policy MetadataPolicy) error {
	if err := c.validateMetadataPolicy(policy); err != nil {
		return err
	}
	raw, err := json.Marshal(policy)
	if err != nil {
		return err
	}
	return c.db.SetSetting(ctx, metadataPolicyKey, string(raw))
}

// metadataSources lists the store and the registered metadata plugins. The
// registration order defines the initial priority shown in the interface.
func (c *App) metadataSources() []string {
	sources := []string{metadata.SourceStore}
	for _, manifest := range c.plugins.Manifests() {
		if manifest.Kind == pluginapi.KindMetadata {
			sources = append(sources, manifest.ID)
		}
	}
	return sources
}

// loadPlugins applies the saved settings to each registered plugin and swaps
// the services in use. It must be called with metadataMu locked, except during
// initialization.
func (c *App) loadPlugins(ctx context.Context) error {
	metadataPlugins := make([]pluginapi.MetadataPlugin, 0)
	compatibilityPlugins := make([]pluginapi.CompatibilityPlugin, 0)
	configured := make(map[string]bool)
	for _, registered := range c.plugins.All() {
		manifest := registered.Manifest()
		if _, disabled := c.pluginDisabled(manifest.ID); disabled {
			configured[manifest.ID] = false
			continue
		}
		settings, err := c.loadPluginSettings(ctx, manifest)
		if err != nil {
			return err
		}
		switch plugin := registered.(type) {
		case pluginapi.MetadataPlugin:
			configuredPlugin := pluginValue(c, manifest.ID, manifest.Name, func() pluginapi.MetadataPlugin { return plugin.WithSettings(settings) })
			if configuredPlugin == nil {
				configured[manifest.ID] = false
				continue
			}
			metadataPlugins = append(metadataPlugins, configuredPlugin)
			configured[manifest.ID] = pluginValue(c, manifest.ID, manifest.Name, configuredPlugin.Configured)
		case pluginapi.CompatibilityPlugin:
			configuredPlugin := pluginValue(c, manifest.ID, manifest.Name, func() pluginapi.CompatibilityPlugin { return plugin.WithSettings(settings) })
			if configuredPlugin == nil {
				configured[manifest.ID] = false
				continue
			}
			compatibilityPlugins = append(compatibilityPlugins, configuredPlugin)
			configured[manifest.ID] = pluginValue(c, manifest.ID, manifest.Name, configuredPlugin.Configured)
		}
	}
	c.metadata = &metadata.Service{
		Plugins:          metadataPlugins,
		OnPluginFailure:  c.disablePlugin,
		IsPluginDisabled: func(id string) bool { _, disabled := c.pluginDisabled(id); return disabled },
	}
	c.compatibility = compatibilityPlugins
	c.configured = configured
	return nil
}

func (c *App) metadataPlugin(id string) (pluginapi.MetadataPlugin, bool) {
	registered, ok := c.plugins.Get(id)
	if !ok {
		return nil, false
	}
	plugin, ok := registered.(pluginapi.MetadataPlugin)
	if !ok {
		return nil, false
	}
	return plugin, true
}

// settingsFromSession builds the manifest values from the vault. New sessions
// store a map per key; older sessions keep working with the identifier and
// secret mapping. Secret fields never leave the Core: they reach the plugin
// only to configure the request.
func settingsFromSession(manifest pluginapi.Manifest, session *models.Session) map[string]string {
	settings := make(map[string]string, len(manifest.Settings))
	if len(session.Settings) > 0 {
		for _, field := range manifest.Settings {
			settings[field.Key] = session.Settings[field.Key]
		}
		return settings
	}
	for _, field := range manifest.Settings {
		if field.Secret {
			settings[field.Key] = session.APIKey
		} else {
			settings[field.Key] = session.AccountID
		}
	}
	return settings
}

func settingsFromCredentials(manifest pluginapi.Manifest, clientID, key string) map[string]string {
	settings := make(map[string]string, len(manifest.Settings))
	for _, field := range manifest.Settings {
		if field.Secret {
			settings[field.Key] = key
		} else {
			settings[field.Key] = clientID
		}
	}
	return settings
}

func (c *App) providerCredentials(ctx context.Context, id string) (*models.Session, error) {
	session, err := c.db.LoadSession(ctx, metadataSessionPrefix+id)
	if errors.Is(err, database.ErrSessionNotFound) {
		return &models.Session{}, nil
	}
	return session, err
}

func (c *App) SetMetadataCredentials(ctx context.Context, id, clientID, key string) error {
	c.metadataMu.Lock()
	defer c.metadataMu.Unlock()
	clientID, key = strings.TrimSpace(clientID), strings.TrimSpace(key)
	plugin, ok := c.metadataPlugin(id)
	if !ok {
		return fmt.Errorf("unknown metadata provider")
	}
	manifest := plugin.Manifest()
	if key == "" && clientID == "" {
		if err := c.db.DeleteSession(ctx, pluginSessionKey(manifest)); err != nil {
			return err
		}
	} else {
		settings := settingsFromCredentials(manifest, clientID, key)
		for _, field := range manifest.Settings {
			if field.Required && strings.TrimSpace(settings[field.Key]) == "" {
				return fmt.Errorf("fill in the provider credentials")
			}
		}
		if err := c.storePluginSettings(ctx, manifest, settings); err != nil {
			return err
		}
	}
	return c.loadPlugins(ctx)
}

// ConfigureAccount saves a store's public credentials without opening the
// WebView. The Core does not know the ID: the UI/composition says which store
// it is.
func (c *App) ConfigureAccount(ctx context.Context, storeID, accountID, key string, clearKey bool) error {
	accountID, key = strings.TrimSpace(accountID), strings.TrimSpace(key)
	provider, ok := c.providers[storeID]
	if !ok {
		return fmt.Errorf("store %q is not registered", storeID)
	}
	if validator, ok := provider.(store.AccountIDValidator); ok {
		if err := validator.ValidateAccountID(accountID); err != nil {
			return err
		}
	}
	session, err := c.db.LoadSession(ctx, storeID)
	if errors.Is(err, database.ErrSessionNotFound) {
		session = &models.Session{PluginID: storeID}
	} else if err != nil {
		return err
	}
	session.AccountID = accountID
	if clearKey {
		session.APIKey = ""
	} else if key != "" {
		session.APIKey = key
	}
	return c.db.SaveSession(ctx, session)
}
