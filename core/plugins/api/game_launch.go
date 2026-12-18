package pluginapi

import (
	"context"
	"encoding/json"
)

// LaunchCommand is the resolved command the Core will run, shown to the System
// UI for preview. Plugins change the saved values with GameLaunchAPI; the Core
// resolves the current source default each time it launches.
type LaunchCommand struct {
	Command     string            `json:"command"`
	Arguments   []string          `json:"arguments,omitempty"`
	Directory   string            `json:"directory,omitempty"`
	Environment map[string]string `json:"environment,omitempty"`
}

// GameLaunch is the saved launch configuration for one game. An empty Command
// means use the current default command from the game's source. The Core/System
// owns resolving and starting that command; plugins only read and edit it.
//
// Command is the optional shell-free command override (empty means use the
// source/default command). Game holds the saved standard launch fields
// (executable, arguments, working_directory, install_directory). Effective is
// the resolved command the Core would run now, read-only and best-effort.
type GameLaunch struct {
	Command   string                     `json:"command,omitempty"`
	Game      map[string]json.RawMessage `json:"game,omitempty"`
	Effective *LaunchCommand             `json:"effective,omitempty"`
}

// GameLaunchUpdate is the input to AddGameLaunch. Omitted parts stay unchanged.
// Command is a pointer so an omitted command keeps the saved override while an
// empty string clears it. A JSON null resets a field (SQL NULL in Game, key
// removal in a plugin namespace), matching AddGameData.
type GameLaunchUpdate struct {
	Command *string                    `json:"command,omitempty"`
	Game    map[string]json.RawMessage `json:"game,omitempty"`
}

// GameLaunchAPI is the launch-configuration half of the persisted game API
// injected into plugins that implement GameDataAPIConsumer. It never starts a
// process and does not expose LaunchGame.
type GameLaunchAPI interface {
	GetGameLaunch(ctx context.Context, gameID string) (GameLaunch, error)
	AddGameLaunch(ctx context.Context, gameID string, update GameLaunchUpdate) (GameLaunch, error)
}
