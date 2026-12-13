package app

import (
	"context"
	"errors"
	"fmt"

	"github.com/playnux/core/api/system"
	"github.com/playnux/core/game"
	"github.com/playnux/core/plugins/builtin/manualgame"
	"github.com/playnux/core/sources/contracts"
)

// registeredGameCandidates exposes the candidates supplied by the platform
// source without making ManualGame depend on Linux or another OS provider.
type registeredGameCandidates struct {
	providers map[string]store.StoreProvider
}

func (s registeredGameCandidates) ListCandidates(context.Context) ([]manualgame.Candidate, error) {
	var result []manualgame.Candidate
	for _, provider := range s.providers {
		local, ok := provider.(store.LocalLibrary)
		if !ok {
			continue
		}
		for _, candidate := range local.Candidates() {
			if candidate == nil {
				continue
			}
			result = append(result, manualgame.Candidate{
				ID: candidate.GameID, Executable: candidate.Executable,
				Name: candidate.Name, Source: candidate.Source,
				Icon: candidate.Icon,
			})
		}
	}
	return result, nil
}

// ListGameCandidates returns platform-discovered games alongside their
// current library state. ManualGame owns the discovery contract; the library
// service supplies the persisted Added state.
func (c *App) ListGameCandidates(ctx context.Context) ([]system.LocalApp, error) {
	candidates, err := manualgame.ListCandidates(ctx, registeredGameCandidates{providers: c.providers})
	if err != nil {
		return nil, err
	}
	added := make(map[string]bool)
	for _, item := range c.libraryService.LocalApps(ctx) {
		added[item.ID] = item.Added
	}
	result := make([]system.LocalApp, 0, len(candidates))
	for _, candidate := range candidates {
		result = append(result, system.LocalApp{
			ID: candidate.ID, Executable: candidate.Executable, Name: candidate.Name,
			Source: candidate.Source, Icon: candidate.Icon, Added: added[candidate.ID],
			Running: candidate.Running,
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
