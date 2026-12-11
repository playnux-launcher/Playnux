package app

import (
	"context"
	"fmt"
	"os/exec"
	"path/filepath"
	"strings"

	"github.com/playnux/core/models"
)

// InstallGame asks the plugin for the exact command and lets the Core run it.
func (c *App) InstallGame(ctx context.Context, id string) error {
	return c.runLifecycle(ctx, id, "install", func(provider lifecycleProvider, game *models.Game) (string, []string, error) {
		return provider.InstallCommand(game)
	})
}

// UninstallGame asks the plugin for the exact command and lets the Core run it.
func (c *App) UninstallGame(ctx context.Context, id string) error {
	return c.runLifecycle(ctx, id, "uninstall", func(provider lifecycleProvider, game *models.Game) (string, []string, error) {
		return provider.UninstallCommand(game)
	})
}

type lifecycleProvider interface {
	InstallCommand(game *models.Game) (string, []string, error)
	UninstallCommand(game *models.Game) (string, []string, error)
}

func (c *App) runLifecycle(ctx context.Context, id, action string, command func(lifecycleProvider, *models.Game) (string, []string, error)) error {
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
	cmd := exec.CommandContext(ctx, program, args...)
	if filepath.IsAbs(game.InstallDirectory) {
		cmd.Dir = game.InstallDirectory
	}
	if output, err := cmd.CombinedOutput(); err != nil {
		message := strings.TrimSpace(string(output))
		if message == "" {
			return fmt.Errorf("%s %s: %w", action, game.Name, err)
		}
		return fmt.Errorf("%s %s: %w: %s", action, game.Name, err, message)
	}
	return nil
}
