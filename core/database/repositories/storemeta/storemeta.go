// Package storemeta persists the last original state reported by the stores.
// It is kept separate from the games so a new import does not overwrite the
// user's choices (artwork, description, etc.).
package storemeta

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"

	gamemodel "github.com/playnux/core/game"
)

// Fields builds the payload with only the fields the store filled in.
func Fields(game *gamemodel.Game) map[string]any {
	fields := make(map[string]any)
	if game.Name != "" {
		fields["name"] = game.Name
	}
	for key, value := range map[string]string{
		"description": game.Description, "icon": game.Icon, "cover_image": game.CoverImage,
		"background_image": game.BackgroundImage, "logo_image": game.LogoImage, "trailer_url": game.TrailerURL,
	} {
		if value != "" {
			fields[key] = value
		}
	}
	for key, value := range map[string][]string{
		"genres": game.Genres, "developers": game.Developers, "publishers": game.Publishers,
		"platforms": game.Platforms, "tags": game.Tags, "features": game.Features,
	} {
		if len(value) > 0 {
			fields[key] = value
		}
	}
	if game.ReleaseDate != nil {
		fields["release_date"] = game.ReleaseDate
	}
	if game.ReleaseYear > 0 {
		fields["release_year"] = game.ReleaseYear
	}
	if game.CriticScore != nil {
		fields["critic_score"] = game.CriticScore
	}
	if game.CommunityScore != nil {
		fields["community_score"] = game.CommunityScore
	}
	return fields
}

// Save writes the store snapshot inside the import transaction.
func Save(ctx context.Context, tx *sql.Tx, game *gamemodel.Game) error {
	if game == nil || game.PluginID == "" {
		return nil
	}
	fields := Fields(game)
	if len(fields) == 0 {
		return nil
	}
	payload, err := json.Marshal(fields)
	if err != nil {
		return err
	}
	_, err = tx.ExecContext(ctx, `
		INSERT INTO store_game_metadata (plugin_id, game_id, payload) VALUES (?, ?, ?)
		ON CONFLICT(plugin_id, game_id) DO UPDATE SET payload = json_patch(store_game_metadata.payload, excluded.payload)
	`, game.PluginID, game.GameID, string(payload))
	return err
}

// NamedIDs returns the game IDs from a store whose snapshot has a non-empty
// name. Library queries use it to resolve unresolved imports without one
// metadata query per game.
func NamedIDs(ctx context.Context, conn *sql.DB, pluginID string) (map[string]bool, error) {
	rows, err := conn.QueryContext(ctx, `
		SELECT game_id FROM store_game_metadata
		WHERE plugin_id = ? AND COALESCE(json_extract(payload, '$.name'), '') <> ''
	`, pluginID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	ids := make(map[string]bool)
	for rows.Next() {
		var gameID string
		if err := rows.Scan(&gameID); err != nil {
			return nil, err
		}
		ids[gameID] = true
	}
	return ids, rows.Err()
}

// Get returns the store's last original snapshot, or nil when there is none.
func Get(ctx context.Context, conn *sql.DB, pluginID, gameID string) (*gamemodel.Game, error) {
	var payload string
	err := conn.QueryRowContext(ctx, "SELECT payload FROM store_game_metadata WHERE plugin_id = ? AND game_id = ?", pluginID, gameID).Scan(&payload)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	var game gamemodel.Game
	if err := json.Unmarshal([]byte(payload), &game); err != nil {
		return nil, err
	}
	return &game, nil
}
