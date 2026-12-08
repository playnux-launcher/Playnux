package database

import (
	"context"
	"encoding/json"

	"github.com/playnux/core/database/repositories/plugindata"
)

// ErrPluginDataNotFound indicates that the plugin has not written that value yet.
var ErrPluginDataNotFound = plugindata.ErrNotFound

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

// DeletePluginData removes one specific value of the plugin.
func (db *DB) DeletePluginData(ctx context.Context, pluginID, entity, entityID, key string) error {
	return db.pluginData.Delete(ctx, pluginID, entity, entityID, key)
}

// DeletePluginDataForPlugin removes every value of an uninstalled plugin.
func (db *DB) DeletePluginDataForPlugin(ctx context.Context, pluginID string) error {
	return db.pluginData.DeletePlugin(ctx, pluginID)
}
