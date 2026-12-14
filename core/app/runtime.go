package app

import (
	"context"
	"fmt"
	gamemodel "github.com/playnux/core/game"
	pluginapi "github.com/playnux/core/plugins/api"
	"github.com/playnux/core/runner"
	"github.com/playnux/core/runner/gameproc"
	"github.com/playnux/core/runner/launcher"
	"path/filepath"
	"strings"

	"github.com/playnux/core/sources/contracts"
)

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

// processChecker feeds Deep Sleep with the same per-plugin rules used by the
// launcher, without the launcher knowing stores.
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

func (c *App) LaunchGame(ctx context.Context, game *gamemodel.Game) error {
	if game == nil {
		return fmt.Errorf("game is required")
	}
	if failure, disabled := c.pluginDisabled(game.PluginID); disabled {
		return fmt.Errorf("plugin %s is disabled: %s", game.PluginID, failure.Message)
	}
	command, err := c.launchCommand(ctx, game)
	if err != nil {
		return err
	}
	return c.launcher.LaunchWithOptions(game, launcher.Options{
		Command: command.Command, CommandArgs: command.Arguments,
		Directory: command.Directory, Environment: command.Environment,
	})
}

// GetLaunchCommand previews the exact invocation selected for the game. An
// empty saved override uses the current command supplied by the game's source.
func (c *App) GetLaunchCommand(ctx context.Context, id string) (pluginapi.LaunchCommand, error) {
	game, err := c.GetGame(ctx, id)
	if err != nil {
		return pluginapi.LaunchCommand{}, err
	}
	return c.launchCommand(ctx, game)
}

func (c *App) launchCommand(ctx context.Context, game *gamemodel.Game) (pluginapi.LaunchCommand, error) {
	// An explicit override wins without asking the source. When it is cleared,
	// resolve the source command again so a refreshed Steam/library command is
	// used instead of a stale copy saved by Playnux.
	override, err := c.savedLaunchCommand(ctx, game)
	if err != nil {
		return pluginapi.LaunchCommand{}, err
	}
	if override != "" {
		argv, err := launcher.ParseCommandLine(override)
		if err != nil {
			return pluginapi.LaunchCommand{}, err
		}
		return pluginapi.LaunchCommand{Command: argv[0], Arguments: argv[1:], Directory: game.WorkingDirectory}, nil
	}
	command, args, err := c.defaultLaunchCommand(game)
	if err != nil {
		return pluginapi.LaunchCommand{}, err
	}
	if command == game.Executable {
		args = append(append([]string(nil), game.Arguments...), args...)
	}
	return pluginapi.LaunchCommand{Command: command, Arguments: args, Directory: game.WorkingDirectory}, nil
}

func (c *App) defaultLaunchCommand(game *gamemodel.Game) (string, []string, error) {
	if game == nil {
		return "", nil, fmt.Errorf("game is required")
	}
	if provider := c.providers[game.PluginID]; provider != nil {
		command, args, err := provider.LaunchCommand(game)
		if err != nil {
			return "", nil, err
		}
		if command != "" {
			return command, args, nil
		}
	}
	if strings.TrimSpace(game.Executable) != "" {
		return game.Executable, nil, nil
	}
	return "", nil, fmt.Errorf("no default launch command for %s", game.Name)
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
