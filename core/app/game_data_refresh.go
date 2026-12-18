package app

import (
	"context"
	"errors"

	"github.com/playnux/core/database"
	gamemodel "github.com/playnux/core/game"
	"github.com/playnux/core/plugins/api"
)

// queueCompatibilityRefreshes schedules background lookups for games that do
// not have a snapshot in a configured compatibility plugin yet (for example a
// freshly imported library). It only enqueues work: the read path and the
// import call never wait for network requests. Refresh errors are logged by the
// worker and never disable the plugin.
func (c *App) queueCompatibilityRefreshes(ctx context.Context, games []*gamemodel.Game) {
	if len(games) == 0 {
		return
	}
	for _, manifest := range c.plugins.Manifests() {
		if manifest.Kind != pluginapi.KindCompatibility {
			continue
		}
		if _, disabled := c.pluginDisabled(manifest.ID); disabled {
			continue
		}
		if !c.configuredPlugin(manifest.ID) {
			continue
		}
		if _, ok := c.gameDataRefresher(manifest.ID); !ok {
			continue
		}
		for _, game := range games {
			if game == nil || game.ID == "" {
				continue
			}
			if _, err := c.db.PluginGameData(ctx, manifest.ID, game.ID); !errors.Is(err, database.ErrPluginDataNotFound) {
				continue
			}
			c.queueGameDataRefresh(manifest.ID, game.ID)
		}
	}
}

// QueueGameCompatibilityRefresh schedules background lookups for one game
// when configured compatibility plugins do not have a snapshot for it yet.
// The System calls this when a game's details are opened, so existing games
// from before the plugin was installed get their compatibility data without
// blocking the read. Errors are ignored here; the worker reports failures.
func (c *App) QueueGameCompatibilityRefresh(ctx context.Context, gameID string) {
	if c == nil || gameID == "" {
		return
	}
	game, err := c.db.GetGame(ctx, gameID)
	if err != nil || game == nil {
		return
	}
	c.queueCompatibilityRefreshes(ctx, []*gamemodel.Game{game})
}
