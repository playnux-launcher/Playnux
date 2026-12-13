// Package host implements the Playnux Wails service.
//
// Business logic lives in core/app; this package only translates frontend
// calls, opens the login window, and applies visual and memory Deep Sleep when
// the launcher detects the game process.
package host

import (
	"context"
	"fmt"
	"log"
	"net/http"
	"runtime"
	"runtime/debug"
	"sync"
	"sync/atomic"
	"time"

	"github.com/playnux/core/api/system"
	"github.com/playnux/core/artwork"
	"github.com/playnux/core/auth"
	emutypes "github.com/playnux/core/emulation/types"
	gamemodel "github.com/playnux/core/game"
	"github.com/playnux/core/plugins/api"
	"github.com/playnux/core/runner/launcher"
	"github.com/playnux/core/runner/wine"
	"github.com/playnux/ui/internal/loginbridge"
	"github.com/wailsapp/wails/v3/pkg/application"
	"github.com/wailsapp/wails/v3/pkg/events"
)

const (
	eventGameplaySleep = "gameplay:sleep"
	eventGameplayWake  = "gameplay:wake"
	eventPickOne       = "playnux:pick-one-request"
)

// Host is the service registered in Wails and the Core login bridge.
type Host struct {
	core system.API

	mu             sync.RWMutex
	app            *application.App
	window         *application.WebviewWindow
	ctx            context.Context
	gameDataCancel context.CancelFunc
	gameDataDone   chan struct{}
	pickMu         sync.Mutex
	pickPending    map[string]chan string
	pickSequence   atomic.Uint64

	trailerServer *http.Server
	updateBinary  string
	restartBinary string
	trailerURL    string

	sessionsMu sync.Mutex
	sessions   map[string]*playSession
	metricsMu  sync.Mutex
	metricsCPU uint64
	metricsAt  time.Time

	sleeping atomic.Bool
}

func New(core system.API) *Host {
	return &Host{core: core, sessions: make(map[string]*playSession), pickPending: make(map[string]chan string)}
}

type playSession struct {
	game      *gamemodel.Game
	startedAt time.Time
	stop      chan struct{}
	done      chan struct{}
}

// GameSessionStarted begins local playtime tracking after the launcher sees
// the game's process. A periodic checkpoint preserves time if the app exits.
func (h *Host) GameSessionStarted(game *gamemodel.Game) {
	if game == nil || h.core == nil {
		return
	}
	h.sessionsMu.Lock()
	if _, exists := h.sessions[game.ID]; exists {
		h.sessionsMu.Unlock()
		return
	}
	session := &playSession{game: game, startedAt: time.Now(), stop: make(chan struct{}), done: make(chan struct{})}
	h.sessions[game.ID] = session
	h.sessionsMu.Unlock()

	go h.trackPlaySession(session)
}

func (h *Host) trackPlaySession(session *playSession) {
	defer close(session.done)
	ticker := time.NewTicker(30 * time.Second)
	defer ticker.Stop()
	last := session.startedAt
	newSession := true
	flush := func() {
		now := time.Now()
		seconds := uint64(now.Sub(last) / time.Second)
		if seconds == 0 && !newSession {
			return
		}
		if err := h.core.RecordGameSession(context.Background(), session.game.ID, seconds, newSession); err != nil {
			log.Printf("playtime: save session for %s: %v", session.game.Name, err)
			return
		}
		newSession = false
		last = now
	}
	for {
		select {
		case <-ticker.C:
			flush()
		case <-session.stop:
			flush()
			return
		}
	}
}

// GameSessionStopped flushes the final partial interval and ends tracking.
func (h *Host) GameSessionStopped(game *gamemodel.Game) {
	if game == nil {
		return
	}
	h.sessionsMu.Lock()
	session := h.sessions[game.ID]
	delete(h.sessions, game.ID)
	h.sessionsMu.Unlock()
	if session == nil {
		return
	}
	close(session.stop)
	<-session.done
}

// SetCore completes the link after the Core is created with the Host as the
// WebView and gameplay sink (avoiding a construction cycle). It stays outside
// the service so it does not become a binding exposed to the frontend.
func SetCore(h *Host, core system.API) {
	h.core = core
}

// ServiceName improves the name shown in the Wails logs.
func (h *Host) ServiceName() string { return "Playnux" }

// Attach connects the service to the already created application and main
// window. It is a package function (not a method) so it is not exposed as a binding.
func Attach(h *Host, app *application.App, window *application.WebviewWindow) {
	h.mu.Lock()
	h.app = app
	h.window = window
	h.mu.Unlock()
}

func (h *Host) ServiceStartup(ctx context.Context, _ application.ServiceOptions) error {
	workerCtx, cancel := context.WithCancel(ctx)
	done := make(chan struct{})
	h.mu.Lock()
	h.ctx = ctx
	h.gameDataCancel = cancel
	h.gameDataDone = done
	core := h.core
	h.mu.Unlock()
	if core != nil {
		core.SetPickOneHandler(h.handlePickOne)
		go func() {
			defer close(done)
			core.RunGameDataWorker(workerCtx)
		}()
	} else {
		cancel()
		close(done)
	}
	return nil
}

func (h *Host) ServiceShutdown() error {
	h.mu.Lock()
	cancel, done := h.gameDataCancel, h.gameDataDone
	h.gameDataCancel = nil
	h.gameDataDone = nil
	if h.trailerServer != nil {
		_ = h.trailerServer.Close()
	}
	h.mu.Unlock()
	if h.core != nil {
		h.core.SetPickOneHandler(nil)
	}
	if cancel != nil {
		cancel()
	}
	if done != nil {
		<-done
	}
	if h.core == nil {
		return nil
	}
	return h.core.Close()
}

func (h *Host) handlePickOne(ctx context.Context, mode pluginapi.PickMode, options []pluginapi.PickOption) (pluginapi.PickOption, error) {
	h.mu.RLock()
	application := h.app
	h.mu.RUnlock()
	if application == nil {
		return pluginapi.PickOption{}, fmt.Errorf("picker UI is unavailable")
	}
	requestID := fmt.Sprintf("pick-%d", h.pickSequence.Add(1))
	result := make(chan string, 1)
	h.pickMu.Lock()
	h.pickPending[requestID] = result
	h.pickMu.Unlock()
	defer func() {
		h.pickMu.Lock()
		delete(h.pickPending, requestID)
		h.pickMu.Unlock()
	}()
	application.Event.Emit(eventPickOne, map[string]any{
		"requestId": requestID,
		"mode":      mode,
		"options":   options,
	})
	select {
	case <-ctx.Done():
		return pluginapi.PickOption{}, ctx.Err()
	case optionID := <-result:
		if optionID == "" {
			return pluginapi.PickOption{}, pluginapi.ErrPickCancelled
		}
		for _, option := range options {
			if option.ID == optionID {
				return option, nil
			}
		}
		return pluginapi.PickOption{}, fmt.Errorf("picker returned an unknown option")
	}
}

// ResolvePickOne returns the user's selection to a plugin call waiting on the
// shared picker API. An empty option ID cancels the selection.
func (h *Host) ResolvePickOne(requestID, optionID string) error {
	h.pickMu.Lock()
	result := h.pickPending[requestID]
	h.pickMu.Unlock()
	if result == nil {
		return fmt.Errorf("picker request has expired")
	}
	select {
	case result <- optionID:
		return nil
	default:
		return fmt.Errorf("picker request already resolved")
	}
}

func (h *Host) appContext() context.Context {
	h.mu.RLock()
	ctx := h.ctx
	h.mu.RUnlock()
	if ctx == nil {
		return context.Background()
	}
	return ctx
}

// ── Biblioteca ───────────────────────────────────────────────────────────────

func (h *Host) GetGames(filter string) ([]*gamemodel.Game, error) {
	return h.core.ListGames(h.appContext(), filter)
}

func (h *Host) SearchGames(query string) ([]*gamemodel.Game, error) {
	return h.core.SearchGames(h.appContext(), query)
}

func (h *Host) GetGame(gameID string) (*gamemodel.Game, error) {
	return h.core.GetGame(h.appContext(), gameID)
}

// GetGameData returns the complete game record and all plugin namespaces in
// one bridge call. Images remain references; the caller loads them separately.
func (h *Host) GetGameData(gameID string) (pluginapi.GameData, error) {
	return h.core.GetGameDataForDisplay(h.appContext(), gameID)
}

func (h *Host) GetStores() []system.StoreInfo {
	return h.core.Stores(h.appContext())
}

func (h *Host) SyncStore(storeID string) ([]*gamemodel.Game, error) {
	return h.core.SyncStore(h.appContext(), storeID)
}

// EnrichGame queries IGDB/SteamGridDB and returns the game updated with
// synopsis, companies, score, and trailer.
func (h *Host) EnrichGame(gameID string) (*gamemodel.Game, error) {
	return h.core.EnrichGame(h.appContext(), gameID)
}

func (h *Host) MetadataConfigured() bool {
	return h.core.MetadataConfigured()
}

// ImportInstalledGames imports only the store's local library (Steam ACF,
// Heroic/Legendary) without requiring a web login.
func (h *Host) ImportInstalledGames(storeID string) ([]*gamemodel.Game, error) {
	return h.core.ImportInstalled(h.appContext(), storeID)
}

// ConnectSteamID connects Steam by SteamID64 and imports the local games.
func (h *Host) ConnectSteamID(steamID string) ([]*gamemodel.Game, error) {
	return h.core.ConnectAccount(h.appContext(), "steam", steamID)
}

func (h *Host) DetectSteamID() (string, error) {
	return h.core.DetectAccountID(h.appContext(), "steam")
}

// ListGameCandidates returns local applications that can be added to the library.
func (h *Host) ListGameCandidates() ([]system.LocalApp, error) {
	return h.core.ListGameCandidates(h.appContext())
}

// AddGame submits either selected local candidates or one manual executable.
func (h *Host) AddGame(request system.AddGameRequest) ([]*gamemodel.Game, error) {
	return h.core.AddGame(h.appContext(), request)
}

// ClearLibrary deletes every game and configured local source.
func (h *Host) ClearLibrary() error {
	return h.core.ClearLibrary(h.appContext())
}

func (h *Host) GetUISettings() (system.UISettings, error) {
	return h.core.UISettings(h.appContext())
}

func (h *Host) SaveUISettings(settings system.UISettings) error {
	return h.core.SaveUISettings(h.appContext(), settings)
}

// GetThemePreferences returns the values a theme frontend stored for itself.
func (h *Host) GetThemePreferences(themeID string) (map[string]any, error) {
	return h.core.ThemePreferences(h.appContext(), themeID)
}

// SaveThemePreferences persists the values a theme frontend sent.
func (h *Host) SaveThemePreferences(themeID string, values map[string]any) error {
	return h.core.SaveThemePreferences(h.appContext(), themeID, values)
}

// SetLanguage stores the interface language and updates the GTK context menu.
func (h *Host) SetLanguage(language string) error {
	if err := h.core.SetLanguage(h.appContext(), language); err != nil {
		return err
	}
	h.SetInterfaceLanguage(language)
	return nil
}

// GetOnboardingStatus reports whether the initial tour was completed.
func (h *Host) GetOnboardingStatus() (bool, error) {
	return h.core.OnboardingCompleted(h.appContext())
}

// CompleteOnboarding marks the tour as completed or skipped.
func (h *Host) CompleteOnboarding() error {
	return h.core.CompleteOnboarding(h.appContext())
}

func (h *Host) GetLibrarySettings() (system.LibrarySettings, error) {
	return h.core.LibrarySettings(h.appContext())
}

func (h *Host) SaveLibrarySettings(settings system.LibrarySettings) error {
	return h.core.SaveLibrarySettings(h.appContext(), settings)
}

// CopyGameArtwork uses the artwork from another copy/store of the merged game.
func (h *Host) CopyGameArtwork(gameID, sourceID string) (*gamemodel.Game, error) {
	return h.core.CopyGameArtwork(h.appContext(), gameID, sourceID)
}

// PickGameExecutable opens the native Wails/GTK file chooser.
func (h *Host) PickGameExecutable() (string, error) {
	h.mu.RLock()
	app := h.app
	window := h.window
	h.mu.RUnlock()
	if app == nil {
		return "", fmt.Errorf("Wails window is not ready")
	}

	dialog := app.Dialog.OpenFile()
	dialog.SetTitle("Select game executable")
	dialog.AddFilter("Executables", "*.sh;*.x86_64;*.x86;*.AppImage;*.exe")
	dialog.AddFilter("All files", "*")
	if window != nil {
		dialog.AttachToWindow(window)
	}
	return dialog.PromptForSingleSelection()
}

// PickDirectory opens the native system folder chooser.
func (h *Host) PickDirectory() (string, error) {
	h.mu.RLock()
	app, window := h.app, h.window
	h.mu.RUnlock()
	if app == nil {
		return "", fmt.Errorf("Wails window is not ready")
	}

	dialog := app.Dialog.OpenFile().
		SetTitle("Select folder").
		SetButtonText("_Select").
		CanChooseFiles(false).
		CanChooseDirectories(true)
	if window != nil {
		dialog.AttachToWindow(window)
	}
	return dialog.PromptForSingleSelection()
}

// ── Local folders ───────────────────────────────────────────────────────────

func (h *Host) GetLocalFolders() []string {
	return h.core.LocalFolders()
}

func (h *Host) GetRomFolders() []string {
	return h.core.RomFolders()
}

func (h *Host) AddLocalFolder(path string) ([]*gamemodel.Game, error) {
	return h.core.AddLocalFolder(h.appContext(), path)
}

func (h *Host) RemoveLocalFolder(path string) ([]*gamemodel.Game, error) {
	return h.core.RemoveLocalFolder(h.appContext(), path)
}

func (h *Host) AddRomFolder(path string) ([]*gamemodel.Game, error) {
	return h.core.AddRomFolder(h.appContext(), path)
}

func (h *Host) RemoveRomFolder(path string) ([]*gamemodel.Game, error) {
	return h.core.RemoveRomFolder(h.appContext(), path)
}

// GetEmulators lists built-in/detected emulators and their launch profiles.
func (h *Host) GetEmulators() []emutypes.EmulatorDefinition {
	return h.core.Emulators(h.appContext())
}

// GetEmulationFolderProfiles returns the chosen profile for each ROM folder.
func (h *Host) GetEmulationFolderProfiles() map[string]string {
	return h.core.EmulationFolderProfiles()
}

// SaveEmulator creates or updates a user-defined emulator and its profiles.
func (h *Host) SaveEmulator(input emutypes.CustomEmulator) error {
	return h.core.SaveEmulator(h.appContext(), input)
}

func (h *Host) RemoveEmulator(id string) error {
	return h.core.RemoveEmulator(h.appContext(), id)
}

// AddEmulationFolder scans a folder with a specific emulator profile.
func (h *Host) AddEmulationFolder(path, profileID string) ([]*gamemodel.Game, error) {
	return h.core.AddEmulationFolder(h.appContext(), path, profileID)
}

// LoginStore opens the official WebView and, when it finishes, saves the session
// and imports the library. It is a long call: the frontend shows "connecting".
func (h *Host) LoginStore(storeID string) ([]*gamemodel.Game, error) {
	return h.core.Login(h.appContext(), storeID)
}

// LaunchGame starts the game and leaves the process monitor in the background.
// Deep Sleep is triggered after the game process is found.
func (h *Host) LaunchGame(gameID string) error {
	game, err := h.core.GetGame(h.appContext(), gameID)
	if err != nil {
		return err
	}
	return h.core.LaunchGame(h.appContext(), game)
}

// InstallGame runs the installer reported by the store plugin. The Core does
// not download or extract anything: it only runs the provider's exact command.
func (h *Host) InstallGame(gameID string) error {
	return h.core.InstallGame(h.appContext(), gameID)
}

// UninstallGame runs the uninstaller reported by the store plugin.
func (h *Host) UninstallGame(gameID string) error {
	return h.core.UninstallGame(h.appContext(), gameID)
}

// ── WebView login ───────────────────────────────────────────────────────────

// OpenLogin implements auth.WebView. It opens a clean window, injects a script
// that watches URL/cookies/body and receives the result on an ephemeral
// loopback server (without exposing fixed ports).
func (h *Host) OpenLogin(ctx context.Context, req auth.LoginRequest) (auth.LoginResult, error) {
	if req.URL == "" {
		return auth.LoginResult{}, fmt.Errorf("empty login URL")
	}
	h.mu.RLock()
	app, parent := h.app, h.window
	h.mu.RUnlock()
	if app == nil {
		return auth.LoginResult{}, fmt.Errorf("Wails window is not ready")
	}
	if (req.PluginID == "epic" || req.PluginID == "gog" || req.PluginID == "xbox") && parent != nil {
		if result, err, supported := embeddedStoreLogin(ctx, parent, req); supported {
			return result, err
		}
	}

	reportServer, err := startLoginReportServer()
	if err != nil {
		return auth.LoginResult{}, err
	}
	defer reportServer.Close()

	script := loginbridge.ReportScript(loginbridge.Options{
		Token:       reportServer.token,
		ReportURL:   reportServer.ReportURL(),
		RedirectURL: req.RedirectURLPrefix,
		Cookies:     req.CookieNames,
	})

	width, height, minWidth, minHeight := FitWindowToScreen(app, 980, 720, 480, 600)
	window := app.Window.NewWithOptions(application.WebviewWindowOptions{
		Name:             "playnux-login-" + reportServer.token,
		Title:            "Playnux — login " + req.PluginID,
		Width:            width,
		Height:           height,
		MinWidth:         minWidth,
		MinHeight:        minHeight,
		URL:              req.URL,
		JS:               script,
		BackgroundColour: application.NewRGB(11, 13, 18),
	})
	// In some GTK3 environments the secondary window is created hidden. Showing and
	// focusing it explicitly prevents the login from appearing not to open.
	window.Show()
	window.Center()
	window.Focus()
	log.Printf("login %s: window opened", req.PluginID)

	closed := make(chan struct{})
	var closeOnce sync.Once
	markClosed := func() { closeOnce.Do(func() { close(closed) }) }
	unregister := window.OnWindowEvent(events.Common.WindowClosing, func(*application.WindowEvent) {
		markClosed()
	})
	defer unregister()
	defer markClosed()
	defer window.Close()

	timeout := time.NewTimer(15 * time.Minute)
	defer timeout.Stop()

	for {
		select {
		case report := <-reportServer.Reports():
			return auth.LoginResult{
				RedirectURL: report.URL,
				Body:        report.Body,
				Cookies:     report.Cookies,
			}, nil
		case <-closed:
			return auth.LoginResult{}, fmt.Errorf("login cancelled: the window was closed")
		case <-ctx.Done():
			return auth.LoginResult{}, fmt.Errorf("login cancelled: %w", ctx.Err())
		case <-timeout.C:
			return auth.LoginResult{}, fmt.Errorf("login expired after 15 minutes")
		}
	}
}

// ── Deep Sleep ───────────────────────────────────────────────────────────────

func (h *Host) LaunchFailed(game *gamemodel.Game, message string) {
	h.mu.RLock()
	app := h.app
	h.mu.RUnlock()
	if app != nil {
		app.Event.Emit("gameplay:launch-error", map[string]string{"game": game.Name, "message": message})
	}
}

// Sleep freezes the UI, releases artwork from memory, and returns the heap to the
// system. The window is hidden only after the visual script has had a chance to run.
func (h *Host) Sleep(game *gamemodel.Game) {
	if game == nil || !h.sleeping.CompareAndSwap(false, true) {
		return
	}

	h.mu.RLock()
	app := h.app
	window := h.window
	h.mu.RUnlock()

	if app != nil {
		app.Event.Emit(eventGameplaySleep, game)
	}
	if window != nil {
		window.ExecJS("window.playnuxSleep&&window.playnuxSleep()")
		time.AfterFunc(150*time.Millisecond, func() {
			if h.sleeping.Load() {
				window.Hide()
			}
		})
	}

	runtime.GC()
	debug.FreeOSMemory()
	log.Printf("deep sleep: %s", game.Name)
}

// Wake restores the window and resumes rendering as soon as possible.
func (h *Host) Wake(game *gamemodel.Game) {
	if game == nil || !h.sleeping.CompareAndSwap(true, false) {
		return
	}

	h.mu.RLock()
	app := h.app
	window := h.window
	h.mu.RUnlock()

	if window != nil {
		window.Show()
		window.Focus()
		window.ExecJS("window.playnuxWake&&window.playnuxWake()")
	}
	if app != nil {
		app.Event.Emit(eventGameplayWake, game)
	}
	log.Printf("deep sleep encerrado: %s", game.Name)
}

// GetThemes lists the builtin theme and every installed theme package. The
// frontend builds the theme picker from it and loads the chosen stylesheet.
func (h *Host) GetThemes() ([]system.Theme, error) {
	return h.core.Themes(h.appContext())
}

// GetPlugins lists the registered manifests. The frontend builds navigation and
// settings screens from this data alone.
func (h *Host) GetPlugins() []pluginapi.Manifest {
	return h.core.Plugins()
}

// GetPluginCatalog lists the plugins approved in the catalog and what is
// already installed under ~/.local/share/playnux/plugins.
func (h *Host) GetPluginCatalog() (system.PluginCatalog, error) {
	return h.core.PluginCatalog(h.appContext())
}

// InstallPlugin downloads, verifies the SHA-256, and installs a catalog plugin.
// The plugin starts loading on the next Playnux launch.
func (h *Host) InstallPlugin(id string) error {
	return h.core.InstallPlugin(h.appContext(), id)
}

// PickPluginPackage opens the native chooser for a local .zip plugin package.
func (h *Host) PickPluginPackage() (string, error) {
	h.mu.RLock()
	app, window := h.app, h.window
	h.mu.RUnlock()
	if app == nil {
		return "", fmt.Errorf("Wails window is not ready")
	}
	dialog := app.Dialog.OpenFile().
		SetTitle("Install plugin package").
		SetButtonText("Install").
		AddFilter("Playnux plugin package", "*.zip").
		CanChooseFiles(true).
		CanChooseDirectories(false)
	if window != nil {
		dialog.AttachToWindow(window)
	}
	return dialog.PromptForSingleSelection()
}

// InstallPluginPackage installs a local .zip package with plugin.json and plugin.so.
func (h *Host) InstallPluginPackage(path string) error {
	return h.core.InstallPluginPackage(h.appContext(), path)
}

// RemovePlugin deletes an installed plugin; removal applies on the next launch.
func (h *Host) RemovePlugin(id string) error {
	return h.core.RemovePlugin(h.appContext(), id)
}

func (h *Host) GetPluginSettings(id string) (system.PluginSettings, error) {
	return h.core.PluginSettings(h.appContext(), id)
}

func (h *Host) SavePluginSettings(id string, values map[string]string) error {
	return h.core.SavePluginSettings(h.appContext(), id, values)
}

func (h *Host) ClearPluginSettings(id string) error {
	return h.core.ClearPluginSettings(h.appContext(), id)
}

func (h *Host) GetMetadataSettings() (system.MetadataSettings, error) {
	return h.core.MetadataSettings(h.appContext())
}

func (h *Host) SaveMetadataPolicy(automatic bool, sources []string, mode string) error {
	return h.core.SaveMetadataPolicy(h.appContext(), system.MetadataPolicy{Automatic: automatic, Sources: sources, Mode: mode})
}

func (h *Host) SetMetadataCredentials(id, clientID, key string) error {
	return h.core.SetMetadataCredentials(h.appContext(), id, clientID, key)
}

func (h *Host) SaveGameArtwork(gameID, field, encoded string) error {
	return h.core.SaveGameArtwork(h.appContext(), gameID, field, encoded)
}

func (h *Host) ConfigureSteam(accountID, key string, clearKey bool) error {
	return h.core.ConfigureAccount(h.appContext(), "steam", accountID, key, clearKey)
}

func (h *Host) SearchGoogleImages(query string, transparent bool) ([]artwork.WebImage, error) {
	return h.searchGoogleImages(h.appContext(), query, transparent)
}

func (h *Host) ImportGameArtwork(gameID, field, sourceURL string) error {
	return h.core.ImportGameArtwork(h.appContext(), gameID, field, sourceURL)
}

func (h *Host) GetLaunchOptions(gameID string) (launcher.Options, error) {
	ctx := h.appContext()
	game, err := h.core.GetGame(ctx, gameID)
	if err != nil {
		return launcher.Options{}, err
	}
	return h.core.LaunchOptions(ctx, game)
}

func (h *Host) SaveLaunchOptions(gameID, directory string, arguments []string, runner, protonPath string) error {
	return h.core.SaveLaunchOptions(h.appContext(), gameID, directory, arguments, runner, protonPath)
}

func (h *Host) GetCompatibilityRunners() []wine.Runner {
	return h.core.CompatibilityRunners(h.appContext())
}

// GetWindowsExecutable reports the .exe resolved for a game so the properties
// window can enable the isolated Proton selector only when it is usable.
func (h *Host) GetWindowsExecutable(gameID string) (string, error) {
	return h.core.WindowsExecutable(h.appContext(), gameID)
}

func (h *Host) SaveGameDetails(gameID string, edit system.GameEdit) (*gamemodel.Game, error) {
	return h.core.SaveGameDetails(h.appContext(), gameID, edit)
}

// SetGameFavorite persists the user's favorite flag for a game.
func (h *Host) SetGameFavorite(gameID string, favorite bool) (*gamemodel.Game, error) {
	return h.core.SetGameFavorite(h.appContext(), gameID, favorite)
}

func (h *Host) SetGameHidden(gameID string, hidden bool) (*gamemodel.Game, error) {
	return h.core.SetGameHidden(h.appContext(), gameID, hidden)
}

func (h *Host) HiddenGames() ([]*gamemodel.Game, error) {
	return h.core.HiddenGames(h.appContext())
}

func (h *Host) DownloadGameMetadata(gameID string, sources []string, mode string) (*gamemodel.Game, error) {
	policy := system.MetadataPolicy{Sources: sources, Mode: mode}
	return h.core.EnrichGameUsingPolicy(h.appContext(), gameID, policy)
}

func (h *Host) PickPluginArtwork(pluginID, gameID, field, query string) error {
	return h.core.PickPluginArtwork(h.appContext(), pluginID, gameID, field, query)
}

func (h *Host) GetTrailerSources(gameID string, highQuality bool) ([]string, error) {
	return h.core.TrailerSources(h.appContext(), gameID, highQuality)
}

func (h *Host) GetGameRuntime(gameID string) (system.GameRuntime, error) {
	return h.core.GameRuntime(h.appContext(), gameID)
}

func (h *Host) SearchSteamApps(query string) ([]system.SteamAppCandidate, error) {
	ctx, cancel := context.WithTimeout(h.appContext(), 8*time.Second)
	defer cancel()
	return h.core.SearchSteamApps(ctx, query)
}

func (h *Host) GetGamePluginProperties(gameID string) ([]system.GamePluginProperty, error) {
	return h.core.GamePluginProperties(h.appContext(), gameID)
}

func (h *Host) GetPluginFailures() []system.PluginFailure {
	return h.core.PluginFailures()
}

func (h *Host) EnablePlugin(pluginID string) error {
	return h.core.EnablePlugin(h.appContext(), pluginID)
}

func (h *Host) SetGamePluginProperty(gameID, pluginID, key string, value any) error {
	return h.core.SetGamePluginProperty(h.appContext(), gameID, pluginID, key, value)
}
