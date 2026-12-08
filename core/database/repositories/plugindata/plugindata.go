// Package plugindata persists JSON values that plugins attach to games and
// other Playnux entities. The Core owns the table: each plugin only reads and
// writes in its own namespace (plugin_id), and nothing here changes the fixed
// columns of the games table.
package plugindata

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
)

// ErrNotFound indicates that the requested value has not been written yet.
var ErrNotFound = errors.New("plugin data not found")

const (
	// EntityGame holds values for a game's details.
	EntityGame = "game"
	// EntityLibrary holds values for the state of the whole library.
	EntityLibrary = "library"
	// EntityPlugin holds the plugin's own global values.
	EntityPlugin = "plugin"
)

type Repo struct {
	conn *sql.DB
}

// New creates the repository on the already migrated connection.
func New(conn *sql.DB) *Repo {
	return &Repo{conn: conn}
}

// Put writes or replaces a JSON value in the plugin's namespace.
func (r *Repo) Put(ctx context.Context, pluginID, entity, entityID, key string, value []byte) error {
	if strings.TrimSpace(pluginID) == "" || strings.TrimSpace(entity) == "" || strings.TrimSpace(key) == "" {
		return errors.New("plugin data without plugin_id, entity, or key")
	}
	if !json.Valid(value) {
		return fmt.Errorf("plugin data %s/%s is not valid JSON", entity, key)
	}
	_, err := r.conn.ExecContext(ctx, `
INSERT INTO plugin_data (plugin_id, entity, entity_id, key, value, updated_at)
VALUES (?, ?, ?, ?, ?, CURRENT_TIMESTAMP)
ON CONFLICT(plugin_id, entity, entity_id, key) DO UPDATE SET
	value = excluded.value,
	updated_at = CURRENT_TIMESTAMP;`, pluginID, entity, entityID, key, string(value))
	if err != nil {
		return fmt.Errorf("save plugin data %s/%s: %w", pluginID, key, err)
	}
	return nil
}

// Get returns the JSON value of a key. Missing values return ErrNotFound so
// the caller can decide the default.
func (r *Repo) Get(ctx context.Context, pluginID, entity, entityID, key string) ([]byte, error) {
	var value string
	err := r.conn.QueryRowContext(ctx, `
SELECT value FROM plugin_data
WHERE plugin_id = ? AND entity = ? AND entity_id = ? AND key = ?;`,
		pluginID, entity, entityID, key).Scan(&value)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, fmt.Errorf("read plugin data %s/%s: %w", pluginID, key, err)
	}
	return []byte(value), nil
}

// ForEntity groups all of an entity's values by plugin, so the UI can build
// the extra fields in a single pass.
func (r *Repo) ForEntity(ctx context.Context, entity, entityID string) (map[string]map[string]json.RawMessage, error) {
	rows, err := r.conn.QueryContext(ctx, `
SELECT plugin_id, key, value FROM plugin_data
WHERE entity = ? AND entity_id = ?
ORDER BY plugin_id, key;`, entity, entityID)
	if err != nil {
		return nil, fmt.Errorf("list plugin data for %s/%s: %w", entity, entityID, err)
	}
	defer rows.Close()
	values := make(map[string]map[string]json.RawMessage)
	for rows.Next() {
		var pluginID, key, value string
		if err := rows.Scan(&pluginID, &key, &value); err != nil {
			return nil, err
		}
		if values[pluginID] == nil {
			values[pluginID] = make(map[string]json.RawMessage)
		}
		values[pluginID][key] = json.RawMessage(value)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	return values, nil
}

// Delete removes one plugin value.
func (r *Repo) Delete(ctx context.Context, pluginID, entity, entityID, key string) error {
	_, err := r.conn.ExecContext(ctx, `
DELETE FROM plugin_data
WHERE plugin_id = ? AND entity = ? AND entity_id = ? AND key = ?;`,
		pluginID, entity, entityID, key)
	if err != nil {
		return fmt.Errorf("remove plugin data %s/%s: %w", pluginID, key, err)
	}
	return nil
}

// DeletePlugin removes all of a plugin's data, used on uninstall.
func (r *Repo) DeletePlugin(ctx context.Context, pluginID string) error {
	_, err := r.conn.ExecContext(ctx, `DELETE FROM plugin_data WHERE plugin_id = ?;`, pluginID)
	if err != nil {
		return fmt.Errorf("remove data of plugin %s: %w", pluginID, err)
	}
	return nil
}
