package database

import (
	"context"
	"encoding/json"
	"time"

	"github.com/playnux/core/database/repositories/plugindata"
)

// ErrPluginDataNotFound indicates that the plugin has not written that value yet.
var ErrPluginDataNotFound = plugindata.ErrNotFound

// PluginGameDataRecord is a plugin-owned snapshot for one game.
type PluginGameDataRecord = plugindata.GameRecord

// PutPluginData writes a JSON value into a plugin's namespace. The Core only
// validates that it is JSON: the internal format belongs to the plugin.
func (db *DB) PutPluginData(ctx context.Context, pluginID, entity, entityID, key string, value []byte) error {
	return db.pluginData.Put(ctx, pluginID, entity, entityID, key, value)
}

// GetPluginData reads a JSON value written by the plugin.
func (db *DB) GetPluginData(ctx context.Context, pluginID, entity, entityID, key string) ([]byte, error) {
	return db.pluginData.Get(ctx, pluginID, entity, entityID, key)
}

// PluginDataForEntity returns an entity's values grouped by plugin.
func (db *DB) PluginDataForEntity(ctx context.Context, entity, entityID string) (map[string]map[string]json.RawMessage, error) {
	return db.pluginData.ForEntity(ctx, entity, entityID)
}

// PluginDataForPluginEntity reads values from one plugin's namespace only.
func (db *DB) PluginDataForPluginEntity(ctx context.Context, pluginID, entity, entityID string) (map[string]json.RawMessage, error) {
	return db.pluginData.ForPluginEntity(ctx, pluginID, entity, entityID)
}

// SavePluginGameData stores the plugin's current field snapshot and freshness
// window. The plugin returns values; only the Core calls this database method.
func (db *DB) SavePluginGameData(ctx context.Context, pluginID, gameID string, fields map[string]json.RawMessage, checkedAt time.Time, expiresAt *time.Time) error {
	return db.pluginData.SaveGameData(ctx, pluginID, gameID, fields, checkedAt, expiresAt)
}

// PluginGameData returns one plugin's values and cache timestamps for a game.
func (db *DB) PluginGameData(ctx context.Context, pluginID, gameID string) (plugindata.GameRecord, error) {
	return db.pluginData.GetGameData(ctx, pluginID, gameID)
}

// PluginGameDataForGame returns each plugin's saved snapshot for one game.
func (db *DB) PluginGameDataForGame(ctx context.Context, gameID string) (map[string]plugindata.GameRecord, error) {
	return db.pluginData.ForGame(ctx, gameID)
}

// DeletePluginData removes one specific value of the plugin.
func (db *DB) DeletePluginData(ctx context.Context, pluginID, entity, entityID, key string) error {
	return db.pluginData.Delete(ctx, pluginID, entity, entityID, key)
}

// DeletePluginDataForPlugin removes every value of an uninstalled plugin.
func (db *DB) DeletePluginDataForPlugin(ctx context.Context, pluginID string) error {
	return db.pluginData.DeletePlugin(ctx, pluginID)
}

// ExpiredPluginGameData returns a bounded list of plugin/game data snapshots
// due for refresh at the supplied time.
func (db *DB) ExpiredPluginGameData(ctx context.Context, now time.Time, limit int) ([]PluginGameDataRecord, error) {
	return db.pluginData.ExpiredGames(ctx, now, limit)
}

// MissingPluginGameIDs returns a bounded batch of games not yet checked by a
// provider, ordered from oldest import to newest.
func (db *DB) MissingPluginGameIDs(ctx context.Context, pluginID string, limit int) ([]string, error) {
	return db.pluginData.MissingGameIDs(ctx, pluginID, limit)
}

// MissingPluginGameIDsAfter keyset-paginates games not checked by a provider.
func (db *DB) MissingPluginGameIDsAfter(ctx context.Context, pluginID, afterID string, limit int) ([]string, error) {
	return db.pluginData.MissingGameIDsAfter(ctx, pluginID, afterID, limit)
}
