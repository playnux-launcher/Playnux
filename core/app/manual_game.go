package app

import (
	"context"
	"errors"
	"fmt"

	"github.com/playnux/core/api/system"
	"github.com/playnux/core/game"
	"github.com/playnux/core/library/manualgame"
	"github.com/playnux/core/sources/contracts"
)

// ListGameCandidates scans the local source once and annotates those results
// with their persisted library state.
func (c *App) ListGameCandidates(ctx context.Context) ([]system.LocalApp, error) {
	var candidates []*game.Game
	for _, provider := range c.providers {
		local, ok := provider.(store.LocalLibrary)
		if ok {
			candidates = local.Candidates()
			break
		}
	}
	apps, err := c.libraryService.AnnotateLocalApps(ctx, candidates)
	if err != nil {
		return nil, err
	}
	result := make([]system.LocalApp, 0, len(apps))
	for _, app := range apps {
		result = append(result, system.LocalApp{
			ID: app.ID, Executable: app.Executable, Name: app.Name,
			Source: app.Source, Icon: app.Icon, Added: app.Added, Running: app.Running,
		})
	}
	return result, nil
}

// AddGame is the single System API write for both selected system candidates
// and a manually configured executable.
func (c *App) AddGame(ctx context.Context, request system.AddGameRequest) ([]*game.Game, error) {
	if request.Manual != nil && len(request.CandidateIDs) > 0 {
		return nil, errors.New("choose manual game details or local candidates, not both")
	}
	if request.Manual != nil {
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
	if len(request.CandidateIDs) == 0 {
		return nil, fmt.Errorf("select at least one game to add")
	}
	sourceID, err := c.libraryService.AddLocalApps(ctx, request.CandidateIDs)
	if err != nil {
		return nil, err
	}
	return c.SyncStore(ctx, sourceID)
}
