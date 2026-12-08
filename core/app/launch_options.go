package app

import (
	"context"
	"encoding/json"
	"errors"
	"path/filepath"

	"github.com/playnux/core/database"
	"github.com/playnux/core/models"
	"github.com/playnux/core/runner"
	"github.com/playnux/core/runner/launcher"
	"github.com/playnux/core/runner/wine"
	"github.com/playnux/core/store"
)

const launchOptionsPrefix = "launch.options."

func (c *App) LaunchOptions(ctx context.Context, game *models.Game) (launcher.Options, error) {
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
func (c *App) allowsLocalLaunch(game *models.Game) bool {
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
