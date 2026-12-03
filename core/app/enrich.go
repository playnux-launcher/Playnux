package app

import (
	"context"
	"slices"

	"github.com/playnux/core/metadata"
	"github.com/playnux/core/models"
)

// EnrichGame busca metadados no IGDB/SteamGridDB e os persiste. A UI chama sob
// demanda para não gastar cota nem atrasar a sincronização das lojas.
func (c *App) EnrichGame(ctx context.Context, id string) (*models.Game, error) {
	policy, err := c.MetadataPolicy(ctx)
	if err != nil {
		return nil, err
	}
	return c.EnrichGameUsingPolicy(ctx, id, policy)
}

func (c *App) EnrichGameUsingPolicy(ctx context.Context, id string, policy MetadataPolicy) (*models.Game, error) {
	if err := validateMetadataPolicy(policy); err != nil {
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

// MetadataConfigured informa se há ao menos uma chave de metadados no ambiente.
func (c *App) MetadataConfigured() bool {
	c.metadataMu.Lock()
	defer c.metadataMu.Unlock()
	return c.metadata != nil && c.metadata.Configured()
}
