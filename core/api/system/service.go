// Package system defines the typed service contract consumed by the native UI.
// Wails is only a transport adapter; the UI depends on this boundary rather
// than on app.App's composition details.
package system

import (
	"context"
	"encoding/json"

	"github.com/playnux/core/game"
	"github.com/playnux/core/plugins/api"
)

// Runtime contains the lifecycle and background-queue hooks the desktop host
// needs to compose the Core. It is kept separate from the screen-facing API so
// these hooks never become Wails bindings.
type Runtime interface {
	Close() error
	SetPickOneHandler(PickOneHandler)
	SetImageSearchHandler(ImageSearchHandler)
	RunGameDataWorker(context.Context)
	QueueGameCompatibilityRefresh(context.Context, string)
}

// API contains the use cases exposed to the System UI.
type API interface {
	GetGames(context.Context, game.GameQuery) (game.GamePage, error)
	GetGameData(context.Context, string, ...string) (pluginapi.GameData, error)
	AddGameData(context.Context, string, pluginapi.GameDataUpdate) (pluginapi.GameData, error)
	GetGameLaunch(context.Context, string) (pluginapi.GameLaunch, error)
	AddGameLaunch(context.Context, string, pluginapi.GameLaunchUpdate) (pluginapi.GameLaunch, error)
	GetPlugins(context.Context, string) ([]PluginInfo, error)
	SyncStore(context.Context, string) ([]*game.Game, error)
	SyncGameMetadata(context.Context, string, MetadataPolicy) (*game.Game, error)
	GetMetadataStatus(context.Context) (MetadataStatus, error)
	AddGame(context.Context, AddGameRequest) ([]*game.Game, error)
	ClearLibrary(context.Context) error

	GetPreferences(context.Context, string) (Preferences, error)
	AddPreferences(context.Context, PreferencesPatch) (Preferences, error)
	DownloadArtwork(context.Context, string) (string, error)
	OptimizedArtwork(string, int, string) (string, error)
	LaunchGame(context.Context, string) error
	InstallGame(context.Context, string) error
	UninstallGame(context.Context, string) error

	GetPluginCatalog(context.Context) (PluginCatalog, error)
	GetPluginReadme(context.Context, string) (PluginReadme, error)
	GetPluginStatus(context.Context, string) (PluginStatus, error)
	SetPluginEnabled(context.Context, string, bool) error
	InstallPlugin(context.Context, PluginInstallRequest) error
	RemovePlugin(context.Context, string) error
	GetNotifications(context.Context) ([]Notification, error)
	GetPluginSettings(context.Context, string) (PluginSettings, error)
	AddPluginSettings(context.Context, string, PluginSettingsUpdate) error
	Run(context.Context, string, json.RawMessage) (json.RawMessage, error)
	GetTrailerSources(context.Context, string, bool) ([]string, error)
}
