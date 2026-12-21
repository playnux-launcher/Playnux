package app

import (
	"context"
	"fmt"

	"github.com/playnux/core/api/system"
	"github.com/playnux/core/game"
	"github.com/playnux/core/library/manualgame"
)

// AddGame adds a manually configured executable. Source candidates are owned
// by the source plugin's declared actions.
func (c *App) AddGame(ctx context.Context, request system.AddGameRequest) ([]*game.Game, error) {
	if request.Manual == nil {
		return nil, fmt.Errorf("manual game details are required")
	}
	input := manualgame.Input{
		Name: request.Manual.Name, Executable: request.Manual.Executable,
		LaunchMode: string(request.Manual.LaunchMode), Command: request.Manual.Command,
		Arguments: request.Manual.Arguments, WorkingDirectory: request.Manual.WorkingDirectory,
	}
	if input.LaunchMode == string(system.LaunchModeAutomatic) {
		input.LaunchMode = manualgame.LaunchAutomatic
	}
	prepared, err := manualgame.Build(input)
	if err != nil {
		return nil, err
	}
	added, err := c.libraryService.AddGame(ctx, prepared)
	if err != nil {
		return nil, err
	}
	c.queueCompatibilityRefreshes(ctx, []*game.Game{added})
	return []*game.Game{added}, nil
}
