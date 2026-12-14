package app

import (
	"context"
	"encoding/json"
	"fmt"
	"github.com/playnux/core/api/system"
	"github.com/playnux/core/metadata"
	coreplugins "github.com/playnux/core/plugins"
	"github.com/playnux/core/plugins/api"
	"strings"
)

// PluginSettings hands the UI the manifest schema and the Core's saved values.
// Secret fields never return their values, only whether one is stored.
type PluginSettings = system.PluginSettings

func (c *App) pluginSettingsService() coreplugins.Settings {
	return coreplugins.Settings{Registry: c.plugins, Store: c.db}
}

// Plugins lists registered manifests for the UI and theme API.
func (c *App) Plugins() []pluginapi.Manifest { return c.plugins.Manifests() }

func (c *App) PluginSettings(ctx context.Context, id string) (PluginSettings, error) {
	c.metadataMu.Lock()
	configured := c.configured[id]
	c.metadataMu.Unlock()
	result, err := c.pluginSettingsService().Read(ctx, id, configured)
	if err != nil {
		return PluginSettings{}, err
	}
	return PluginSettings{Plugin: result.Plugin, Values: result.Values, Saved: result.Saved, Configured: result.Configured}, nil
}

func (c *App) SavePluginSettings(ctx context.Context, id string, values map[string]string) error {
	registered, ok := c.plugins.Get(id)
	if !ok {
		return fmt.Errorf("unknown plugin")
	}
	storePlugin := registered.Manifest().Kind == pluginapi.KindStore
	c.metadataMu.Lock()
	err := c.pluginSettingsService().Save(ctx, id, values,
		func() { c.pluginFailures().Clear(id) },
		func() error { return c.loadPlugins(ctx) },
	)
	c.metadataMu.Unlock()
	if err != nil {
		return err
	}
	if storePlugin {
		if _, err := c.SyncStore(ctx, id); err != nil {
			return fmt.Errorf("settings saved, but library synchronization failed: %w", err)
		}
	}
	return nil
}

func (c *App) ClearPluginSettings(ctx context.Context, id string) error {
	c.metadataMu.Lock()
	defer c.metadataMu.Unlock()
	return c.pluginSettingsService().Clear(ctx, id, func() error { return c.loadPlugins(ctx) })
}

// RunPluginAction is the single namespaced dispatcher for plugin actions. The
// action ID must be "<pluginID>.<action>", declared in that plugin's manifest
// as a plugin or search action. args and the result are structured JSON.
func (c *App) RunPluginAction(ctx context.Context, actionID string, args json.RawMessage) (json.RawMessage, error) {
	actionID = strings.TrimSpace(actionID)
	pluginID := ""
	for _, candidate := range c.plugins.All() {
		id := candidate.Manifest().ID
		if len(id) > len(pluginID) && strings.HasPrefix(actionID, id+".") {
			pluginID = id
		}
	}
	if pluginID == "" || len(actionID) == len(pluginID)+1 {
		return nil, fmt.Errorf("plugin action %q must use <pluginID>.<action>", actionID)
	}
	registered, ok := c.plugins.Get(pluginID)
	if !ok {
		return nil, fmt.Errorf("unknown plugin action %q: plugin %q is not registered", actionID, pluginID)
	}
	manifest := registered.Manifest()
	actionType, declared := manifestAction(manifest, actionID)
	if !declared || actionType != "plugin" && actionType != "search" {
		return nil, fmt.Errorf("unknown plugin action %q for plugin %q", actionID, pluginID)
	}
	provider, ok := registered.(pluginapi.ActionHandler)
	if !ok {
		return nil, fmt.Errorf("plugin %q does not implement actions", pluginID)
	}
	if len(args) == 0 {
		args = json.RawMessage(`{}`)
	}
	if !json.Valid(args) {
		return nil, fmt.Errorf("plugin action %q received invalid JSON arguments", actionID)
	}
	result, err := pluginCall(c, pluginID, manifest.Name, func() (json.RawMessage, error) {
		return provider.RunAction(ctx, actionID, args)
	})
	if err != nil {
		return nil, err
	}
	if len(result) == 0 {
		return json.RawMessage(`null`), nil
	}
	if !json.Valid(result) {
		return nil, fmt.Errorf("plugin action %q returned invalid JSON", actionID)
	}
	return result, nil
}

// manifestAction finds a declared action ID and returns its declared type.
func manifestAction(manifest pluginapi.Manifest, actionID string) (string, bool) {
	for _, screen := range manifest.Screens {
		for _, action := range screen.Actions {
			if action.ID == actionID {
				return action.Type, true
			}
		}
		for _, tab := range screen.Tabs {
			for _, action := range tab.Actions {
				if action.ID == actionID {
					return action.Type, true
				}
			}
		}
	}
	for _, tab := range manifest.PropertyTabs {
		for _, action := range tab.Actions {
			if action.ID == actionID {
				return action.Type, true
			}
		}
	}
	return "", false
}

// The helpers below keep a small compatibility seam for metadata and store
// setup while session behavior lives in core/plugins.
func (c *App) loadPluginSettings(ctx context.Context, manifest pluginapi.Manifest) (map[string]string, error) {
	return coreplugins.LoadSettings(ctx, c.db, manifest)
}

func (c *App) storePluginSettings(ctx context.Context, manifest pluginapi.Manifest, values map[string]string) error {
	return coreplugins.SaveSettings(ctx, c.db, manifest, values)
}

func pluginSessionKey(manifest pluginapi.Manifest) string { return coreplugins.SessionKey(manifest) }

type CatalogItem = system.CatalogItem
type PluginCatalog = system.PluginCatalog

func (c *App) pluginCatalogService() coreplugins.CatalogService {
	return coreplugins.CatalogService{Data: c.db, HTTP: c.catalogClient, ThemeDir: ThemesDir, Keys: c.catalogSigningKeys}
}

// PluginCatalog exposes the merged registry/install state to the UI.
func (c *App) PluginCatalog(ctx context.Context) (PluginCatalog, error) {
	catalog, err := c.pluginCatalogService().List(ctx)
	if err != nil {
		return PluginCatalog{}, err
	}
	result := PluginCatalog{Warning: catalog.Warning, Items: make([]CatalogItem, 0, len(catalog.Items))}
	for _, item := range catalog.Items {
		result.Items = append(result.Items, CatalogItem{ID: item.ID, Name: item.Name, Category: item.Category,
			Description: item.Description, ReadmeURL: item.ReadmeURL, Author: item.Author, Repository: item.Repository, Homepage: item.Homepage,
			Icon: item.Icon, Updated: item.Updated, Version: item.Version, Installed: item.Installed,
			InstalledVersion: item.InstalledVersion, UpdateAvailable: item.UpdateAvailable,
			ReviewStatus: item.ReviewStatus, ReviewVersion: item.ReviewVersion})
	}
	return result, nil
}

func (c *App) PluginReadme(ctx context.Context, id string) (system.PluginReadme, error) {
	readme, err := c.pluginCatalogService().Readme(ctx, id)
	return system.PluginReadme{Markdown: readme.Markdown, BaseURL: readme.BaseURL}, err
}

func (c *App) InstallPlugin(ctx context.Context, id string) error {
	return c.pluginCatalogService().Install(ctx, id)
}

func (c *App) InstallPluginPackage(_ context.Context, source string) error {
	return c.pluginCatalogService().InstallPackage(source)
}

func (c *App) RemovePlugin(ctx context.Context, id string) error {
	return c.pluginCatalogService().Remove(ctx, id)
}

// Keep the package extraction helper for legacy app-package safety tests.
func extractPackage(artifact []byte, dest string) error {
	return coreplugins.ExtractPackage(artifact, dest)
}

var errInvalidGameData = coreplugins.ErrInvalidGameData

// pluginGameDataClient scopes diagnostics to the plugin that received the API.
type pluginGameDataClient struct {
	core     *App
	callerID string
}

var _ pluginapi.GameDataAPI = (*pluginGameDataClient)(nil)

func (c *App) gameDataClient(callerID string) pluginapi.GameDataAPI {
	return &pluginGameDataClient{core: c, callerID: callerID}
}

func (c *App) injectGameDataAPI(id, name string, plugin pluginapi.Plugin) {
	consumer, ok := plugin.(pluginapi.GameDataAPIConsumer)
	if !ok {
		return
	}
	pluginValue(c, id, name, func() struct{} {
		consumer.SetGameDataAPI(c.gameDataClient(id))
		return struct{}{}
	})
}

func (api *pluginGameDataClient) AddGameData(ctx context.Context, gameID string, update pluginapi.GameDataUpdate) (pluginapi.GameData, error) {
	data, err := api.core.addGameData(ctx, api.callerID, gameID, update)
	if err != nil {
		return pluginapi.GameData{}, fmt.Errorf("plugin %q AddGameData: %w", api.callerID, err)
	}
	return data, nil
}

func (api *pluginGameDataClient) GetGameData(ctx context.Context, gameID string, namespace ...string) (pluginapi.GameData, error) {
	data, err := api.core.GetGameData(ctx, gameID, namespace...)
	if err != nil {
		return pluginapi.GameData{}, fmt.Errorf("plugin %q GetGameData: %w", api.callerID, err)
	}
	return data, nil
}

func (api *pluginGameDataClient) GetGameLaunch(ctx context.Context, gameID string) (pluginapi.GameLaunch, error) {
	view, err := api.core.GetGameLaunch(ctx, gameID)
	if err != nil {
		return pluginapi.GameLaunch{}, fmt.Errorf("plugin %q GetGameLaunch: %w", api.callerID, err)
	}
	return view, nil
}

func (api *pluginGameDataClient) AddGameLaunch(ctx context.Context, gameID string, update pluginapi.GameLaunchUpdate) (pluginapi.GameLaunch, error) {
	view, err := api.core.AddGameLaunch(ctx, gameID, update)
	if err != nil {
		return pluginapi.GameLaunch{}, fmt.Errorf("plugin %q AddGameLaunch: %w", api.callerID, err)
	}
	return view, nil
}

func (c *App) pluginDataService() coreplugins.Data {
	return coreplugins.Data{Store: c.db, Registry: c.plugins}
}

// GetGameData returns the complete game snapshot, including plugin namespaces.
// Images remain path/URL strings and are not loaded into the response.
func (c *App) GetGameData(ctx context.Context, gameID string, namespace ...string) (pluginapi.GameData, error) {
	return c.pluginDataService().Get(ctx, gameID, namespace...)
}

// AddGameData applies one partial update to the game's standard fields or an
// explicit plugin namespace and returns the complete updated view. The System
// UI and plugin pages use this same persistence path as plugins instead of
// maintaining a separate game-property writer. JSON null resets a field.
func (c *App) AddGameData(ctx context.Context, gameID string, update pluginapi.GameDataUpdate) (pluginapi.GameData, error) {
	return c.pluginDataService().Add(ctx, "", gameID, update, c.updatePluginGameFields)
}

// GetGameDataForDisplay returns persisted data without starting a refresh.
func (c *App) GetGameDataForDisplay(ctx context.Context, gameID string) (pluginapi.GameData, error) {
	return c.GetGameData(ctx, gameID)
}

func (c *App) addGameData(ctx context.Context, callerID, gameID string, update pluginapi.GameDataUpdate) (pluginapi.GameData, error) {
	return c.pluginDataService().Add(ctx, callerID, gameID, update, c.updatePluginGameFields)
}

func (c *App) updatePluginGameFields(ctx context.Context, gameID string, fields map[string]json.RawMessage) error {
	if metadata.IsMissingOnlyUpdate(ctx) {
		game, err := c.db.GetGame(ctx, gameID)
		if err != nil {
			return err
		}
		current, err := coreplugins.EncodeGame(game)
		if err != nil {
			return err
		}
		filtered := make(map[string]json.RawMessage, len(fields))
		choice := metadata.NameChoiceFromContext(ctx)
		allowName := choice != nil && !choice.Chosen &&
			(metadata.FieldPresent(fields["name"]) || metadata.FieldPresent(fields["sorting_name"]))
		for key, value := range fields {
			if key == "name" || key == "sorting_name" {
				if allowName && metadata.FieldPresent(value) {
					filtered[key] = value
				}
				continue
			}
			if metadata.ValuePresent(key, current[key]) {
				continue
			}
			filtered[key] = value
		}
		if len(filtered) > 0 && allowName {
			choice.Chosen = true
		}
		fields = filtered
	}
	if len(fields) == 0 {
		return nil
	}
	return c.db.UpdateGameDataFields(ctx, gameID, fields)
}

type gameDataJob = coreplugins.GameDataJob

func (c *App) pluginExpiryWorker() coreplugins.ExpiryWorker {
	return coreplugins.ExpiryWorker{
		Store: c.db,
		State: coreplugins.QueueState{
			Jobs: c.gameDataJobs, Mu: &c.gameDataQueueMu,
			Queued: &c.queuedGameData, Attempted: &c.gameDataAttempted,
			ScanRunning: &c.expiryScanRunning,
		},
		Callbacks: coreplugins.ExpiryCallbacks{
			Disabled:   func(id string) bool { _, ok := c.pluginDisabled(id); return ok },
			Configured: c.configuredPlugin,
			Refresher:  c.gameDataRefresher,
			Refresh: func(ctx context.Context, refresher pluginapi.GameDataRefresher, gameID string) error {
				return callGameDataRefresher(ctx, refresher, gameID)
			},
		},
	}
}

func (c *App) queueGameDataRefresh(pluginID, gameID string) bool {
	return c.pluginExpiryWorker().Queue(pluginID, gameID)
}

func (c *App) finishGameDataJob(job gameDataJob) {
	c.pluginExpiryWorker().Finish(job)
}

func (c *App) RefreshExpiredPluginGameData(ctx context.Context) error {
	return c.pluginExpiryWorker().Scan(ctx)
}

func (c *App) RunGameDataWorker(ctx context.Context) {
	c.pluginExpiryWorker().Run(ctx)
}

func (c *App) processGameDataJob(ctx context.Context, job gameDataJob) {
	c.pluginExpiryWorker().Process(ctx, job)
}

func (c *App) SetMetadataCredentials(ctx context.Context, id, clientID, key string) error {
	c.metadataMu.Lock()
	defer c.metadataMu.Unlock()
	clientID, key = strings.TrimSpace(clientID), strings.TrimSpace(key)
	plugin, ok := c.plugins.Get(id)
	if !ok || plugin.Manifest().Kind != pluginapi.KindMetadata {
		return fmt.Errorf("unknown metadata provider")
	}
	manifest := plugin.Manifest()
	if key == "" && clientID == "" {
		if err := c.db.DeleteSession(ctx, pluginSessionKey(manifest)); err != nil {
			return err
		}
	} else {
		settings := coreplugins.ValuesFromCredentials(manifest, clientID, key)
		for _, field := range manifest.SettingFields() {
			if field.Required && strings.TrimSpace(settings[field.Key]) == "" {
				return fmt.Errorf("fill in the provider credentials")
			}
		}
		if err := c.storePluginSettings(ctx, manifest, settings); err != nil {
			return err
		}
	}
	// Saving credentials is also an explicit retry after a prior plugin error.
	c.pluginFailures().Clear(id)
	return c.loadPlugins(ctx)
}

type PluginFailure = system.PluginFailure

func (c *App) pluginFailures() coreplugins.Failures {
	return coreplugins.Failures{Registry: c.plugins, State: &c.disabledPlugins}
}

func (c *App) RecordPluginFailure(id, name, message string) {
	c.disablePlugin(id, name, fmt.Errorf("%s", message))
}

func (c *App) disablePlugin(id, name string, cause error) {
	c.pluginFailures().Record(id, name, cause)
}

func (c *App) EnablePlugin(ctx context.Context, id string) error {
	c.metadataMu.Lock()
	defer c.metadataMu.Unlock()
	_, exists := c.plugins.Get(id)
	return c.pluginFailures().Enable(id, exists, func() error { return c.loadPlugins(ctx) })
}

func (c *App) pluginDisabled(id string) (PluginFailure, bool) {
	return c.pluginFailures().Get(id)
}

func (c *App) PluginFailures() []PluginFailure {
	return c.pluginFailures().List()
}

func pluginCall[T any](c *App, id, name string, call func() (T, error)) (result T, err error) {
	return coreplugins.Call(c.pluginFailures(), id, name, call)
}

func pluginValue[T any](c *App, id, name string, call func() T) (result T) {
	return coreplugins.Value(c.pluginFailures(), id, name, call)
}

// loadPlugins applies saved settings, injects Core APIs, and swaps the active
// plugin snapshot only after every plugin has initialized successfully.
func (c *App) loadPlugins(ctx context.Context) error {
	state, err := (coreplugins.Runtime{
		Registry: c.plugins,
		Callbacks: coreplugins.RuntimeCallbacks{
			Disabled:     func(id string) bool { _, disabled := c.pluginDisabled(id); return disabled },
			LoadSettings: c.loadPluginSettings,
			WithSettings: func(id, name string, plugin pluginapi.ConfigurablePlugin, settings map[string]string) pluginapi.Plugin {
				return pluginValue(c, id, name, func() pluginapi.Plugin { return plugin.WithSettings(settings) })
			},
			IsConfigured: func(id, name string, plugin pluginapi.ConfigurablePlugin) bool {
				return pluginValue(c, id, name, plugin.Configured)
			},
			InjectGameData: c.injectGameDataAPI,
			InjectArtwork:  c.injectArtworkAPI,
		},
	}).Load(ctx)
	if err != nil {
		return err
	}
	c.gameDataRefreshers = state.Refreshers
	c.artworkActions = state.ArtworkActions
	c.configured = state.Configured
	return nil
}

// gameDataRefresher returns one active provider. The expiry worker may run
// concurrently with plugin settings reloads.
func (c *App) gameDataRefresher(namespace string) (pluginapi.GameDataRefresher, bool) {
	c.metadataMu.Lock()
	defer c.metadataMu.Unlock()
	refresher, ok := c.gameDataRefreshers[namespace]
	return refresher, ok
}
