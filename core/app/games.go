package app

import (
	"context"
	"encoding/json"
	"fmt"
	"slices"
	"strings"

	"github.com/playnux/core/models"
	"github.com/playnux/core/store/builtins/epic"
	"github.com/playnux/core/store/builtins/gog"
	"github.com/playnux/core/store/builtins/linux"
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
	var playable map[string]bool
	if raw, err := c.db.GetSetting(ctx, settingEpicPlayable); err == nil {
		_ = json.Unmarshal([]byte(raw), &playable)
	}
	return slices.DeleteFunc(games, func(game *models.Game) bool {
		return linux.IsImportedLibraryTool(game) || epic.IsLibraryExtra(game) ||
			gog.IsLibraryExtra(game) || c.unresolvedEpicImport(ctx, game) ||
			(playable != nil && game.PluginID == "epic" && !game.IsInstalled && !game.IsCustomGame && !playable[game.GameID])
	})
}

func (c *App) unresolvedEpicImport(ctx context.Context, game *models.Game) bool {
	if !epic.IsUnresolvedImport(game) {
		return false
	}
	metadata, err := c.db.StoreMetadata(ctx, game.PluginID, game.GameID)
	return err == nil && (metadata == nil || metadata.Name == "")
}

func (c *App) GetGame(ctx context.Context, id string) (*models.Game, error) {
	if strings.TrimSpace(id) == "" {
		return nil, fmt.Errorf("id do jogo vazio")
	}
	game, err := c.db.GetGame(ctx, id)
	if err != nil {
		return nil, err
	}
	return c.withVariants(ctx, game), nil
}
