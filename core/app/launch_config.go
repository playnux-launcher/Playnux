package app

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"strings"

	"github.com/playnux/core/database"
	gamemodel "github.com/playnux/core/game"
	coreplugins "github.com/playnux/core/plugins"
	pluginapi "github.com/playnux/core/plugins/api"
	"github.com/playnux/core/runner/launcher"
)

const launchCommandPrefix = "launch.command."

func launchCommandKey(game *gamemodel.Game, kind string) string {
	externalID := game.GameID
	if externalID == "" {
		externalID = game.ID
	}
	identity := game.PluginID + "\x00" + externalID
	sum := sha256.Sum256([]byte(identity))
	return launchCommandPrefix + kind + "." + hex.EncodeToString(sum[:])
}

// SaveLaunchCommand stores an optional shell-free command override. Clearing
// it makes the next resolution ask the game's source for its current command.
func (c *App) SaveLaunchCommand(ctx context.Context, gameID, command string) error {
	_, err := c.AddGameLaunch(ctx, gameID, pluginapi.GameLaunchUpdate{Command: &command})
	return err
}

// launchGameFields are the standard game properties that belong to the saved
// launch configuration exposed by GetGameLaunch/AddGameLaunch.
var launchGameFields = map[string]bool{
	"executable":        true,
	"arguments":         true,
	"working_directory": true,
	"install_directory": true,
}

// GetGameLaunch returns the saved launch configuration for a game. It only
// reads persisted preferences; it does not prepare or start a process.
func (c *App) GetGameLaunch(ctx context.Context, gameID string) (pluginapi.GameLaunch, error) {
	game, err := c.GetGame(ctx, gameID)
	if err != nil {
		return pluginapi.GameLaunch{}, err
	}
	command, err := c.savedLaunchCommand(ctx, game)
	if err != nil {
		return pluginapi.GameLaunch{}, err
	}
	encoded, err := coreplugins.EncodeGame(game)
	if err != nil {
		return pluginapi.GameLaunch{}, err
	}
	view := pluginapi.GameLaunch{Command: command, Game: make(map[string]json.RawMessage)}
	for key := range launchGameFields {
		if value, ok := encoded[key]; ok {
			view.Game[key] = append(json.RawMessage(nil), value...)
		}
	}
	return view, nil
}

// AddGameLaunch applies a partial update to saved launch configuration: the
// optional command override and standard launch fields. It never starts a game.
func (c *App) AddGameLaunch(ctx context.Context, gameID string, update pluginapi.GameLaunchUpdate) (pluginapi.GameLaunch, error) {
	game, err := c.GetGame(ctx, gameID)
	if err != nil {
		return pluginapi.GameLaunch{}, err
	}
	for key, value := range update.Game {
		if !launchGameFields[key] {
			return pluginapi.GameLaunch{}, fmt.Errorf("unknown or non-launch game field %q", key)
		}
		if !json.Valid(value) {
			return pluginapi.GameLaunch{}, fmt.Errorf("invalid JSON for launch game field %q", key)
		}
	}
	if update.Command != nil {
		command := strings.TrimSpace(*update.Command)
		if command != "" {
			if _, err := launcher.ParseCommandLine(command); err != nil {
				return pluginapi.GameLaunch{}, err
			}
		}
		if err := c.db.SetSetting(ctx, launchCommandKey(game, "override"), command); err != nil {
			return pluginapi.GameLaunch{}, err
		}
	}
	if len(update.Game) > 0 {
		if err := c.updatePluginGameFields(ctx, gameID, update.Game); err != nil {
			return pluginapi.GameLaunch{}, err
		}
	}
	return c.GetGameLaunch(ctx, gameID)
}

// savedLaunchCommand reads the saved override and recognizes the legacy
// library-row key without changing storage on a read.
func (c *App) savedLaunchCommand(ctx context.Context, game *gamemodel.Game) (string, error) {
	command, err := c.db.GetSetting(ctx, launchCommandKey(game, "override"))
	if errors.Is(err, database.ErrSettingNotFound) {
		legacy, legacyErr := c.db.GetSetting(ctx, launchCommandPrefix+game.ID)
		if legacyErr == nil {
			return strings.TrimSpace(legacy), nil
		}
		if legacyErr != nil && !errors.Is(legacyErr, database.ErrSettingNotFound) {
			return "", legacyErr
		}
		return "", nil
	}
	if err != nil {
		return "", err
	}
	return strings.TrimSpace(command), nil
}
