package library

import (
	"context"
	"encoding/json"
	"errors"
	"strings"

	"github.com/playnux/core/database"
	gamemodel "github.com/playnux/core/game"
	"github.com/playnux/core/sources/contracts"
)

const (
	selectionSetting = "local.selected"
	manualSourceID   = "manual"
)

type LocalApp struct {
	ID         string
	Executable string
	Name       string
	Source     string
	Icon       string
	Added      bool
	Running    bool
}

// AnnotateLocalApps marks candidates already discovered by the local source with
// their persisted library state. Discovery stays with the source and happens once.
func (s *Service) AnnotateLocalApps(ctx context.Context, candidates []*gamemodel.Game) ([]LocalApp, error) {
	existing := make(map[string]bool)
	games, err := s.db.ListGames(ctx, "all", 5000)
	if err != nil {
		return nil, err
	}
	for _, game := range games {
		existing[game.GameID] = true
	}
	apps := make([]LocalApp, 0, len(candidates))
	for _, game := range candidates {
		if game == nil {
			continue
		}
		apps = append(apps, LocalApp{
			ID: game.GameID, Executable: game.Executable, Name: game.Name,
			Source: game.Source, Icon: game.Icon, Added: existing[game.GameID],
		})
	}
	return apps, nil
}

// AddLocalApps records the selected candidates and returns their source ID;
// app orchestrates the source sync after this state is saved.
func (s *Service) AddLocalApps(ctx context.Context, ids []string) (string, error) {
	local, storeID := s.localLibrary()
	if local == nil {
		return "", errors.New("system game source is not registered")
	}
	selection := append([]string(nil), local.Selection()...)
	seen := make(map[string]bool, len(selection))
	for _, id := range selection {
		seen[id] = true
	}
	for _, id := range ids {
		id = strings.TrimSpace(id)
		if id == "" || seen[id] {
			continue
		}
		seen[id] = true
		selection = append(selection, id)
	}
	if err := s.saveSelection(ctx, selection); err != nil {
		return "", err
	}
	local.SetSelection(selection)
	return storeID, nil
}

func (s *Service) loadSelection(ctx context.Context) error {
	local, storeID := s.localLibrary()
	if local == nil {
		return nil
	}
	raw, err := s.db.GetSetting(ctx, selectionSetting)
	if err != nil && !errors.Is(err, database.ErrSettingNotFound) {
		return err
	}
	var selection []string
	if err == nil && json.Unmarshal([]byte(raw), &selection) == nil {
		local.SetSelection(selection)
	}

	games, err := s.db.ListGames(ctx, "all", 5000)
	if err != nil {
		return err
	}
	legacy := make(map[string]*gamemodel.Game)
	for _, game := range games {
		if game.PluginID == storeID && !game.IsInstalled {
			legacy[game.GameID] = game
		}
	}
	if len(legacy) == 0 {
		return nil
	}
	var repaired []*gamemodel.Game
	for _, candidate := range local.Candidates() {
		if game := legacy[candidate.GameID]; game != nil {
			game.IsInstalled = true
			game.Executable, game.Arguments = candidate.Executable, candidate.Arguments
			repaired = append(repaired, game)
		}
	}
	return s.db.UpsertGames(ctx, repaired)
}

func (s *Service) saveSelection(ctx context.Context, selection []string) error {
	raw, err := json.Marshal(selection)
	if err != nil {
		return err
	}
	return s.db.SetSetting(ctx, selectionSetting, string(raw))
}

func (s *Service) localLibrary() (store.LocalLibrary, string) {
	for id, provider := range s.providers {
		if local, ok := provider.(store.LocalLibrary); ok {
			return local, id
		}
	}
	return nil, ""
}
