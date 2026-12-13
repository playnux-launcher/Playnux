package store

import (
	"context"
	"path/filepath"
	"time"

	emutypes "github.com/playnux/core/emulation/types"
	gamemodel "github.com/playnux/core/game"
)

// StoreAuth represents the credentials and tokens used to query the store's
// digital account.
type StoreAuth struct {
	AccountID    string    `json:"account_id"`
	AccessToken  string    `json:"access_token"`
	RefreshToken string    `json:"refresh_token"`
	ExpiresAt    time.Time `json:"expires_at"`
	Cookies      string    `json:"cookies"`
	APIKey       string    `json:"api_key"`
}

// StoreProvider is the interface each store implements to sync the complete
// digital library (purchased games that are cloud-only plus installed games).
type StoreProvider interface {
	// ID identifies the provider (e.g. "steam", "gog", "epic")
	ID() string

	// Name is the human-readable store name (for example "Steam", "GOG Galaxy", "Epic Games Store")
	Name() string

	// Authenticate runs the login flow or validates the token
	Authenticate(ctx context.Context, auth StoreAuth) error

	// IsAuthenticated reports whether the digital session is active
	IsAuthenticated() bool

	// FetchLibrary fetches ALL games owned by the digital account (installed or not)
	FetchLibrary(ctx context.Context) ([]*gamemodel.Game, error)

	// LaunchCommand returns the OS command or URI that starts the game
	LaunchCommand(game *gamemodel.Game) (string, []string, error)

	// InstallCommand returns the action that installs the game
	InstallCommand(game *gamemodel.Game) (string, []string, error)

	// UninstallCommand returns the action that uninstalls the game
	UninstallCommand(game *gamemodel.Game) (string, []string, error)
}

// WebLoginSpec describes a store's web login flow. The Wails bridge uses this
// data to open the window, know when the successful redirect finished, and which
// cookies must be captured.
type WebLoginSpec struct {
	URL               string
	CookieNames       []string
	TokenCookies      []string
	RedirectURLPrefix string
	UnavailableReason string
}

// WebAuthenticator is implemented by stores whose login happens in a WebView.
type WebAuthenticator interface {
	WebLogin() WebLoginSpec
}

// CodeExchangeSpec describes how to exchange the redirect's authorization code
// for tokens. The plugin only declares the endpoint and format; the Core sends
// the request so the refresh token never has to exist inside the plugin.
type CodeExchangeSpec struct {
	URL             string
	HTTPMethod      string
	ClientID        string
	ClientSecret    string
	BasicAuth       bool
	ClientIDInBody  bool
	RedirectURI     string
	ExtraParameters map[string]string
}

// CodeExchanger is implemented by stores that return an authorization code on
// the redirect (Epic, GOG, and Xbox). The Core performs the declared exchange.
type CodeExchanger interface {
	CodeExchangeSpec() CodeExchangeSpec
}

// CookieAuthenticator is implemented by stores whose digital session is proven
// by cookies (Steam).
type CookieAuthenticator interface {
	AuthFromCookies(cookies map[string]string) (StoreAuth, error)
}

// AuthSnapshotter exposes the current credential state, including tokens
// refreshed during sync, so the Core can persist them.
type AuthSnapshotter interface {
	AuthSnapshot() StoreAuth
}

// TokenRefreshSpec describes how to renew an OAuth access token without the
// refresh token leaving the Core. The plugin only declares the endpoint and
// format; the request and persistence stay in the Core.
type TokenRefreshSpec struct {
	URL             string
	HTTPMethod      string
	ClientID        string
	ClientSecret    string
	BasicAuth       bool
	ClientIDInBody  bool
	ExtraParameters map[string]string
}

// TokenRefresher is implemented by OAuth stores that accept declarative
// refresh. Without this interface the Core keeps the legacy flow.
type TokenRefresher interface {
	TokenRefreshSpec() TokenRefreshSpec
}

// ProcessInfo is the neutral reading of a system process handed to the plugin.
// The Core still owns /proc; the plugin only applies its store's rule.
type ProcessInfo struct {
	PID     int
	Cmdline []string
	Env     map[string]string
	Cwd     string
}

// ProcessMatcher is implemented by stores that recognize their games by
// environment variables or their own arguments (for example, SteamAppId).
type ProcessMatcher interface {
	MatchesProcess(game *gamemodel.Game, process ProcessInfo) bool
}

// ProcessRunnerNamer lets the store explain which Proton/Wine shows up in the
// game processes. Without it the Core uses the executable name.
type ProcessRunnerNamer interface {
	ProcessRunner(process ProcessInfo) string
}

// RuntimeReport is a game's runner state, calculated by the plugin that knows
// the store. Empty fields are left for the Core to fill in.
type RuntimeReport struct {
	Configured string
	Automatic  string
	LastUsed   string
}

// RuntimeReporter lets the store explain which runner will start the game
// without the Core knowing the client's internal files.
type RuntimeReporter interface {
	Runtime(game *gamemodel.Game) RuntimeReport
}

// FullLibraryProvider marks stores whose sync represents the account's entire
// library. The Core uses it to hide leftovers from earlier syncs without
// knowing the store ID.
type FullLibraryProvider interface {
	SyncIsAuthoritative() bool
}

// FolderScope describes how games from a folder are identified.
type FolderScope struct {
	Source       string
	GameIDPrefix string
}

// FolderSourceProvider lets the Core remove a folder's cards without guessing
// ID prefixes per store.
type FolderSourceProvider interface {
	FolderScope(folder string) FolderScope
}

// UnifiableProvider reports whether the source's games can be grouped with
// games from other stores in unified library mode.
type UnifiableProvider interface {
	Unifiable() bool
}

// LocalLaunchProvider reports whether the game accepts its own launch options
// (working directory, arguments, Proton/Wine).
type LocalLaunchProvider interface {
	AllowsLocalLaunch() bool
}

// CompatibilityProvider reports whether the game accepts a custom Proton/Wine
// runner command. Emulation, for example, returns the command ready to run.
type CompatibilityProvider interface {
	SupportsCompatibility() bool
}

// LocalProvider marks sources that need no account or session (.desktop games,
// Flatpak, DRM-free folders, and ROMs). They appear connected and sync only by
// reading the disk.
type LocalProvider interface {
	IsLocal() bool
}

// LocalLibrary is the capability of local sources that manage folders and the
// desktop application selection. The Core uses this interface without knowing
// the provider.
type LocalLibrary interface {
	Folders() []string
	SetFolders([]string)
	Candidates() []*gamemodel.Game
	Selection() []string
	SetSelection([]string)
}

// EmulationLibrary is the emulation provider capability. Catalog types live in
// models so the Core does not depend on a builtin.
type EmulationLibrary interface {
	Folders() []string
	SetFolders([]string)
	FolderProfiles() map[string]string
	SetFolderProfiles(map[string]string)
	Catalog() []emutypes.EmulatorDefinition
	SetCustom([]emutypes.EmulatorDefinition)
	IsBuiltIn(id string) bool
	Normalize(emutypes.EmulatorDefinition) (emutypes.EmulatorDefinition, error)
	FindEmulatorProfile(profileID string) (emutypes.EmulatorProfile, bool)
}

// InstalledImporter is implemented by stores that can import only the locally
// installed games (Steam/ACF, Heroic/Legendary) without a web login.
type InstalledImporter interface {
	FetchInstalled(ctx context.Context) ([]*gamemodel.Game, error)
}

// AccountIDAuthenticator allows connecting an account by its public ID alone
// (SteamID64), without a password or token.
type AccountIDAuthenticator interface {
	AuthenticateAccountID(ctx context.Context, accountID string) error
}

// ApplicationID names an external client without exposing machine-specific paths.
type ApplicationID string

// ApplicationSpec declares an external client the plugin needs to launch or
// manage its games. The Core only resolves the command on the system.
type ApplicationSpec struct {
	ID       ApplicationID
	Name     string
	Binaries []string
	Flatpak  string
	Scheme   string
}

// ApplicationCommand is the Core capability supplied to built-in providers.
type ApplicationCommand func(id ApplicationID, arguments ...string) (command string, args []string, found bool)

type ApplicationProvider interface {
	ApplicationRequirements() []ApplicationSpec
	SetApplicationCommand(ApplicationCommand)
}

// LibraryClassifier identifies auxiliary library entries that are not games
// (imported tools, store extras, unresolved imports).
type LibraryClassifier interface {
	IsLibraryExtra(game *gamemodel.Game) bool
}

// UnresolvedImportChecker marks imports that do not point to a real game yet
// and therefore must not appear in the library.
type UnresolvedImportChecker interface {
	IsUnresolvedImport(game *gamemodel.Game) bool
}

// LocalAccountDetector reads the public ID of the account already signed in to
// the official client installed on the computer.
type LocalAccountDetector interface {
	DetectLocalAccountID() (string, error)
}

// AccountIDValidator validates the identifier's format before saving it.
type AccountIDValidator interface {
	ValidateAccountID(accountID string) error
}

// RuntimeLocations exposes folders where the client stores libraries and
// configuration, used to discover an installed game's runner.
type RuntimeLocations interface {
	LibraryDirectories() []string
	Roots() []string
}

// CompatibilityToolLocations exposes extra folders where the store keeps
// managed Proton/Wine (for example, Heroic tools).
type CompatibilityToolLocations interface {
	CompatibilityToolDirectories() []string
}

// TrailerProvider resolves trailer sources without exposing the store implementation.
type TrailerProvider interface {
	TrailerSources(ctx context.Context, gameID string, highQuality bool) []string
}

// InstallInfo describes a local installation found by the store plugin.
type InstallInfo struct {
	InstallDirectory string
	Executable       string
	Platform         string
	WineName         string
	WineBinary       string
}

// ExecutablePath returns the full executable path, when known.
func (i InstallInfo) ExecutablePath() string {
	if i.Executable == "" {
		return ""
	}
	if filepath.IsAbs(i.Executable) {
		return i.Executable
	}
	return filepath.Join(i.InstallDirectory, i.Executable)
}

// InstallLocator lets the Core ask the plugin where a game is installed,
// without the Core reading the store client's files.
type InstallLocator interface {
	LocateInstall(gameID string) (InstallInfo, bool)
}
