// Package storemeta persiste o último estado original informado pelas lojas.
// Ele é mantido separado dos jogos para que uma nova importação não sobrescreva
// escolhas do usuário (arte, descrição, etc.).
package storemeta

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"

	"github.com/playnux/core/models"
)

// Fields monta o payload apenas com os campos preenchidos pela loja.
func Fields(game *models.Game) map[string]any {
	fields := make(map[string]any)
	if game.PluginID == "epic" && game.Name != "" {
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

// Save grava o snapshot da loja dentro da transação de importação.
func Save(ctx context.Context, tx *sql.Tx, game *models.Game) error {
	switch game.PluginID {
	case "steam", "gog", "epic", "xbox":
	default:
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

// Get devolve o último snapshot original da loja, ou nil quando não existe.
func Get(ctx context.Context, conn *sql.DB, pluginID, gameID string) (*models.Game, error) {
	var payload string
	err := conn.QueryRowContext(ctx, "SELECT payload FROM store_game_metadata WHERE plugin_id = ? AND game_id = ?", pluginID, gameID).Scan(&payload)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	var game models.Game
	if err := json.Unmarshal([]byte(payload), &game); err != nil {
		return nil, err
	}
	return &game, nil
}
