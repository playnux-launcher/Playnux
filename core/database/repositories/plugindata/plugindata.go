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
	"time"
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

// GameRecord is one plugin's stored data for one game. Fields remain JSON so
// plugins can add optional values without changing the games table schema.
type GameRecord struct {
	PluginID  string
	GameID    string
	Fields    map[string]json.RawMessage
	CheckedAt *time.Time
	ExpiresAt *time.Time
	UpdatedAt time.Time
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
	if entity == EntityGame {
		return r.PutGameField(ctx, pluginID, entityID, key, value)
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
	if entity == EntityGame {
		var raw string
		err := r.conn.QueryRowContext(ctx, `SELECT data FROM plugin_game_data WHERE plugin_id = ? AND game_id = ?`, pluginID, entityID).Scan(&raw)
		if errors.Is(err, sql.ErrNoRows) {
			// Keep reading old orphaned values that could not be moved during the
			// migration because their game row no longer exists.
			var legacy string
			legacyErr := r.conn.QueryRowContext(ctx, `SELECT value FROM plugin_data WHERE plugin_id = ? AND entity = 'game' AND entity_id = ? AND key = ?`, pluginID, entityID, key).Scan(&legacy)
			if errors.Is(legacyErr, sql.ErrNoRows) {
				return nil, ErrNotFound
			}
			if legacyErr != nil {
				return nil, legacyErr
			}
			return []byte(legacy), nil
		}
		if err != nil {
			return nil, fmt.Errorf("read plugin data %s/%s: %w", pluginID, key, err)
		}
		var fields map[string]json.RawMessage
		if err := json.Unmarshal([]byte(raw), &fields); err != nil {
			return nil, fmt.Errorf("decode plugin data %s/%s: %w", pluginID, key, err)
		}
		value, ok := fields[key]
		if !ok {
			return nil, ErrNotFound
		}
		return value, nil
	}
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
	if entity == EntityGame {
		rows, err := r.conn.QueryContext(ctx, `SELECT plugin_id, data FROM plugin_game_data WHERE game_id = ? ORDER BY plugin_id`, entityID)
		if err != nil {
			return nil, fmt.Errorf("list plugin data for game %s: %w", entityID, err)
		}
		defer rows.Close()
		values := make(map[string]map[string]json.RawMessage)
		for rows.Next() {
			var pluginID, raw string
			if err := rows.Scan(&pluginID, &raw); err != nil {
				return nil, err
			}
			var fields map[string]json.RawMessage
			if err := json.Unmarshal([]byte(raw), &fields); err != nil {
				return nil, fmt.Errorf("decode plugin data for %s: %w", pluginID, err)
			}
			values[pluginID] = fields
		}
		return values, rows.Err()
	}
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

// ForPluginEntity returns only one plugin's values for one entity. It avoids
// materializing other plugins' namespaces for the public plugin data API.
func (r *Repo) ForPluginEntity(ctx context.Context, pluginID, entity, entityID string) (map[string]json.RawMessage, error) {
	rows, err := r.conn.QueryContext(ctx, `
SELECT key, value FROM plugin_data
WHERE plugin_id = ? AND entity = ? AND entity_id = ?
ORDER BY key;`, pluginID, entity, entityID)
	if err != nil {
		return nil, fmt.Errorf("list plugin data for %s/%s: %w", pluginID, entity, err)
	}
	defer rows.Close()
	values := make(map[string]json.RawMessage)
	for rows.Next() {
		var key, value string
		if err := rows.Scan(&key, &value); err != nil {
			return nil, err
		}
		values[key] = json.RawMessage(value)
	}
	return values, rows.Err()
}

// Delete removes one plugin value.
func (r *Repo) Delete(ctx context.Context, pluginID, entity, entityID, key string) error {
	if entity == EntityGame {
		var raw string
		err := r.conn.QueryRowContext(ctx, `SELECT data FROM plugin_game_data WHERE plugin_id = ? AND game_id = ?`, pluginID, entityID).Scan(&raw)
		if errors.Is(err, sql.ErrNoRows) {
			return nil
		}
		if err != nil {
			return err
		}
		var fields map[string]json.RawMessage
		if err := json.Unmarshal([]byte(raw), &fields); err != nil {
			return err
		}
		delete(fields, key)
		if len(fields) == 0 {
			_, err = r.conn.ExecContext(ctx, `DELETE FROM plugin_game_data WHERE plugin_id = ? AND game_id = ?`, pluginID, entityID)
			return err
		}
		data, err := json.Marshal(fields)
		if err != nil {
			return err
		}
		_, err = r.conn.ExecContext(ctx, `UPDATE plugin_game_data SET data = ?, updated_at = CURRENT_TIMESTAMP WHERE plugin_id = ? AND game_id = ?`, string(data), pluginID, entityID)
		return err
	}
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
	tx, err := r.conn.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if _, err := tx.ExecContext(ctx, `DELETE FROM plugin_game_data WHERE plugin_id = ?;`, pluginID); err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx, `DELETE FROM plugin_data WHERE plugin_id = ?;`, pluginID); err != nil {
		return err
	}
	err = tx.Commit()
	if err != nil {
		return fmt.Errorf("remove data of plugin %s: %w", pluginID, err)
	}
	return nil
}

// PutGameField upserts one plugin-owned field while preserving the rest of its
// saved game data and cache timestamps.
func (r *Repo) PutGameField(ctx context.Context, pluginID, gameID, key string, value []byte) error {
	tx, err := r.conn.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	fields := make(map[string]json.RawMessage)
	var raw string
	err = tx.QueryRowContext(ctx, `SELECT data FROM plugin_game_data WHERE plugin_id = ? AND game_id = ?`, pluginID, gameID).Scan(&raw)
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		return err
	}
	if err == nil {
		if err := json.Unmarshal([]byte(raw), &fields); err != nil {
			return fmt.Errorf("decode existing plugin game data: %w", err)
		}
	}
	fields[key] = append(json.RawMessage(nil), value...)
	data, err := json.Marshal(fields)
	if err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx, `
INSERT INTO plugin_game_data (plugin_id, game_id, data)
VALUES (?, ?, ?)
ON CONFLICT(plugin_id, game_id) DO UPDATE SET data = excluded.data, updated_at = CURRENT_TIMESTAMP;`, pluginID, gameID, string(data)); err != nil {
		return fmt.Errorf("save plugin data %s/%s: %w", pluginID, key, err)
	}
	return tx.Commit()
}

// SaveGameData replaces a plugin's full game-data snapshot and its freshness
// timestamps. A zero expiry means the saved values do not expire.
func (r *Repo) SaveGameData(ctx context.Context, pluginID, gameID string, fields map[string]json.RawMessage, checkedAt time.Time, expiresAt *time.Time) error {
	if strings.TrimSpace(pluginID) == "" || strings.TrimSpace(gameID) == "" {
		return errors.New("plugin game data without plugin_id or game_id")
	}
	if fields == nil {
		fields = map[string]json.RawMessage{}
	}
	for key, value := range fields {
		if strings.TrimSpace(key) == "" || !json.Valid(value) {
			return fmt.Errorf("plugin game data has invalid field %q", key)
		}
	}
	data, err := json.Marshal(fields)
	if err != nil {
		return err
	}
	var expiry any
	if expiresAt != nil && !expiresAt.IsZero() {
		expiry = expiresAt.UTC()
	}
	_, err = r.conn.ExecContext(ctx, `
INSERT INTO plugin_game_data (plugin_id, game_id, data, checked_at, expires_at, updated_at)
VALUES (?, ?, ?, ?, ?, CURRENT_TIMESTAMP)
ON CONFLICT(plugin_id, game_id) DO UPDATE SET
	data = excluded.data,
	checked_at = excluded.checked_at,
	expires_at = excluded.expires_at,
	updated_at = CURRENT_TIMESTAMP;`, pluginID, gameID, string(data), checkedAt.UTC(), expiry)
	if err != nil {
		return fmt.Errorf("save plugin game data %s/%s: %w", pluginID, gameID, err)
	}
	return nil
}

// GetGameData returns a plugin's values and freshness metadata for one game.
func (r *Repo) GetGameData(ctx context.Context, pluginID, gameID string) (GameRecord, error) {
	var record GameRecord
	var raw string
	var checkedAt, expiresAt sql.NullTime
	err := r.conn.QueryRowContext(ctx, `
SELECT data, checked_at, expires_at, updated_at FROM plugin_game_data
WHERE plugin_id = ? AND game_id = ?`, pluginID, gameID).Scan(&raw, &checkedAt, &expiresAt, &record.UpdatedAt)
	if errors.Is(err, sql.ErrNoRows) {
		return GameRecord{}, ErrNotFound
	}
	if err != nil {
		return GameRecord{}, err
	}
	if err := json.Unmarshal([]byte(raw), &record.Fields); err != nil {
		return GameRecord{}, fmt.Errorf("decode plugin game data %s/%s: %w", pluginID, gameID, err)
	}
	if checkedAt.Valid {
		record.CheckedAt = &checkedAt.Time
	}
	if expiresAt.Valid {
		record.ExpiresAt = &expiresAt.Time
	}
	record.PluginID, record.GameID = pluginID, gameID
	return record, nil
}

// ForGame returns every plugin's saved snapshot for a game in one indexed read.
func (r *Repo) ForGame(ctx context.Context, gameID string) (map[string]GameRecord, error) {
	rows, err := r.conn.QueryContext(ctx, `
SELECT plugin_id, data, checked_at, expires_at, updated_at
FROM plugin_game_data WHERE game_id = ? ORDER BY plugin_id;`, gameID)
	if err != nil {
		return nil, fmt.Errorf("list plugin data for game %s: %w", gameID, err)
	}
	defer rows.Close()
	result := make(map[string]GameRecord)
	for rows.Next() {
		var record GameRecord
		var raw string
		var checkedAt, expiresAt sql.NullTime
		if err := rows.Scan(&record.PluginID, &raw, &checkedAt, &expiresAt, &record.UpdatedAt); err != nil {
			return nil, err
		}
		if err := json.Unmarshal([]byte(raw), &record.Fields); err != nil {
			return nil, fmt.Errorf("decode plugin game data %s/%s: %w", record.PluginID, gameID, err)
		}
		if checkedAt.Valid {
			record.CheckedAt = &checkedAt.Time
		}
		if expiresAt.Valid {
			record.ExpiresAt = &expiresAt.Time
		}
		record.GameID = gameID
		result[record.PluginID] = record
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	return result, nil
}

// ExpiredGames returns game records whose plugin-declared refresh time has
// passed. The limit keeps a startup refresh pass bounded for large libraries.
func (r *Repo) ExpiredGames(ctx context.Context, now time.Time, limit int) ([]GameRecord, error) {
	if limit <= 0 {
		limit = 100
	}
	rows, err := r.conn.QueryContext(ctx, `
SELECT plugin_id, game_id, data, checked_at, expires_at, updated_at
FROM plugin_game_data
WHERE expires_at IS NOT NULL AND expires_at <= ?
ORDER BY expires_at, plugin_id, game_id
LIMIT ?;`, now.UTC().String(), limit)
	if err != nil {
		return nil, fmt.Errorf("list expired plugin game data: %w", err)
	}
	defer rows.Close()

	var result []GameRecord
	for rows.Next() {
		var record GameRecord
		var raw string
		var checkedAt, expiresAt sql.NullTime
		if err := rows.Scan(&record.PluginID, &record.GameID, &raw, &checkedAt, &expiresAt, &record.UpdatedAt); err != nil {
			return nil, err
		}
		if err := json.Unmarshal([]byte(raw), &record.Fields); err != nil {
			return nil, fmt.Errorf("decode expired plugin game data %s/%s: %w", record.PluginID, record.GameID, err)
		}
		if checkedAt.Valid {
			record.CheckedAt = &checkedAt.Time
		}
		if expiresAt.Valid {
			record.ExpiresAt = &expiresAt.Time
		}
		result = append(result, record)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	return result, nil
}

// MissingGameIDs returns a small ordered batch of games that have never been
// checked by the given provider. Callers poll again after processing the batch,
// so startup doesn't need to materialize the whole library in memory.
func (r *Repo) MissingGameIDs(ctx context.Context, pluginID string, limit int) ([]string, error) {
	return r.MissingGameIDsAfter(ctx, pluginID, "", limit)
}

// MissingGameIDsAfter keyset-paginates unchecked games for a plugin. This
// lets a background worker advance past failed games without loading the full
// library or repeatedly retrying the first page.
func (r *Repo) MissingGameIDsAfter(ctx context.Context, pluginID, afterID string, limit int) ([]string, error) {
	if limit <= 0 || limit > 100 {
		limit = 20
	}
	rows, err := r.conn.QueryContext(ctx, `
SELECT g.id
FROM games AS g
LEFT JOIN plugin_game_data AS p ON p.game_id = g.id AND p.plugin_id = ?
WHERE (p.game_id IS NULL OR p.checked_at IS NULL) AND g.id > ?
ORDER BY g.id ASC
LIMIT ?;`, pluginID, afterID, limit)
	if err != nil {
		return nil, fmt.Errorf("list games without %s data: %w", pluginID, err)
	}
	defer rows.Close()
	ids := make([]string, 0, limit)
	for rows.Next() {
		var id string
		if err := rows.Scan(&id); err != nil {
			return nil, err
		}
		ids = append(ids, id)
	}
	return ids, rows.Err()
}
