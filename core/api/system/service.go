// Package system defines the typed service contract consumed by the native UI.
// Wails is only a transport adapter; the UI depends on this boundary rather
// than on app.App's composition details.
package system

import (
	"context"

	"github.com/playnux/core/game"
	"github.com/playnux/core/plugins/api"
	"github.com/playnux/core/runner/launcher"
	"github.com/playnux/core/runner/wine"
)

// API contains the use cases exposed to the System UI, including the small
// lifecycle hooks the Wails host needs to bridge picker requests and workers.
type API interface {
	Close() error
	SetPickOneHandler(PickOneHandler)
	RunGameDataWorker(context.Context)

	RecordGameSession(context.Context, string, uint64, bool) error
	ListGames(context.Context, string) ([]*game.Game, error)
	SearchGames(context.Context, string) ([]*game.Game, error)
	GetGame(context.Context, string) (*game.Game, error)
	GetGameDataForDisplay(context.Context, string) (pluginapi.GameData, error)
	Stores(context.Context) []StoreInfo
	SyncStore(context.Context, string) ([]*game.Game, error)
	EnrichGame(context.Context, string) (*game.Game, error)
	MetadataConfigured() bool
	ImportInstalled(context.Context, string) ([]*game.Game, error)
	ConnectAccount(context.Context, string, string) ([]*game.Game, error)
	DetectAccountID(context.Context, string) (string, error)
	ListGameCandidates(context.Context) ([]LocalApp, error)
	AddGame(context.Context, AddGameRequest) ([]*game.Game, error)
	ClearLibrary(context.Context) error

	UISettings(context.Context) (UISettings, error)
	SaveUISettings(context.Context, UISettings) error
	ThemePreferences(context.Context, string) (map[string]any, error)
	SaveThemePreferences(context.Context, string, map[string]any) error
	SetLanguage(context.Context, string) error
	OnboardingCompleted(context.Context) (bool, error)
	CompleteOnboarding(context.Context) error
	LibrarySettings(context.Context) (LibrarySettings, error)
	SaveLibrarySettings(context.Context, LibrarySettings) error
	CopyGameArtwork(context.Context, string, string) (*game.Game, error)
	LocalFolders() []string
	RomFolders() []string
	AddLocalFolder(context.Context, string) ([]*game.Game, error)
	RemoveLocalFolder(context.Context, string) ([]*game.Game, error)
	AddRomFolder(context.Context, string) ([]*game.Game, error)
	RemoveRomFolder(context.Context, string) ([]*game.Game, error)
	Emulators(context.Context) []EmulatorDefinition
	EmulationFolderProfiles() map[string]string
	SaveEmulator(context.Context, CustomEmulator) error
	RemoveEmulator(context.Context, string) error
	AddEmulationFolder(context.Context, string, string) ([]*game.Game, error)
	Login(context.Context, string) ([]*game.Game, error)
	LaunchGame(context.Context, *game.Game) error
	InstallGame(context.Context, string) error
	UninstallGame(context.Context, string) error

	Themes(context.Context) ([]Theme, error)
	Plugins() []pluginapi.Manifest
	PluginCatalog(context.Context) (PluginCatalog, error)
	InstallPlugin(context.Context, string) error
	InstallPluginPackage(context.Context, string) error
	RemovePlugin(context.Context, string) error
	PluginSettings(context.Context, string) (PluginSettings, error)
	SavePluginSettings(context.Context, string, map[string]string) error
	ClearPluginSettings(context.Context, string) error
	MetadataSettings(context.Context) (MetadataSettings, error)
	SaveMetadataPolicy(context.Context, MetadataPolicy) error
	SetMetadataCredentials(context.Context, string, string, string) error
	SaveGameArtwork(context.Context, string, string, string) error
	ConfigureAccount(context.Context, string, string, string, bool) error
	ImportGameArtwork(context.Context, string, string, string) error
	LaunchOptions(context.Context, *game.Game) (launcher.Options, error)
	SaveLaunchOptions(context.Context, string, string, []string, string, string) error
	CompatibilityRunners(context.Context) []wine.Runner
	WindowsExecutable(context.Context, string) (string, error)
	SaveGameDetails(context.Context, string, GameEdit) (*game.Game, error)
	SetGameFavorite(context.Context, string, bool) (*game.Game, error)
	SetGameHidden(context.Context, string, bool) (*game.Game, error)
	HiddenGames(context.Context) ([]*game.Game, error)
	EnrichGameUsingPolicy(context.Context, string, MetadataPolicy) (*game.Game, error)
	PickPluginArtwork(context.Context, string, string, string, string) error
	TrailerSources(context.Context, string, bool) ([]string, error)
	GameRuntime(context.Context, string) (GameRuntime, error)
	SearchSteamApps(context.Context, string) ([]SteamAppCandidate, error)
	GamePluginProperties(context.Context, string) ([]GamePluginProperty, error)
	PluginFailures() []PluginFailure
	EnablePlugin(context.Context, string) error
	SetGamePluginProperty(context.Context, string, string, string, any) error
}
