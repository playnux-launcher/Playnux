package app

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"time"

	"github.com/playnux/core/pluginapi"
)

const (
	compatibilityCacheKey   = "playnux.compatibility.lookup.v1"
	compatibilityRetryDelay = 30 * time.Minute
)

// A plugin opts in when its reports can be reused between app sessions.
type compatibilityCachePolicy interface {
	CompatibilityCacheTTL() time.Duration
}

type compatibilityPluginPanic struct{ value any }

func (e compatibilityPluginPanic) Error() string { return fmt.Sprintf("plugin crashed: %v", e.value) }

func safeCompatibilityLookup(plugin pluginapi.CompatibilityPlugin, ctx context.Context, game pluginapi.GameRef) (values map[string]any, err error) {
	defer func() {
		if recovered := recover(); recovered != nil {
			err = compatibilityPluginPanic{value: recovered}
		}
	}()
	return plugin.Lookup(ctx, game)
}

type cachedCompatibility struct {
	Version    string         `json:"version"`
	Game       [32]byte       `json:"game"`
	CheckedAt  time.Time      `json:"checked_at"`
	RetryAfter time.Time      `json:"retry_after,omitempty"`
	Values     map[string]any `json:"values"`
}

func (c *App) lookupCompatibility(
	ctx context.Context, plugin pluginapi.CompatibilityPlugin, manifest pluginapi.Manifest, game pluginapi.GameRef,
) (values map[string]any, checkedAt *time.Time, stale bool, err error) {
	policy, ok := plugin.(compatibilityCachePolicy)
	if !ok || policy.CompatibilityCacheTTL() <= 0 {
		values, err = safeCompatibilityLookup(plugin, ctx, game)
		return values, nil, false, err
	}
	gameJSON, _ := json.Marshal(game)
	fingerprint := sha256.Sum256(gameJSON)
	now := time.Now()
	raw, _ := c.db.GetPluginData(ctx, manifest.ID, string(pluginapi.EntityGame), game.ID, compatibilityCacheKey)
	var cached cachedCompatibility
	valid := json.Unmarshal(raw, &cached) == nil && cached.Version == manifest.Version &&
		cached.Game == fingerprint && !cached.CheckedAt.IsZero()
	if !valid {
		cached = cachedCompatibility{Version: manifest.Version, Game: fingerprint}
		values, err = c.refreshCompatibility(ctx, plugin, manifest, game, cached)
		if err != nil {
			return nil, nil, false, err
		}
		return values, &now, false, nil
	}
	expired := !now.Before(cached.CheckedAt.Add(policy.CompatibilityCacheTTL()))
	if expired && !now.Before(cached.RetryAfter) {
		key := manifest.ID + "\x00" + game.ID
		if _, refreshing := c.compatibilityRefreshes.LoadOrStore(key, struct{}{}); !refreshing {
			// Expired data is usable immediately. Keep the bounded refresh alive
			// when the theme switches to another game or closes its panel.
			go func() {
				defer c.compatibilityRefreshes.Delete(key)
				refreshCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 20*time.Second)
				defer cancel()
				_, _ = c.refreshCompatibility(refreshCtx, plugin, manifest, game, cached)
			}()
		}
	}
	return cached.Values, &cached.CheckedAt, expired, nil
}

func (c *App) refreshCompatibility(
	ctx context.Context, plugin pluginapi.CompatibilityPlugin, manifest pluginapi.Manifest, game pluginapi.GameRef,
	cached cachedCompatibility,
) (map[string]any, error) {
	values, err := safeCompatibilityLookup(plugin, ctx, game)
	if err != nil {
		c.disablePlugin(manifest.ID, manifest.Name, err)
		if !cached.CheckedAt.IsZero() {
			cached.RetryAfter = time.Now().Add(compatibilityRetryDelay)
			writeCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), time.Second)
			defer cancel()
			c.saveCompatibility(writeCtx, manifest.ID, game.ID, cached)
		}
		return nil, err
	}

	// Save declared public game fields only, including a successful empty result.
	public := make(map[string]any)
	for _, field := range manifest.DataFields {
		if value, exists := values[field.Key]; exists && field.Entity == pluginapi.EntityGame {
			public[field.Key] = value
		}
	}
	cached.CheckedAt = time.Now()
	cached.RetryAfter = time.Time{}
	cached.Values = public
	c.saveCompatibility(ctx, manifest.ID, game.ID, cached)
	return public, nil
}

func (c *App) saveCompatibility(ctx context.Context, pluginID, gameID string, cached cachedCompatibility) {
	data, err := json.Marshal(cached)
	if err == nil {
		// The live lookup still works if persistence is temporarily unavailable.
		_ = c.db.PutPluginData(ctx, pluginID, string(pluginapi.EntityGame), gameID, compatibilityCacheKey, data)
	}
}
