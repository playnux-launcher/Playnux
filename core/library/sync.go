package library

import (
	"context"
	"encoding/json"

	gamemodel "github.com/playnux/core/game"
	"github.com/playnux/core/sources/contracts"
)

const syncedSettingPrefix = "library.synced."

// RememberSyncedSource stores the last complete game ID set when the source
// declares its sync authoritative.
func (s *Service) RememberSyncedSource(ctx context.Context, sourceID string, games []*gamemodel.Game, syncErr error) ([]*gamemodel.Game, error) {
	if syncErr != nil {
		return games, syncErr
	}
	provider, ok := s.providers[sourceID]
	if !ok {
		return games, nil
	}
	if _, ok := provider.(store.FullLibraryProvider); !ok {
		return games, nil
	}
	synced := make(map[string]bool, len(games))
	for _, game := range games {
		synced[game.GameID] = true
	}
	raw, err := json.Marshal(synced)
	if err != nil {
		return games, err
	}
	return games, s.db.SetSetting(ctx, syncedSettingPrefix+sourceID, string(raw))
}
