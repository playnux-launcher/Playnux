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
type PluginSettingsUpdate = system.PluginSettingsUpdate
type PluginInfo = system.PluginInfo
type PluginStatus = system.PluginStatus
type PluginInstallRequest = system.PluginInstallRequest
type Notification = system.Notification

func (c *App) pluginSettingsService() coreplugins.Settings {
	return coreplugins.Settings{Registry: c.plugins, Store: c.db}
}

// Plugins lists registered manifests for the UI and theme API.
func (c *App) Plugins() []pluginapi.Manifest { return c.plugins.Manifests() }

func (c *App) GetPluginSettings(ctx context.Context, id string) (PluginSettings, error) {
	c.metadataMu.Lock()
	configured := c.configured[id]
	c.metadataMu.Unlock()
	result, err := c.pluginSettingsService().Read(ctx, id, configured)
	if err != nil {
		return PluginSettings{}, err
	}
	return PluginSettings{Plugin: result.Plugin, Values: result.Values, Saved: result.Saved, Configured: result.Configured}, nil
}

// AddPluginSettings merges values and explicitly removes the listed keys,
// then reloads plugins (and resynchronizes stores) like a fresh configuration.
func (c *App) AddPluginSettings(ctx context.Context, id string, update PluginSettingsUpdate) error {
	registered, ok := c.plugins.Get(id)
	if !ok {
		return fmt.Errorf("unknown plugin")
	}
	storePlugin := registered.Manifest().Kind == pluginapi.KindStore
	c.metadataMu.Lock()
	err := c.pluginSettingsService().Add(ctx, id, update.Values, update.Remove,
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

// Run is the single namespaced dispatcher for plugin actions. The
// action ID must be "<pluginID>.<action>", declared in that plugin's manifest.
// Plugin/search actions call the plugin ActionHandler; login and detect_account
// call the Core-owned generic account operations. args and the result are
// structured JSON.
func (c *App) Run(ctx context.Context, actionID string, args json.RawMessage) (json.RawMessage, error) {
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
	if !declared {
		return nil, fmt.Errorf("unknown plugin action %q for plugin %q", actionID, pluginID)
	}
	if len(args) == 0 {
		args = json.RawMessage(`{}`)
	}
	if !json.Valid(args) {
		return nil, fmt.Errorf("plugin action %q received invalid JSON arguments", actionID)
	}
	switch actionType {
	case "login":
		games, err := c.Login(ctx, pluginID)
		if err != nil {
			return nil, err
		}
		return json.Marshal(map[string]any{"connected": true, "games": len(games)})
	case "detect_account":
		accountID, err := c.DetectAccountID(ctx, pluginID)
		if err != nil {
			return nil, err
		}
		return json.Marshal(map[string]string{"account_id": accountID})
	case "import_installed":
		games, err := c.ImportInstalled(ctx, pluginID)
		if err != nil {
			return nil, err
		}
		return json.Marshal(map[string]any{"connected": true, "games": len(games)})
	case "connect_account":
		var input struct {
			AccountID string `json:"account_id"`
		}
		if err := json.Unmarshal(args, &input); err != nil {
			return nil, fmt.Errorf("plugin action %q: invalid arguments: %w", actionID, err)
		}
		games, err := c.ConnectAccount(ctx, pluginID, input.AccountID)
		if err != nil {
			return nil, err
		}
		return json.Marshal(map[string]any{"connected": true, "games": len(games)})
	case "configure_account":
		var input struct {
			AccountID string `json:"account_id"`
			APIKey    string `json:"api_key"`
			ClearKey  bool   `json:"clear_key"`
		}
		if err := json.Unmarshal(args, &input); err != nil {
			return nil, fmt.Errorf("plugin action %q: invalid arguments: %w", actionID, err)
		}
		if err := c.ConfigureAccount(ctx, pluginID, input.AccountID, input.APIKey, input.ClearKey); err != nil {
			return nil, err
		}
		return json.Marshal(map[string]any{"configured": true})
	case "metadata_credentials":
		var input struct {
			ClientID string `json:"client_id"`
			APIKey   string `json:"api_key"`
		}
		if err := json.Unmarshal(args, &input); err != nil {
			return nil, fmt.Errorf("plugin action %q: invalid arguments: %w", actionID, err)
		}
		if err := c.SetMetadataCredentials(ctx, pluginID, input.ClientID, input.APIKey); err != nil {
			return nil, err
		}
		return json.Marshal(map[string]any{"configured": true})
	case "pick_artwork":
		var input struct {
			GameID string `json:"game_id"`
			Field  string `json:"field"`
			Query  string `json:"query"`
		}
		if err := json.Unmarshal(args, &input); err != nil {
			return nil, fmt.Errorf("plugin action %q: invalid arguments: %w", actionID, err)
		}
		if err := c.PickPluginArtwork(ctx, pluginID, input.GameID, input.Field, input.Query); err != nil {
			return nil, err
		}
		return json.Marshal(map[string]any{"status": "applied"})
	case "search_images":
		var input struct {
			Query       string `json:"query"`
			Transparent bool   `json:"transparent"`
		}
		if err := json.Unmarshal(args, &input); err != nil {
			return nil, fmt.Errorf("plugin action %q: invalid arguments: %w", actionID, err)
		}
		images, err := c.searchImages(ctx, input.Query, input.Transparent)
		if err != nil {
			return nil, err
		}
		return json.Marshal(images)
	case "plugin", "search":
	default:
		return nil, fmt.Errorf("unknown plugin action %q for plugin %q", actionID, pluginID)
	}
	provider, ok := registered.(pluginapi.ActionHandler)
	if !ok {
		return nil, fmt.Errorf("plugin %q does not implement actions", pluginID)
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
	for _, action := range manifest.Actions {
		if action.ID == actionID {
			return action.Type, true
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
	return coreplugins.CatalogService{Data: c.db, HTTP: c.catalogClient, ThemeDir: ThemesDir, Keys: c.catalogSigningKeys, IsBuiltin: c.isBuiltinPlugin}
}

// isBuiltinPlugin uses the composition-root classification established while
// the Core is created. Providers included alongside the external-plugin list
// are built into the host; external plugins cannot claim built-in status by
// implementing one of the same capability interfaces.
func (c *App) isBuiltinPlugin(id string) bool {
	_, ok := c.builtinPlugins[id]
	return ok
}

// PluginCatalog exposes the merged registry/install state to the UI.
func (c *App) GetPluginCatalog(ctx context.Context) (PluginCatalog, error) {
	catalog, err := c.pluginCatalogService().List(ctx)
	if err != nil {
		return PluginCatalog{}, err
	}
	result := PluginCatalog{Warning: catalog.Warning, Items: make([]CatalogItem, 0, len(catalog.Items))}
	for _, item := range catalog.Items {
		result.Items = append(result.Items, CatalogItem{ID: item.ID, Name: item.Name, Category: item.Category,
			Description: item.Description, ReadmeURL: item.ReadmeURL, Author: item.Author, Repository: item.Repository, Homepage: item.Homepage,
			Icon: item.Icon, Updated: item.Updated, Version: item.Version, Installed: item.Installed,
			InstalledVersion: item.InstalledVersion, InstalledAPIVersion: item.InstalledAPIVersion,
			InstalledAPIMinorVersion: item.InstalledAPIMinorVersion,
			Incompatible:             item.Incompatible, UpdateAvailable: item.UpdateAvailable,
			ReviewStatus: item.ReviewStatus, ReviewVersion: item.ReviewVersion})
	}
	c.catalogWarningMu.Lock()
	c.catalogWarning = result.Warning
	c.catalogWarningMu.Unlock()
	return result, nil
}

func (c *App) GetPluginReadme(ctx context.Context, id string) (system.PluginReadme, error) {
	readme, err := c.pluginCatalogService().Readme(ctx, id)
	return system.PluginReadme{Markdown: readme.Markdown, BaseURL: readme.BaseURL}, err
}

// InstallPlugin installs from an explicit origin: a verified catalog entry or
// a local .zip package.
func (c *App) InstallPlugin(ctx context.Context, request system.PluginInstallRequest) error {
	switch strings.TrimSpace(request.Origin) {
	case system.PluginOriginCatalog:
		id := strings.TrimSpace(request.ID)
		if id == "" {
			return fmt.Errorf("plugin id is required for catalog install")
		}
		if err := c.pluginCatalogService().Install(ctx, id); err != nil {
			return err
		}
		// A fresh package replaces the old install and clears the stale failure
		// from the previous version. The new .so loads on the next launch.
		c.pluginFailures().Clear(id)
		return nil
	case system.PluginOriginPackage:
		source := strings.TrimSpace(request.Path)
		if source == "" {
			return fmt.Errorf("plugin package path is required")
		}
		return c.pluginCatalogService().InstallPackage(source)
	default:
		return fmt.Errorf("unknown plugin install origin %q", request.Origin)
	}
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
	if consumer, ok := plugin.(pluginapi.PluginDataAPIConsumer); ok {
		pluginValue(c, id, name, func() struct{} {
			consumer.SetPluginDataAPI(c.pluginDataClient(id))
			return struct{}{}
		})
	}
	if consumer, ok := plugin.(pluginapi.GameLibraryAPIConsumer); ok {
		if registered, exists := c.providers[id]; exists && registered != nil {
			pluginValue(c, id, name, func() struct{} {
				consumer.SetGameLibraryAPI(c.gameLibraryClient(id))
				return struct{}{}
			})
		}
	}
	if consumer, ok := plugin.(pluginapi.GameDataAPIConsumer); ok {
		pluginValue(c, id, name, func() struct{} {
			consumer.SetGameDataAPI(c.gameDataClient(id))
			return struct{}{}
		})
	}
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
	return c.pluginDataService().Add(ctx, "", gameID, update, c.updateSystemGameFields)
}

func (c *App) addGameData(ctx context.Context, callerID, gameID string, update pluginapi.GameDataUpdate) (pluginapi.GameData, error) {
	return c.pluginDataService().Add(ctx, callerID, gameID, update, c.updatePluginGameFields)
}

func (c *App) updateSystemGameFields(ctx context.Context, gameID string, fields map[string]json.RawMessage) error {
	normalized, err := normalizeGameDataFields(fields)
	if err != nil {
		return err
	}
	return c.db.UpdateGameDataFields(ctx, gameID, normalized)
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

func (c *App) pluginDisabled(id string) (PluginFailure, bool) {
	return c.pluginFailures().Get(id)
}

func (c *App) PluginFailures() []PluginFailure {
	return c.pluginFailures().List()
}

// SetPluginEnabled enables (clearing a failure and reloading) or explicitly
// disables one plugin without removing it from disk.
func (c *App) SetPluginEnabled(ctx context.Context, id string, enabled bool) error {
	c.metadataMu.Lock()
	defer c.metadataMu.Unlock()
	if c.isBuiltinPlugin(id) {
		return fmt.Errorf("plugin %q is built into Playnux and cannot be disabled or re-enabled", id)
	}
	if !enabled {
		registered, ok := c.plugins.Get(id)
		if !ok {
			return fmt.Errorf("unknown plugin")
		}
		c.pluginFailures().Record(id, registered.Manifest().Name, fmt.Errorf("disabled by user"))
		return nil
	}
	_, exists := c.plugins.Get(id)
	return c.pluginFailures().Enable(id, exists, func() error { return c.loadPlugins(ctx) })
}

// GetPluginStatus reports one plugin's installed, loaded, enabled and failure
// state without exposing secrets.
func (c *App) GetPluginStatus(_ context.Context, id string) (PluginStatus, error) {
	if !coreplugins.ValidID(id) {
		return PluginStatus{}, fmt.Errorf("invalid plugin id: %q", id)
	}
	status := PluginStatus{ID: id, Enabled: true}
	if _, loaded := c.plugins.Get(id); loaded {
		status.Loaded = true
		status.Installed = true
	}
	if c.pluginCatalogService().Installed(id) {
		status.Installed = true
	}
	if failure, disabled := c.pluginDisabled(id); disabled {
		status.Enabled = false
		copyFailure := failure
		status.Failure = &copyFailure
	}
	c.metadataMu.Lock()
	status.Configured = c.configured[id]
	c.metadataMu.Unlock()
	if !status.Loaded && !status.Installed && status.Failure == nil {
		return PluginStatus{}, fmt.Errorf("unknown plugin %q", id)
	}
	return status, nil
}

// GetNotifications consolidates plugin failures and the latest catalog warning.
func (c *App) GetNotifications(_ context.Context) ([]Notification, error) {
	failures := c.pluginFailures().List()
	result := make([]Notification, 0, len(failures)+1)
	for _, failure := range failures {
		result = append(result, Notification{
			ID: "plugin:" + failure.PluginID, Kind: "plugin_failure",
			PluginID: failure.PluginID, Name: failure.Name,
			Message: failure.Message, CanEnable: failure.CanEnable,
		})
	}
	c.catalogWarningMu.Lock()
	warning := c.catalogWarning
	c.catalogWarningMu.Unlock()
	if warning != "" {
		result = append(result, Notification{ID: "catalog", Kind: "catalog", Name: "Catalog", Message: warning})
	}
	return result, nil
}

// GetPlugins returns loaded plugins, source details and themes. An empty kind
// lists everything; a known kind filters the result.
func (c *App) GetPlugins(ctx context.Context, kind string) ([]PluginInfo, error) {
	kind = strings.TrimSpace(kind)
	if kind != "" && !pluginapi.Kind(kind).Valid() {
		return nil, fmt.Errorf("unknown plugin kind %q", kind)
	}
	result := []PluginInfo{}
	if kind != string(pluginapi.KindTheme) {
		stores := c.storeInfos(ctx)
		storeByID := make(map[string]StoreInfo, len(stores))
		for _, store := range stores {
			storeByID[store.ID] = store
		}
		c.metadataMu.Lock()
		configured := make(map[string]bool, len(c.configured))
		for id, value := range c.configured {
			configured[id] = value
		}
		c.metadataMu.Unlock()
		for _, manifest := range c.plugins.Manifests() {
			if kind != "" && string(manifest.Kind) != kind {
				continue
			}
			_, disabled := c.pluginDisabled(manifest.ID)
			info := PluginInfo{Manifest: manifest, Installed: true, Loaded: true,
				Builtin: c.isBuiltinPlugin(manifest.ID),
				Enabled: !disabled, Configured: configured[manifest.ID]}
			if manifest.Kind == pluginapi.KindStore {
				if store, ok := storeByID[manifest.ID]; ok {
					copyStore := store
					info.Store = &copyStore
				}
			}
			result = append(result, info)
		}
	}
	if kind == "" || kind == string(pluginapi.KindTheme) {
		themes, err := c.Themes(ctx)
		if err != nil {
			return nil, err
		}
		for _, theme := range themes {
			item := theme
			result = append(result, PluginInfo{
				Manifest: pluginapi.Manifest{
					APIVersion: pluginapi.SupportedAPIVersion,
					ID:         theme.ID, Name: theme.Name, Version: theme.Version,
					Description: theme.Description, Kind: pluginapi.KindTheme,
				},
				Installed: !theme.Builtin, Loaded: !theme.Builtin,
				Enabled: true, Configured: true, Builtin: theme.Builtin, Theme: &item,
			})
		}
	}
	return result, nil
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
			OnLoadError: func(id, name string, err error) {
				c.disablePlugin(id, name, err)
			},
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
