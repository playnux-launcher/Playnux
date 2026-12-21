package library

import (
	"context"
	"encoding/json"
	"errors"

	"github.com/playnux/core/database"
	gamemodel "github.com/playnux/core/game"
	"github.com/playnux/core/sources/contracts"
)

const (
	selectionSetting = "local.selected"
	manualSourceID   = "manual"
)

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
