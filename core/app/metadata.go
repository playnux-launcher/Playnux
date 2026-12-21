package app

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"

	"github.com/playnux/core/api/system"
	"github.com/playnux/core/database"
	gamemodel "github.com/playnux/core/game"
	"github.com/playnux/core/metadata"
	"github.com/playnux/core/plugins/api"
)

func (c *App) configuredPlugin(id string) bool {
	c.metadataMu.Lock()
	defer c.metadataMu.Unlock()
	return c.configured[id]
}

// EnrichGame runs the saved source order for a single game.
func (c *App) EnrichGame(ctx context.Context, id string) (*gamemodel.Game, error) {
	policy, err := c.MetadataPolicy(ctx)
	if err != nil {
		return nil, err
	}
	return c.EnrichGameUsingPolicy(ctx, id, policy)
}

// SyncGameMetadata is the unified metadata entry point used by the System UI.
// An empty policy uses the saved source order; a supplied policy applies the
// requested priority, missing/all mode and sources.
func (c *App) SyncGameMetadata(ctx context.Context, id string, policy MetadataPolicy) (*gamemodel.Game, error) {
	if strings.TrimSpace(policy.Mode) == "" && len(policy.Sources) == 0 {
		return c.EnrichGame(ctx, id)
	}
	return c.EnrichGameUsingPolicy(ctx, id, policy)
}

// EnrichGameUsingPolicy is the stable application entry point. The metadata
// package owns priority and field rules; App adapts plugin calls to its runtime.
func (c *App) EnrichGameUsingPolicy(ctx context.Context, id string, policy MetadataPolicy) (*gamemodel.Game, error) {
	if err := c.validateMetadataPolicy(policy); err != nil {
		return nil, err
	}
	return c.metadataService.EnrichGame(ctx, id, metadata.Policy{Sources: policy.Sources, Mode: policy.Mode})
}

func (c *App) refreshMetadataSource(ctx context.Context, source, gameID string, missing []string, nameChoice *metadata.NameChoice) error {
	registered, ok := c.plugins.Get(source)
	if !ok || !c.configuredPlugin(source) {
		return nil
	}
	if _, disabled := c.pluginDisabled(source); disabled {
		return nil
	}
	refresher, ok := c.gameDataRefresher(source)
	if !ok {
		return nil
	}
	manifest := registered.Manifest()
	declared := make(map[string]bool, len(missing))
	for _, field := range manifest.DataFields {
		if field.Entity == pluginapi.EntityGame {
			declared[field.Key] = true
		}
	}
	providesMissing := false
	for _, field := range missing {
		if declared[field] {
			providesMissing = true
			break
		}
	}
	if !providesMissing {
		return nil
	}

	callCtx := metadata.WithMissingOnlyUpdate(ctx, nameChoice)
	err := callMetadataRefresher(c, source, manifest.Name, refresher, callCtx, gameID)
	if err != nil {
		return err
	}
	return nil
}

func callMetadataRefresher(c *App, id, name string, refresher pluginapi.GameDataRefresher, ctx context.Context, gameID string) (err error) {
	defer func() {
		if recovered := recover(); recovered != nil {
			err = fmt.Errorf("plugin panic: %v", recovered)
			c.disablePlugin(id, name, err)
		}
	}()
	err = refresher.RefreshGameData(ctx, gameID)
	if errors.Is(err, pluginapi.ErrMetadataNotFound) {
		return nil
	}
	if errors.Is(err, pluginapi.ErrArtworkRejected) {
		return err
	}
	if err != nil {
		c.disablePlugin(id, name, err)
	}
	return err
}

// The expiry worker uses the same panic boundary but owns its own failure
// handling, so it calls a refresher without the interactive metadata adapter.
func callGameDataRefresher(ctx context.Context, refresher pluginapi.GameDataRefresher, gameID string) (err error) {
	defer func() {
		if recovered := recover(); recovered != nil {
			err = fmt.Errorf("plugin panic: %v", recovered)
		}
	}()
	return refresher.RefreshGameData(ctx, gameID)
}

// Keep the shared update semantics in metadata while preserving helpers used
// by GameDataAPI's missing-only writes.
func gameFieldPresent(raw json.RawMessage) bool { return metadata.FieldPresent(raw) }
func metadataValuePresent(key string, raw json.RawMessage) bool {
	return metadata.ValuePresent(key, raw)
}

// MetadataConfigured reports whether at least one metadata plugin has valid
// credentials.
func (c *App) MetadataConfigured() bool {
	c.metadataMu.Lock()
	defer c.metadataMu.Unlock()
	for _, manifest := range c.plugins.Manifests() {
		if manifest.Kind == pluginapi.KindMetadata && c.configured[manifest.ID] {
			if _, disabled := c.pluginDisabled(manifest.ID); !disabled {
				return true
			}
		}
	}
	return false
}

// MetadataStatus reports the configured, enabled metadata sources for the UI.
func (c *App) GetMetadataStatus(context.Context) (system.MetadataStatus, error) {
	status := system.MetadataStatus{Sources: []string{}}
	c.metadataMu.Lock()
	defer c.metadataMu.Unlock()
	for _, manifest := range c.plugins.Manifests() {
		if manifest.Kind == pluginapi.KindMetadata && c.configured[manifest.ID] {
			if _, disabled := c.pluginDisabled(manifest.ID); !disabled {
				status.Configured = true
				status.Sources = append(status.Sources, manifest.ID)
			}
		}
	}
	return status, nil
}

const metadataPolicyKey = "metadata.policy"

type MetadataPolicy = system.MetadataPolicy

func (c *App) MetadataPolicy(ctx context.Context) (MetadataPolicy, error) {
	policy := MetadataPolicy{Automatic: true, Sources: c.metadataSources(), Mode: metadata.ModeMissing}
	raw, err := c.db.GetSetting(ctx, metadataPolicyKey)
	if errors.Is(err, database.ErrSettingNotFound) {
		return policy, nil
	}
	if err != nil {
		return policy, err
	}
	// Legacy settings only populate Automatic. Their individual modes are
	// replaced by the conservative default when no global rule was saved.
	err = json.Unmarshal([]byte(raw), &policy)
	if err != nil {
		return policy, err
	}
	// A saved priority can outlive the plugin that supplied a source. Keep the
	// remaining order, remove duplicate/unknown IDs, and fall back to the
	// built-in store source so metadata refresh still works in isolated/dev
	// profiles where external plugins are not installed.
	policy = c.sanitizeMetadataPolicy(policy)
	return policy, nil
}

func (c *App) sanitizeMetadataPolicy(policy MetadataPolicy) MetadataPolicy {
	allowed := make(map[string]struct{})
	for _, source := range c.metadataSources() {
		allowed[source] = struct{}{}
	}
	seen := make(map[string]struct{}, len(policy.Sources))
	sources := make([]string, 0, len(policy.Sources))
	for _, source := range policy.Sources {
		if _, ok := allowed[source]; !ok {
			continue
		}
		if _, duplicate := seen[source]; duplicate {
			continue
		}
		seen[source] = struct{}{}
		sources = append(sources, source)
	}
	if len(sources) == 0 {
		sources = []string{metadata.SourceStore}
	}
	policy.Sources = sources
	if policy.Mode != metadata.ModeMissing && policy.Mode != metadata.ModeReplace {
		policy.Mode = metadata.ModeMissing
	}
	return policy
}

func (c *App) validateMetadataPolicy(policy MetadataPolicy) error {
	if policy.Mode != metadata.ModeMissing && policy.Mode != metadata.ModeReplace {
		return fmt.Errorf("select a valid update rule")
	}
	if len(policy.Sources) == 0 {
		return fmt.Errorf("select at least one source")
	}
	allowed := make(map[string]bool)
	for _, source := range c.metadataSources() {
		allowed[source] = true
	}
	for _, source := range policy.Sources {
		if !allowed[source] {
			return fmt.Errorf("unknown or duplicate metadata source")
		}
		delete(allowed, source)
	}
	return nil
}

func (c *App) saveMetadataPolicy(ctx context.Context, policy MetadataPolicy) error {
	if err := c.validateMetadataPolicy(policy); err != nil {
		return err
	}
	raw, err := json.Marshal(policy)
	if err != nil {
		return err
	}
	return c.db.SetSetting(ctx, metadataPolicyKey, string(raw))
}

// metadataSources lists the store and registered metadata plugins in the
// initial priority shown in Settings.
func (c *App) metadataSources() []string {
	sources := []string{metadata.SourceStore}
	for _, manifest := range c.plugins.Manifests() {
		if manifest.Kind == pluginapi.KindMetadata {
			sources = append(sources, manifest.ID)
		}
	}
	return sources
}
