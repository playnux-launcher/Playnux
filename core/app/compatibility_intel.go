package app

import (
	"context"
	"encoding/json"
	"time"

	"github.com/playnux/core/pluginapi"
)

// CompatibilityField is a value produced by a compatibility plugin. The Core
// does not interpret the content: it only carries the key declared in the
// manifest, the type, and the value returned by the plugin.
type CompatibilityField struct {
	Key      string              `json:"key"`
	Label    string              `json:"label"`
	Type     pluginapi.ValueType `json:"type"`
	Slot     string              `json:"slot,omitempty"`
	Priority int                 `json:"priority,omitempty"`
	Value    any                 `json:"value,omitempty"`
}

// CompatibilityBlock groups a plugin's values for one game. The frontend
// decides where to render them: in the slot reserved by the theme or at the end
// of the description.
type CompatibilityBlock struct {
	PluginID  string               `json:"plugin_id"`
	Name      string               `json:"name"`
	Fields    []CompatibilityField `json:"fields"`
	Error     string               `json:"error,omitempty"`
	CheckedAt *time.Time           `json:"checked_at,omitempty"`
	Stale     bool                 `json:"stale,omitempty"`
}

// GameCompatibility gathers the game's compatibility blocks. Network failures
// stay inside the block so the game screen keeps opening normally.
type GameCompatibility struct {
	Blocks []CompatibilityBlock `json:"blocks"`
}

// GameCompatibility queries every registered compatibility plugin.
func (c *App) GameCompatibility(ctx context.Context, id string) (GameCompatibility, error) {
	game, err := c.GetGame(ctx, id)
	if err != nil {
		return GameCompatibility{}, err
	}
	ref := pluginapi.GameRef{
		ID:        game.ID,
		PluginID:  game.PluginID,
		GameID:    game.GameID,
		Name:      game.Name,
		Platforms: game.Platforms,
	}
	if raw, readErr := c.db.GetPluginData(ctx, "protondb", string(pluginapi.EntityGame), game.ID, "steam_app"); readErr == nil {
		var linked struct {
			ID   string `json:"app_id"`
			Name string `json:"name"`
		}
		if json.Unmarshal(raw, &linked) == nil {
			ref.SteamAppID, ref.SteamAppName = linked.ID, linked.Name
		}
	}
	result := GameCompatibility{Blocks: []CompatibilityBlock{}}
	for _, plugin := range c.compatibilityPlugins() {
		manifest := plugin.Manifest()
		if disabled, ok := c.pluginDisabled(manifest.ID); ok {
			result.Blocks = append(result.Blocks, CompatibilityBlock{PluginID: manifest.ID, Name: manifest.Name, Error: disabled.Message})
			continue
		}
		values, checkedAt, stale, lookupErr := c.lookupCompatibility(ctx, plugin, manifest, ref)
		if lookupErr != nil {
			c.disablePlugin(manifest.ID, manifest.Name, lookupErr)
			result.Blocks = append(result.Blocks, CompatibilityBlock{
				PluginID: manifest.ID,
				Name:     manifest.Name,
				Error:    lookupErr.Error(),
			})
			continue
		}
		block := CompatibilityBlock{
			PluginID: manifest.ID, Name: manifest.Name, CheckedAt: checkedAt, Stale: stale,
		}
		for _, field := range manifest.DataFields {
			if field.Entity != pluginapi.EntityGame {
				continue
			}
			value, ok := values[field.Key]
			if !ok || value == nil {
				continue
			}
			block.Fields = append(block.Fields, CompatibilityField{
				Key:      field.Key,
				Label:    field.Label,
				Type:     field.Type,
				Slot:     field.Slot,
				Priority: field.Priority,
				Value:    value,
			})
		}
		// A plugin that does not apply to the game returns nil and is not shown.
		if len(block.Fields) == 0 {
			continue
		}
		result.Blocks = append(result.Blocks, block)
	}
	return result, nil
}

func (c *App) compatibilityPlugins() []pluginapi.CompatibilityPlugin {
	c.metadataMu.Lock()
	defer c.metadataMu.Unlock()
	return c.compatibility
}
