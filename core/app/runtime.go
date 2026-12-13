package app

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"github.com/playnux/core/api/system"
	"github.com/playnux/core/database"
	gamemodel "github.com/playnux/core/game"
	"github.com/playnux/core/runner"
	"github.com/playnux/core/runner/gameproc"
	"github.com/playnux/core/runner/launcher"
	"github.com/playnux/core/runner/wine"
	"github.com/playnux/core/sources/contracts"
	"os"
	"path/filepath"
	"sort"
	"strings"
)

// CompatibilityRunners lists Proton (Steam/GE) and the system Wine. The UI uses
// this list to make explicit which engine will start the game.
func (c *App) CompatibilityRunners(context.Context) []wine.Runner {
	return wine.DiscoverRunners(c.compatibilityToolDirectories(), c.runtimeLocations()...)
}

// applyCompatibility turns the saved launch options into an isolated Proton or
// Wine invocation when the user picked a custom runner.
func (c *App) applyCompatibility(game *gamemodel.Game, options *launcher.Options) error {
	if !c.supportsCompatibility(game) {
		return nil
	}
	return wine.Apply(options, game, c.dataDir, wine.Wiring{
		InstallLocator:  c.installLocator(game),
		Locations:       c.runtimeLocations(),
		ToolDirectories: c.compatibilityToolDirectories(),
	})
}

// installLocator returns the store plugin capability that knows where the game
// is installed. The Core never reads the store client's files directly.
func (c *App) installLocator(game *gamemodel.Game) store.InstallLocator {
	if game == nil {
		return nil
	}
	provider, ok := c.providers[game.PluginID]
	if !ok {
		return nil
	}
	locator, _ := provider.(store.InstallLocator)
	return locator
}

// WindowsExecutable returns the .exe resolved for this game, if any. The UI
// uses it to decide whether a custom Proton runner can be chosen.
func (c *App) WindowsExecutable(ctx context.Context, id string) (string, error) {
	game, err := c.GetGame(ctx, id)
	if err != nil {
		return "", err
	}
	return wine.WindowsExecutable(game, c.installLocator(game)), nil
}

func (c *App) configuredRunner(ctx context.Context, game *gamemodel.Game, automatic string) string {
	options, err := c.LaunchOptions(ctx, game)
	if err != nil {
		return automatic
	}
	switch options.Runner {
	case "proton":
		if name := wine.RunnerName(options.ProtonPath); name != "" {
			if info, err := os.Stat(options.ProtonPath); err == nil && info.Mode().IsRegular() && info.Mode().Perm()&0111 != 0 {
				return name
			}
			return name + " (unavailable)"
		}
		return "Proton unavailable"
	case "wine":
		return "System Wine"
	}
	return automatic
}

// supportsCompatibility asks the plugin whether the game accepts Proton/Wine.
// Manual games belong to the Core and always accept.
func (c *App) supportsCompatibility(game *gamemodel.Game) bool {
	if game == nil {
		return false
	}
	if game.PluginID == manualPluginID {
		return true
	}
	provider, ok := c.providers[game.PluginID]
	if !ok {
		return false
	}
	compat, ok := provider.(store.CompatibilityProvider)
	return ok && pluginValue(c, game.PluginID, game.PluginID, compat.SupportsCompatibility)
}

func (c *App) automaticRunner(game *gamemodel.Game) string {
	if wine.ManualWindowsExecutable(game) != "" {
		for _, candidate := range wine.DiscoverRunners(c.compatibilityToolDirectories(), c.runtimeLocations()...) {
			if candidate.Kind == "proton" {
				return candidate.Name
			}
		}
		return "System Wine"
	}
	return c.configuredRuntime(game)
}

func (c *App) TrailerSources(ctx context.Context, id string, highQuality bool) ([]string, error) {
	game, err := c.GetGame(ctx, id)
	if err != nil {
		return nil, err
	}
	if provider, ok := c.providers[game.PluginID].(store.TrailerProvider); ok {
		return pluginCall(c, game.PluginID, game.PluginID, func() ([]string, error) {
			return provider.TrailerSources(ctx, game.GameID, highQuality), nil
		})
	}
	return nil, nil
}

type GameRuntime = system.GameRuntime

func (c *App) GameRuntime(ctx context.Context, id string) (GameRuntime, error) {
	game, err := c.GetGame(ctx, id)
	if err != nil {
		return GameRuntime{}, err
	}
	automatic := c.automaticRunner(game)
	var configured, lastUsed string
	if provider, ok := c.providers[game.PluginID]; ok {
		if reporter, ok := provider.(store.RuntimeReporter); ok {
			report := pluginValue(c, game.PluginID, game.PluginID, func() store.RuntimeReport { return reporter.Runtime(game) })
			if report.Automatic != "" {
				automatic = report.Automatic
			}
			configured = report.Configured
			lastUsed = report.LastUsed
		}
	}
	result := GameRuntime{Configured: configured, Automatic: automatic, LastUsed: lastUsed}
	if result.Configured == "" {
		result.Configured = c.configuredRunner(ctx, game, automatic)
	}
	for _, process := range gameproc.NewScanner().List() {
		if process.Zombie || !c.matchesProcess(game, process) {
			continue
		}
		if name := c.runningProcessName(game, process); name != "" {
			result.Running = name
			break
		}
	}
	return result, nil
}

// configuredRuntime describes the runner without knowing the store: it uses the
// location reported by the plugin and the game's own executable.
func (c *App) configuredRuntime(game *gamemodel.Game) string {
	if locator := c.installLocator(game); locator != nil {
		if install, ok := locator.LocateInstall(game.GameID); ok {
			if strings.EqualFold(install.Platform, "linux") {
				return "Native Linux"
			}
			if name := strings.TrimSpace(install.WineName); name != "" {
				return name
			}
			if name := runner.RunnerNameFromPath(install.WineBinary); name != "" {
				return name
			}
			if strings.EqualFold(install.Platform, "windows") {
				return "Windows · client-managed runner"
			}
		}
	}
	if executable := strings.TrimSpace(game.Executable); executable != "" {
		if name := runner.RunnerNameFromPath(executable); name != "" {
			return name
		}
		return "Native Linux"
	}
	switch runner.InstalledPlatform(game) {
	case "linux":
		return "Native Linux"
	case "windows":
		return "Windows · client-managed runner"
	}
	return ""
}

func (c *App) matchesProcess(game *gamemodel.Game, process gameproc.Process) bool {
	if provider, ok := c.providers[game.PluginID]; ok {
		if matcher, ok := provider.(store.ProcessMatcher); ok {
			if pluginValue(c, game.PluginID, game.PluginID, func() bool { return matcher.MatchesProcess(game, processInfo(process)) }) {
				return true
			}
		}
	}
	return gameproc.Match(game, process)
}

func (c *App) runningProcessName(game *gamemodel.Game, process gameproc.Process) string {
	if provider, ok := c.providers[game.PluginID]; ok {
		if namer, ok := provider.(store.ProcessRunnerNamer); ok {
			if name := pluginValue(c, game.PluginID, game.PluginID, func() string { return namer.ProcessRunner(processInfo(process)) }); name != "" {
				return name
			}
		}
	}
	for _, argument := range process.Cmdline {
		if name := runner.RunnerNameFromPath(argument); name != "" {
			return name
		}
	}
	return ""
}

// processChecker feeds Deep Sleep with the same per-plugin rules used by
// GameRuntime, without the launcher knowing stores.
type processChecker struct{ core *App }

func (p processChecker) Running(game *gamemodel.Game) bool {
	for _, process := range gameproc.NewScanner().List() {
		if !process.Zombie && p.core.matchesProcess(game, process) {
			return true
		}
	}
	return false
}

func processInfo(process gameproc.Process) store.ProcessInfo {
	return store.ProcessInfo{PID: process.PID, Cmdline: process.Cmdline, Env: process.Env, Cwd: process.Cwd}
}

// compatibilityToolDirectories gathers Proton/Wine folders declared by the
// plugins, without the runner knowing Heroic or any other client.
func (c *App) compatibilityToolDirectories() []string {
	seen := make(map[string]bool)
	var directories []string
	for _, id := range c.providerIDs() {
		tools, ok := c.providers[id].(store.CompatibilityToolLocations)
		if !ok {
			continue
		}
		for _, directory := range tools.CompatibilityToolDirectories() {
			if directory == "" || seen[directory] {
				continue
			}
			seen[directory] = true
			directories = append(directories, directory)
		}
	}
	return directories
}

// runtimeLocations gathers the folders of every plugin that knows where the
// client keeps its libraries. No store ID is queried directly.
func (c *App) runtimeLocations() []store.RuntimeLocations {
	ids := make([]string, 0, len(c.providers))
	for id := range c.providers {
		ids = append(ids, id)
	}
	sort.Strings(ids)
	locations := make([]store.RuntimeLocations, 0, len(ids))
	for _, id := range ids {
		if typed, ok := c.providers[id].(store.RuntimeLocations); ok {
			locations = append(locations, typed)
		}
	}
	return locations
}

func (c *App) LaunchGame(ctx context.Context, game *gamemodel.Game) error {
	if game == nil {
		return fmt.Errorf("game is required")
	}
	if failure, disabled := c.pluginDisabled(game.PluginID); disabled {
		return fmt.Errorf("plugin %s is disabled: %s", game.PluginID, failure.Message)
	}
	options, err := c.LaunchOptions(ctx, game)
	if err != nil {
		return err
	}
	if err := c.applyCompatibility(game, &options); err != nil {
		return err
	}
	return c.launcher.LaunchWithOptions(game, options)
}

const launchOptionsPrefix = "launch.options."

func (c *App) LaunchOptions(ctx context.Context, game *gamemodel.Game) (launcher.Options, error) {
	var options launcher.Options
	if !c.allowsLocalLaunch(game) {
		return options, nil
	}
	raw, err := c.db.GetSetting(ctx, launchOptionsPrefix+game.ID)
	if errors.Is(err, database.ErrSettingNotFound) {
		return options, nil
	}
	if err != nil {
		return options, err
	}
	err = json.Unmarshal([]byte(raw), &options)
	if path, pathErr := filepath.EvalSymlinks(options.ProtonPath); options.ProtonPath != "" && pathErr == nil {
		options.ProtonPath = path
	}
	return options, err
}

// allowsLocalLaunch asks the plugin whether the source accepts its own options.
// Manual games belong to the Core and are always allowed.
func (c *App) allowsLocalLaunch(game *gamemodel.Game) bool {
	if game == nil {
		return false
	}
	if game.PluginID == manualPluginID {
		return true
	}
	provider, ok := c.providers[game.PluginID]
	if !ok {
		return false
	}
	local, ok := provider.(store.LocalLaunchProvider)
	return ok && local.AllowsLocalLaunch()
}

func (c *App) SaveLaunchOptions(ctx context.Context, id, directory string, arguments []string, runnerName, protonPath string) error {
	game, err := c.GetGame(ctx, id)
	if err != nil {
		return err
	}
	if !c.allowsLocalLaunch(game) {
		return errors.New("launch configuration belongs to the store client")
	}
	options, err := runner.Validate(game, directory, arguments, runnerName, protonPath)
	if err != nil {
		return err
	}
	if options.Runner != "auto" && wine.WindowsExecutable(game, c.installLocator(game)) == "" {
		return errors.New("this installation has no identified Windows executable")
	}
	raw, err := json.Marshal(options)
	if err != nil {
		return err
	}
	return c.db.SetSetting(ctx, launchOptionsPrefix+game.ID, string(raw))
}

// InstallGame asks the plugin for the exact command and lets the Core run it.
func (c *App) InstallGame(ctx context.Context, id string) error {
	return c.runLifecycle(ctx, id, "install", func(provider lifecycleProvider, game *gamemodel.Game) (string, []string, error) {
		return provider.InstallCommand(game)
	})
}

// UninstallGame asks the plugin for the exact command and lets the Core run it.
func (c *App) UninstallGame(ctx context.Context, id string) error {
	return c.runLifecycle(ctx, id, "uninstall", func(provider lifecycleProvider, game *gamemodel.Game) (string, []string, error) {
		return provider.UninstallCommand(game)
	})
}

type lifecycleProvider interface {
	InstallCommand(game *gamemodel.Game) (string, []string, error)
	UninstallCommand(game *gamemodel.Game) (string, []string, error)
}

func (c *App) runLifecycle(ctx context.Context, id, action string, command func(lifecycleProvider, *gamemodel.Game) (string, []string, error)) error {
	game, err := c.GetGame(ctx, id)
	if err != nil {
		return err
	}
	provider, ok := c.providers[game.PluginID]
	if !ok {
		return fmt.Errorf("no plugin registered for %s", game.Name)
	}
	lifecycle, ok := provider.(lifecycleProvider)
	if !ok {
		return fmt.Errorf("the %s source does not support %s", game.Name, action)
	}
	commandResult, err := pluginCall(c, game.PluginID, game.PluginID, func() (struct {
		program string
		args    []string
	}, error) {
		program, args, callErr := command(lifecycle, game)
		return struct {
			program string
			args    []string
		}{program, args}, callErr
	})
	if err != nil {
		return err
	}
	program, args := commandResult.program, commandResult.args
	if strings.TrimSpace(program) == "" {
		return fmt.Errorf("the plugin did not report how to %s %s", action, game.Name)
	}
	workingDirectory := ""
	if filepath.IsAbs(game.InstallDirectory) {
		workingDirectory = game.InstallDirectory
	}
	if output, err := runner.RunCommand(ctx, program, workingDirectory, args...); err != nil {
		message := strings.TrimSpace(output)
		if message == "" {
			return fmt.Errorf("%s %s: %w", action, game.Name, err)
		}
		return fmt.Errorf("%s %s: %w: %s", action, game.Name, err, message)
	}
	return nil
}
