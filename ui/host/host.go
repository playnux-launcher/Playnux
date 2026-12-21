// Package host implements the Playnux Wails service.
//
// Business logic lives in core/app; this package only translates frontend
// calls, opens the login window, and applies visual and memory Deep Sleep when
// the launcher detects the game process.
package host

import (
	"context"
	"encoding/json"
	"fmt"
	"log"
	"net/http"
	"runtime"
	"runtime/debug"
	"sync"
	"sync/atomic"
	"time"

	"github.com/playnux/core/api/system"
	"github.com/playnux/core/auth"
	gamemodel "github.com/playnux/core/game"
	"github.com/playnux/core/plugins/api"
	"github.com/playnux/ui/internal/loginbridge"
	"github.com/wailsapp/wails/v3/pkg/application"
	"github.com/wailsapp/wails/v3/pkg/events"
)

const (
	eventGameplaySleep          = "gameplay:sleep"
	eventGameplayWake           = "gameplay:wake"
	eventGameplaySessionStarted = "gameplay:session-started"
	eventGameplaySessionUpdated = "gameplay:session-updated"
	eventGameplaySessionStopped = "gameplay:session-stopped"
	eventGameplayLaunchError    = "gameplay:launch-error"
	eventPreferencesChanged     = "preferences:changed"
	eventPluginState            = "plugin:state"
	eventPickOne                = "playnux:pick-one-request"
)

// Host is the service registered in Wails and the Core login bridge.
type Host struct {
	core    system.API
	runtime system.Runtime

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

	metricsMu  sync.Mutex
	metricsCPU uint64
	metricsAt  time.Time

	sleeping atomic.Bool
}

func New(core system.API) *Host {
	h := &Host{core: core, pickPending: make(map[string]chan string)}
	if runtime, ok := core.(system.Runtime); ok {
		h.runtime = runtime
	}
	return h
}

// SetCore completes the link after the Core is created with the Host as the
// WebView and gameplay sink (avoiding a construction cycle). It stays outside
// the service so it does not become a binding exposed to the frontend.
func SetCore(h *Host, core system.API) {
	h.core = core
	if runtime, ok := core.(system.Runtime); ok {
		h.runtime = runtime
	} else {
		h.runtime = nil
	}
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
	runtimeAPI := h.runtime
	h.mu.Unlock()
	if runtimeAPI != nil {
		runtimeAPI.SetPickOneHandler(h.handlePickOne)
		runtimeAPI.SetImageSearchHandler(h.searchGoogleImages)
		go func() {
			defer close(done)
			runtimeAPI.RunGameDataWorker(workerCtx)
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
	if h.runtime != nil {
		h.runtime.SetPickOneHandler(nil)
		h.runtime.SetImageSearchHandler(nil)
	}
	if cancel != nil {
		cancel()
	}
	if done != nil {
		<-done
	}
	if h.runtime == nil {
		return nil
	}
	return h.runtime.Close()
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

// GetGames runs the single library query: projection, search, filters, sort
// and pagination are resolved by the Core.
func (h *Host) GetGames(options gamemodel.GameQuery) (gamemodel.GamePage, error) {
	return h.core.GetGames(h.appContext(), options)
}

// GetGameData returns the complete game record and all plugin namespaces in
// one bridge call. Images remain references; the caller loads them separately.
func (h *Host) GetGameData(gameID string) (pluginapi.GameData, error) {
	view, err := h.core.GetGameData(h.appContext(), gameID)
	if err == nil && h.runtime != nil {
		h.runtime.QueueGameCompatibilityRefresh(h.appContext(), gameID)
	}
	return view, err
}

func (h *Host) AddGameData(gameID string, update pluginapi.GameDataUpdate) (pluginapi.GameData, error) {
	return h.core.AddGameData(h.appContext(), gameID, update)
}

// GetGameLaunch returns the saved launch configuration without starting the game.
func (h *Host) GetGameLaunch(gameID string) (pluginapi.GameLaunch, error) {
	return h.core.GetGameLaunch(h.appContext(), gameID)
}

// AddGameLaunch updates saved launch configuration without starting the game.
func (h *Host) AddGameLaunch(gameID string, update pluginapi.GameLaunchUpdate) (pluginapi.GameLaunch, error) {
	return h.core.AddGameLaunch(h.appContext(), gameID, update)
}

func (h *Host) SyncStore(storeID string) ([]*gamemodel.Game, error) {
	return h.core.SyncStore(h.appContext(), storeID)
}

// SyncGameMetadata applies the supplied priority policy (or the saved policy
// when it is empty) and returns the game updated by the metadata sources.
func (h *Host) SyncGameMetadata(gameID string, policy system.MetadataPolicy) (*gamemodel.Game, error) {
	return h.core.SyncGameMetadata(h.appContext(), gameID, policy)
}

// GetMetadataStatus reports which metadata sources are configured and enabled.
func (h *Host) GetMetadataStatus() (system.MetadataStatus, error) {
	return h.core.GetMetadataStatus(h.appContext())
}

// AddGame submits either selected local candidates or one manual executable.
func (h *Host) AddGame(request system.AddGameRequest) ([]*gamemodel.Game, error) {
	return h.core.AddGame(h.appContext(), request)
}

// ClearLibrary deletes every game and configured local source.
func (h *Host) ClearLibrary() error {
	return h.core.ClearLibrary(h.appContext())
}

// GetPreferences returns the stored preferences. Theme values are included
// only when a theme ID is requested.
func (h *Host) GetPreferences(themeID string) (system.Preferences, error) {
	return h.core.GetPreferences(h.appContext(), themeID)
}

// AddPreferences applies a partial update and notifies the UI with the new
// language and appearance so the frontend does not read or write in parallel.
func (h *Host) AddPreferences(patch system.PreferencesPatch) (system.Preferences, error) {
	preferences, err := h.core.AddPreferences(h.appContext(), patch)
	if err != nil {
		return system.Preferences{}, err
	}
	if patch.General != nil && patch.General.Language != nil {
		h.SetInterfaceLanguage(preferences.General.Language)
	}
	if patch.General != nil || patch.Appearance != nil {
		h.emitPreferences(preferences)
	}
	return preferences, nil
}

func (h *Host) emitPreferences(preferences system.Preferences) {
	h.mu.RLock()
	app := h.app
	h.mu.RUnlock()
	if app == nil {
		return
	}
	preferences.Theme = nil
	app.Event.Emit(eventPreferencesChanged, preferences)
}

// PickFile opens the native Wails/GTK file chooser. kind selects the filter
// set: "executable" for game launchers/binaries and "plugin-package" for a
// signed .zip plugin package.
func (h *Host) PickFile(kind string) (string, error) {
	h.mu.RLock()
	app := h.app
	window := h.window
	h.mu.RUnlock()
	if app == nil {
		return "", fmt.Errorf("Wails window is not ready")
	}

	dialog := app.Dialog.OpenFile()
	switch kind {
	case "executable":
		dialog.SetTitle("Select game executable")
		dialog.AddFilter("Executables", "*.sh;*.x86_64;*.x86;*.AppImage;*.exe")
		dialog.AddFilter("All files", "*")
	case "plugin-package":
		dialog.SetTitle("Install plugin package")
		dialog.SetButtonText("Install")
		dialog.AddFilter("Playnux plugin package", "*.zip")
		dialog.CanChooseFiles(true)
		dialog.CanChooseDirectories(false)
	default:
		return "", fmt.Errorf("unknown file picker kind %q", kind)
	}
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

// LaunchGame starts the game and leaves the process monitor in the background.
// Deep Sleep is triggered after the game process is found.
func (h *Host) LaunchGame(gameID string) error {
	return h.core.LaunchGame(h.appContext(), gameID)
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
	app := h.app
	h.mu.RUnlock()
	if app == nil {
		return auth.LoginResult{}, fmt.Errorf("Wails window is not ready")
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

// GameplaySessionStarted, GameplaySessionUpdated and GameplaySessionStopped
// publish the Core session state so the System UI can update playtime.
func (h *Host) GameplaySessionStarted(game *gamemodel.Game) {
	h.emitGameplayEvent(eventGameplaySessionStarted, game)
}

func (h *Host) GameplaySessionUpdated(game *gamemodel.Game) {
	h.emitGameplayEvent(eventGameplaySessionUpdated, game)
}

func (h *Host) GameplaySessionStopped(game *gamemodel.Game) {
	h.emitGameplayEvent(eventGameplaySessionStopped, game)
}

func (h *Host) emitGameplayEvent(event string, game *gamemodel.Game) {
	if game == nil {
		return
	}
	h.mu.RLock()
	app := h.app
	h.mu.RUnlock()
	if app == nil {
		return
	}
	payload := map[string]any{
		"game":       game.Name,
		"game_id":    game.ID,
		"playtime":   game.Playtime,
		"play_count": game.PlayCount,
	}
	if game.LastActivity != nil {
		payload["last_activity"] = game.LastActivity.Format(time.RFC3339Nano)
	}
	app.Event.Emit(event, payload)
}

// GameplayLaunchFailed publishes an asynchronous game process failure.
func (h *Host) GameplayLaunchFailed(game *gamemodel.Game, message string) {
	if game == nil {
		return
	}
	h.mu.RLock()
	app := h.app
	h.mu.RUnlock()
	if app != nil {
		app.Event.Emit(eventGameplayLaunchError, map[string]string{"game": game.Name, "message": message})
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

// GetPlugins returns loaded plugins, source details and themes. An empty kind
// lists everything; a known kind filters the result. The frontend builds
// navigation, settings and the theme picker from this data alone.
func (h *Host) GetPlugins(kind string) ([]system.PluginInfo, error) {
	return h.core.GetPlugins(h.appContext(), kind)
}

// GetPluginCatalog lists the plugins approved in the catalog and what is
// already installed under ~/.local/share/playnux/plugins.
func (h *Host) GetPluginCatalog() (system.PluginCatalog, error) {
	return h.core.GetPluginCatalog(h.appContext())
}

// GetPluginReadme returns the catalog-published Markdown description for one package.
func (h *Host) GetPluginReadme(id string) (system.PluginReadme, error) {
	return h.core.GetPluginReadme(h.appContext(), id)
}

// GetPluginStatus reports installed, loaded, enabled and failure state for one
// plugin.
func (h *Host) GetPluginStatus(id string) (system.PluginStatus, error) {
	return h.core.GetPluginStatus(h.appContext(), id)
}

// SetPluginEnabled enables or explicitly disables one plugin.
func (h *Host) SetPluginEnabled(pluginID string, enabled bool) error {
	err := h.core.SetPluginEnabled(h.appContext(), pluginID, enabled)
	if err != nil {
		return err
	}
	state := "enabled"
	if !enabled {
		state = "disabled"
	}
	h.emitPluginState(pluginID, state, "")
	return nil
}

// InstallPlugin installs from an explicit origin: a catalog entry or a local
// package. Progress and the result are published as per-plugin state events.
func (h *Host) InstallPlugin(request system.PluginInstallRequest) error {
	id := request.ID
	if id == "" {
		id = request.Path
	}
	h.emitPluginState(id, "installing", "")
	if err := h.core.InstallPlugin(h.appContext(), request); err != nil {
		h.emitPluginState(id, "failed", err.Error())
		return err
	}
	h.emitPluginState(id, "installed", "")
	return nil
}

func (h *Host) emitPluginState(pluginID, state, message string) {
	if pluginID == "" {
		return
	}
	h.mu.RLock()
	app := h.app
	h.mu.RUnlock()
	if app == nil {
		return
	}
	payload := map[string]any{"id": pluginID, "state": state}
	if message != "" {
		payload["error"] = message
	}
	app.Event.Emit(eventPluginState, payload)
}

// RemovePlugin deletes an installed plugin; removal applies on the next launch.
func (h *Host) RemovePlugin(id string) error {
	h.emitPluginState(id, "removing", "")
	if err := h.core.RemovePlugin(h.appContext(), id); err != nil {
		h.emitPluginState(id, "failed", err.Error())
		return err
	}
	h.emitPluginState(id, "removed", "")
	return nil
}

func (h *Host) GetPluginSettings(id string) (system.PluginSettings, error) {
	return h.core.GetPluginSettings(h.appContext(), id)
}

// AddPluginSettings merges values and explicitly removes the listed keys.
func (h *Host) AddPluginSettings(id string, update system.PluginSettingsUpdate) error {
	if err := h.core.AddPluginSettings(h.appContext(), id, update); err != nil {
		h.emitPluginState(id, "failed", err.Error())
		return err
	}
	h.emitPluginState(id, "configured", "")
	return nil
}

// Run dispatches one namespaced plugin action with structured JSON
// arguments and returns its structured JSON result.
func (h *Host) Run(actionID string, args json.RawMessage) (json.RawMessage, error) {
	return h.core.Run(h.appContext(), actionID, args)
}

// DownloadArtwork validates and stores an original image (HTTP(S) URL or data
// URL) and returns its Core-local reference for AddGameData.
func (h *Host) DownloadArtwork(sourceURL string) (string, error) {
	return h.core.DownloadArtwork(h.appContext(), sourceURL)
}

// OptimizedArtwork returns the cache-backed URL for a local image path.
func (h *Host) OptimizedArtwork(path string, pixels int, fitType string) (string, error) {
	return h.core.OptimizedArtwork(path, pixels, fitType)
}

func (h *Host) GetTrailerSources(gameID string, highQuality bool) ([]string, error) {
	return h.core.GetTrailerSources(h.appContext(), gameID, highQuality)
}

// GetNotifications consolidates plugin failures and catalog warnings.
func (h *Host) GetNotifications() ([]system.Notification, error) {
	return h.core.GetNotifications(h.appContext())
}
