package store

import (
	"context"
	"encoding/json"
	"path/filepath"
	"time"

	emutypes "github.com/playnux/core/emulation/types"
	gamemodel "github.com/playnux/core/game"
)

// Credentials is the standard credential package a plugin returns to the Core
// and receives back (without the refresh token) when a session is used.
type Credentials struct {
	AccountID    string          `json:"account_id,omitempty"`
	AccessToken  string          `json:"access_token,omitempty"`
	RefreshToken string          `json:"refresh_token,omitempty"`
	ExpiresAt    time.Time       `json:"expires_at,omitempty"`
	Cookies      string          `json:"cookies,omitempty"`
	APIKey       string          `json:"api_key,omitempty"`
	Extension    json.RawMessage `json:"extension,omitempty"`
}

// StoreAuth is kept as an alias for source compatibility with older call sites.
type StoreAuth = Credentials

// StoreProvider is the interface each store implements to sync the complete
// digital library (purchased games that are cloud-only plus installed games).
type StoreProvider interface {
	// ID identifies the provider (e.g. "steam", "gog", "epic")
	ID() string

	// Name is the human-readable store name (for example "Steam", "GOG Galaxy", "Epic Games Store")
	Name() string

	// UseCredentials configures the provider with the saved credentials. The
	// Core never hands the refresh token to the plugin.
	UseCredentials(ctx context.Context, credentials Credentials) error

	// ListOwnedGames returns ALL games owned by the digital account (installed or not).
	ListOwnedGames(ctx context.Context) ([]*gamemodel.Game, error)

	// LaunchCommand returns the OS command or URI that starts the game
	LaunchCommand(game *gamemodel.Game) (string, []string, error)

	// InstallCommand returns the action that installs the game
	InstallCommand(game *gamemodel.Game) (string, []string, error)

	// UninstallCommand returns the action that uninstalls the game
	UninstallCommand(game *gamemodel.Game) (string, []string, error)
}

// WebLoginSpec describes the generic login window the Core can open for a
// plugin. The plugin chooses the URL and the data it needs back from the page.
type WebLoginSpec struct {
	URL               string
	CookieNames       []string
	TokenCookies      []string
	RedirectURLPrefix string
	UnavailableReason string
}

// LoginResult is the generic data captured from the login window.
type LoginResult struct {
	RedirectURL string
	Body        string
	Cookies     map[string]string
}

// LoginUI is the generic window/callback capability handed to Login.
type LoginUI interface {
	OpenWebLogin(ctx context.Context, spec WebLoginSpec) (LoginResult, error)
}

// LoginProvider is implemented by stores that have an interactive login.
// The plugin conducts the login (OAuth, cookies, device flow, API key, or a
// custom flow) and returns only its own credentials to the Core.
type LoginProvider interface {
	Login(ctx context.Context, ui LoginUI) (Credentials, error)
}

// LoginAvailability exposes a reason when a store cannot open an interactive
// login on the current system, without describing the flow in the Core.
type LoginAvailability interface {
	LoginUnavailableReason() string
}

// CredentialsSnapshotter exposes credentials rotated during a sync so the
// Core can persist them.
type CredentialsSnapshotter interface {
	UpdatedCredentials() Credentials
}

// OAuthRefreshSpec describes how to renew a standard OAuth access token
// without the refresh token leaving the Core.
type OAuthRefreshSpec struct {
	URL             string
	HTTPMethod      string
	ClientID        string
	ClientSecret    string
	BasicAuth       bool
	ClientIDInBody  bool
	ExtraParameters map[string]string
}

// OAuthRefresher is implemented by OAuth stores that accept declarative
// refresh. Without this interface the plugin renews its own session and
// returns the updated credentials through UpdatedCredentials.
type OAuthRefresher interface {
	OAuthRefreshSpec() (OAuthRefreshSpec, bool)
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

// LocalProvider marks sources that need no account or session, such as Linux
// desktop entries, Flatpak, and emulation. They appear connected and sync by
// reading local system state.
type LocalProvider interface {
	IsLocal() bool
}

// LibrarySelectionResetter lets a local source clear only the saved selection
// that determines which of its games belong to the shared library.
type LibrarySelectionResetter interface {
	ClearLibrarySelection(ctx context.Context) error
}

// LocalLibrary exposes desktop application discovery and user selection for
// local sources. The Core uses this interface without knowing the provider.
type LocalLibrary interface {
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

// TrailerProvider resolves trailer sources without exposing the store implementation.
type TrailerProvider interface {
	TrailerSources(ctx context.Context, gameID string, highQuality bool) []string
}

// InstallInfo describes a local installation found by the store plugin.
type InstallInfo struct {
	InstallDirectory string
	Executable       string
	Platform         string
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
