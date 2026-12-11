package app

import (
	"context"
	"encoding/json"
	"fmt"
	"slices"
	"strings"

	"github.com/playnux/core/models"
	"github.com/playnux/core/store"
)

func (c *App) ListGames(ctx context.Context, filter string) ([]*models.Game, error) {
	games, err := c.db.ListGames(ctx, filter, 2000)
	if err != nil {
		return nil, err
	}
	games = c.filterLibraryImports(ctx, games)
	return c.applyLibraryView(games), nil
}

func (c *App) SearchGames(ctx context.Context, query string) ([]*models.Game, error) {
	query = strings.TrimSpace(query)
	if query == "" {
		return c.ListGames(ctx, "all")
	}
	games, err := c.db.SearchGames(ctx, query, 200)
	if err != nil {
		return nil, err
	}
	games = c.filterLibraryImports(ctx, games)
	return c.applyLibraryView(games), nil
}

func (c *App) filterLibraryImports(ctx context.Context, games []*models.Game) []*models.Game {
	synced := c.syncedLibraries(ctx)
	return slices.DeleteFunc(games, func(game *models.Game) bool {
		provider, registered := c.providers[game.PluginID]
		if registered {
			if classifier, ok := provider.(store.LibraryClassifier); ok && classifier.IsLibraryExtra(game) {
				return true
			}
			if checker, ok := provider.(store.UnresolvedImportChecker); ok && c.unresolvedImport(ctx, checker, game) {
				return true
			}
		}
		playable, authoritative := synced[game.PluginID]
		return authoritative && !game.IsInstalled && !game.IsCustomGame && !playable[game.GameID]
	})
}

// syncedLibraries loads the authoritative set of each store that declares a
// full sync. Stores without a recorded sync filter nothing.
func (c *App) syncedLibraries(ctx context.Context) map[string]map[string]bool {
	result := make(map[string]map[string]bool)
	for id, provider := range c.providers {
		if _, ok := provider.(store.FullLibraryProvider); !ok {
			continue
		}
		raw, err := c.db.GetSetting(ctx, settingLibrarySyncPrefix+id)
		if err != nil {
			continue
		}
		var ids map[string]bool
		if json.Unmarshal([]byte(raw), &ids) == nil {
			result[id] = ids
		}
	}
	return result
}

func (c *App) unresolvedImport(ctx context.Context, checker store.UnresolvedImportChecker, game *models.Game) bool {
	if !checker.IsUnresolvedImport(game) {
		return false
	}
	metadata, err := c.db.StoreMetadata(ctx, game.PluginID, game.GameID)
	return err == nil && (metadata == nil || metadata.Name == "")
}

func (c *App) GetGame(ctx context.Context, id string) (*models.Game, error) {
	if strings.TrimSpace(id) == "" {
		return nil, fmt.Errorf("empty game id")
	}
	game, err := c.db.GetGame(ctx, id)
	if err != nil {
		return nil, err
	}
	return c.withVariants(ctx, game), nil
}

// RecordGameSession persists playtime detected by the local process monitor.
func (c *App) RecordGameSession(ctx context.Context, id string, seconds uint64, newSession bool) error {
	return c.db.RecordGameSession(ctx, id, seconds, newSession)
}
