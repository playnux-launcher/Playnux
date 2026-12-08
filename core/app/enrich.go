package app

import (
	"context"
	"slices"

	"github.com/playnux/core/metadata"
	"github.com/playnux/core/models"
)

// EnrichGame fetches metadata from IGDB/SteamGridDB and persists it. The UI
// calls it on demand so no quota is spent and store sync is not delayed.
func (c *App) EnrichGame(ctx context.Context, id string) (*models.Game, error) {
	policy, err := c.MetadataPolicy(ctx)
	if err != nil {
		return nil, err
	}
	return c.EnrichGameUsingPolicy(ctx, id, policy)
}

func (c *App) EnrichGameUsingPolicy(ctx context.Context, id string, policy MetadataPolicy) (*models.Game, error) {
	if err := c.validateMetadataPolicy(policy); err != nil {
		return nil, err
	}
	c.metadataMu.Lock()
	service := c.metadata
	c.metadataMu.Unlock()

	c.downloadMu.Lock()
	defer c.downloadMu.Unlock()
	game, err := c.db.GetGame(ctx, id)
	if err != nil {
		return nil, err
	}
	before := *game
	var official *models.Game
	if slices.Contains(policy.Sources, metadata.SourceStore) {
		official, err = c.db.StoreMetadata(ctx, game.PluginID, game.GameID)
		if err != nil {
			return nil, err
		}
	}
	if err := service.EnrichPrioritized(ctx, game, official, policy.Sources, policy.Mode); err != nil {
		return nil, err
	}
	c.artwork.CacheProviderArtwork(ctx, before, game)
	if err := c.db.UpdateGameMetadata(ctx, game); err != nil {
		return nil, err
	}
	return c.db.GetGame(ctx, id)
}

// MetadataConfigured reports whether at least one metadata key is in the environment.
func (c *App) MetadataConfigured() bool {
	c.metadataMu.Lock()
	defer c.metadataMu.Unlock()
	return c.metadata != nil && c.metadata.Configured()
}
