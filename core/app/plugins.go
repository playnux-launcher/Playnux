package app

import (
	"context"
	"encoding/json"
	"fmt"
	"github.com/playnux/core/api/system"
	"github.com/playnux/core/metadata"
	coreplugins "github.com/playnux/core/plugins"
	"github.com/playnux/core/plugins/api"
	"net/http"
	"strings"
	"time"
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
	c.metadataMu.Lock()
	defer c.metadataMu.Unlock()
	return c.pluginSettingsService().Save(ctx, id, values,
		func() { c.pluginFailures().Clear(id) },
		func() error { return c.loadPlugins(ctx) },
	)
}

func (c *App) ClearPluginSettings(ctx context.Context, id string) error {
	c.metadataMu.Lock()
	defer c.metadataMu.Unlock()
	return c.pluginSettingsService().Clear(ctx, id, func() error { return c.loadPlugins(ctx) })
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
	return coreplugins.CatalogService{Data: c.db, HTTP: c.catalogClient, ThemeDir: ThemesDir}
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
			Description: item.Description, Author: item.Author, Repository: item.Repository, Homepage: item.Homepage,
			Icon: item.Icon, Updated: item.Updated, Version: item.Version, Installed: item.Installed,
			InstalledVersion: item.InstalledVersion, UpdateAvailable: item.UpdateAvailable,
			ReviewStatus: item.ReviewStatus, ReviewVersion: item.ReviewVersion})
	}
	return result, nil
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

// httpClient remains available to the artwork picker; catalog traffic itself is
// managed by core/plugins.CatalogService with separate request/download limits.
func (c *App) httpClient() *http.Client {
	if c.catalogClient != nil {
		return c.catalogClient
	}
	return &http.Client{Timeout: 2 * time.Minute}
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

func (api *pluginGameDataClient) AddGameData(ctx context.Context, gameID string, update pluginapi.GameDataUpdate) error {
	if err := api.core.addGameData(ctx, api.callerID, gameID, update); err != nil {
		return fmt.Errorf("plugin %q AddGameData: %w", api.callerID, err)
	}
	return nil
}

func (api *pluginGameDataClient) GetGameData(ctx context.Context, gameID string, namespace ...string) (pluginapi.GameData, error) {
	data, err := api.core.GetGameData(ctx, gameID, namespace...)
	if err != nil {
		return pluginapi.GameData{}, fmt.Errorf("plugin %q GetGameData: %w", api.callerID, err)
	}
	return data, nil
}

func (c *App) pluginDataService() coreplugins.Data {
	return coreplugins.Data{Store: c.db, Registry: c.plugins}
}

// GetGameData returns the complete game snapshot, including plugin namespaces.
// Images remain path/URL strings and are not loaded into the response.
func (c *App) GetGameData(ctx context.Context, gameID string, namespace ...string) (pluginapi.GameData, error) {
	return c.pluginDataService().Get(ctx, gameID, namespace...)
}

// GetGameDataForDisplay returns persisted data without starting a refresh.
func (c *App) GetGameDataForDisplay(ctx context.Context, gameID string) (pluginapi.GameData, error) {
	return c.GetGameData(ctx, gameID)
}

func (c *App) addGameData(ctx context.Context, callerID, gameID string, update pluginapi.GameDataUpdate) error {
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
		for _, field := range manifest.Settings {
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

type SteamAppCandidate = system.SteamAppCandidate

type GamePluginProperty = system.GamePluginProperty

func (c *App) pluginPropertiesService() coreplugins.Properties {
	return coreplugins.Properties{
		Store: c.db, Registry: c.plugins, HTTP: c.httpClient(),
		Disabled: func(id string) bool { _, disabled := c.pluginDisabled(id); return disabled },
	}
}

func (c *App) GamePluginProperties(ctx context.Context, gameID string) ([]GamePluginProperty, error) {
	items, err := c.pluginPropertiesService().List(ctx, gameID)
	if err != nil {
		return nil, err
	}
	result := make([]GamePluginProperty, 0, len(items))
	for _, item := range items {
		result = append(result, GamePluginProperty{PluginID: item.PluginID, PluginName: item.PluginName, Key: item.Key, Label: item.Label, Type: item.Type, Tab: item.Tab, Description: item.Description, Value: item.Value})
	}
	return result, nil
}

func (c *App) SetGamePluginProperty(ctx context.Context, gameID, pluginID, key string, value any) error {
	return c.pluginPropertiesService().Set(ctx, gameID, pluginID, key, value)
}

func (c *App) SearchSteamApps(ctx context.Context, query string) ([]SteamAppCandidate, error) {
	items, err := c.pluginPropertiesService().SearchSteamApps(ctx, query)
	if err != nil {
		return nil, err
	}
	result := make([]SteamAppCandidate, 0, len(items))
	for _, item := range items {
		result = append(result, SteamAppCandidate{AppID: item.AppID, Name: item.Name, Image: item.Image})
	}
	return result, nil
}
