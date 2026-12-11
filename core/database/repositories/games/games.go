// Package games holds access to the games table: import, queries, FTS5 search,
// and metadata editing. The database.DB facade only delegates here, keeping the
// historical API used by the rest of the Core.
package games

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/playnux/core/database/repositories/storemeta"
	"github.com/playnux/core/models"
)

// ErrNotFound is returned when no record matches the ID.
var ErrNotFound = errors.New("game not found")

const gameColumns = `
	id, game_id, plugin_id, source, name, sorting_name,
	icon, cover_image, background_image, logo_image, trailer_url,
	is_installed, install_directory, install_size, executable, arguments_json,
	playtime, play_count, last_activity,
	description, release_date, release_year, version,
	user_score, critic_score, community_score,
	hidden, favorite, is_custom_game,
	genres_json, developers_json, publishers_json, tags_json,
	categories_json, features_json, platforms_json,
	added, modified
`

type rowScanner interface {
	Scan(dest ...any) error
}

type Repo struct {
	conn *sql.DB
}

// New creates the repository on the already migrated connection.
func New(conn *sql.DB) *Repo {
	return &Repo{conn: conn}
}

// gameColumnsFor prefixes each column with the table alias. JOINs (FTS search)
// need it to avoid ambiguity between games and games_fts.
func gameColumnsFor(alias string) string {
	parts := strings.Split(gameColumns, ",")
	for index, part := range parts {
		parts[index] = alias + "." + strings.TrimSpace(part)
	}
	return strings.Join(parts, ", ")
}

func scanGame(row rowScanner) (*models.Game, error) {
	var game models.Game
	// Text columns are nullable in SQLite. Databases migrated from earlier
	// versions get NULL in the new columns, so we use NullString instead of
	// letting the scan fail.
	var icon, cover, background, logo, trailer sql.NullString
	var installDir, executable, arguments sql.NullString
	var description, version sql.NullString
	var installSize, playtime, playCount, releaseYear sql.NullInt64
	var genres, developers, publishers, tags, categories, features, platforms sql.NullString

	err := row.Scan(
		&game.ID, &game.GameID, &game.PluginID, &game.Source, &game.Name, &game.SortingName,
		&icon, &cover, &background, &logo, &trailer,
		&game.IsInstalled, &installDir, &installSize, &executable, &arguments,
		&playtime, &playCount, &game.LastActivity,
		&description, &game.ReleaseDate, &releaseYear, &version,
		&game.UserScore, &game.CriticScore, &game.CommunityScore,
		&game.Hidden, &game.Favorite, &game.IsCustomGame,
		&genres, &developers, &publishers, &tags,
		&categories, &features, &platforms,
		&game.Added, &game.Modified,
	)
	if err != nil {
		return nil, err
	}

	game.Icon = icon.String
	game.CoverImage = cover.String
	game.BackgroundImage = background.String
	game.LogoImage = logo.String
	game.TrailerURL = trailer.String
	game.InstallDirectory = installDir.String
	game.InstallSize = uint64(installSize.Int64)
	game.Executable = executable.String
	game.Playtime = uint64(playtime.Int64)
	game.PlayCount = int(playCount.Int64)
	game.Description = description.String
	game.ReleaseYear = int(releaseYear.Int64)
	game.Version = version.String
	game.Arguments = decodeList(arguments.String)
	game.Genres = decodeList(genres.String)
	game.Developers = decodeList(developers.String)
	game.Publishers = decodeList(publishers.String)
	game.Tags = decodeList(tags.String)
	game.Categories = decodeList(categories.String)
	game.Features = decodeList(features.String)
	game.Platforms = decodeList(platforms.String)
	return &game, nil
}

func decodeList(raw string) []string {
	raw = strings.TrimSpace(raw)
	if raw == "" || raw == "null" || raw == "[]" {
		return nil
	}
	var values []string
	if err := json.Unmarshal([]byte(raw), &values); err != nil {
		return nil
	}
	return values
}

// Upsert inserts or updates a list of games in a single atomic transaction.
// recordStore also writes the store's original snapshot in the same transaction.
func (r *Repo) Upsert(ctx context.Context, games []*models.Game, recordStore bool) error {
	tx, err := r.conn.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()

	query := `
	INSERT INTO games (
		id, game_id, plugin_id, source, name, sorting_name,
		icon, cover_image, background_image, logo_image,
		is_installed, install_directory, install_size,
		playtime, play_count, last_activity,
		description, release_date, release_year, version,
		user_score, critic_score, community_score,
		hidden, favorite, is_custom_game,
		genres_json, developers_json, publishers_json, tags_json,
		categories_json, features_json, platforms_json,
		trailer_url, executable, arguments_json,
		added, modified
	) VALUES (
		?, ?, ?, ?, ?, ?,
		?, ?, ?, ?,
		?, ?, ?,
		?, ?, ?,
		?, ?, ?, ?,
		?, ?, ?,
		?, ?, ?,
		?, ?, ?, ?,
		?, ?, ?,
		?, ?, ?,
		?, ?
	) ON CONFLICT(source, game_id) DO UPDATE SET
		name = excluded.name,
		sorting_name = excluded.sorting_name,
		icon = COALESCE(NULLIF(games.icon, ''), excluded.icon),
		cover_image = COALESCE(NULLIF(games.cover_image, ''), excluded.cover_image),
		background_image = COALESCE(NULLIF(games.background_image, ''), excluded.background_image),
		logo_image = COALESCE(NULLIF(games.logo_image, ''), excluded.logo_image),
		is_installed = excluded.is_installed,
		install_directory = excluded.install_directory,
		install_size = excluded.install_size,
		playtime = MAX(games.playtime, excluded.playtime),
		last_activity = CASE
			WHEN excluded.last_activity IS NULL THEN games.last_activity
			WHEN games.last_activity IS NULL THEN excluded.last_activity
			WHEN julianday(excluded.last_activity) >= julianday(games.last_activity) THEN excluded.last_activity
			ELSE games.last_activity
		END,
		trailer_url = COALESCE(NULLIF(games.trailer_url, ''), excluded.trailer_url),
		executable = COALESCE(NULLIF(excluded.executable, ''), games.executable),
		arguments_json = CASE WHEN excluded.arguments_json IN ('', '[]') THEN games.arguments_json ELSE excluded.arguments_json END,
		modified = CURRENT_TIMESTAMP;
	`

	stmt, err := tx.PrepareContext(ctx, query)
	if err != nil {
		return fmt.Errorf("error preparing upsert: %w", err)
	}
	defer stmt.Close()

	for _, g := range games {
		if g.ID == "" {
			g.ID = uuid.New().String()
		}
		if g.SortingName == "" {
			g.SortingName = g.Name
		}
		if g.Added.IsZero() {
			g.Added = time.Now()
		}
		g.Modified = time.Now()

		genresJSON, _ := json.Marshal(g.Genres)
		devsJSON, _ := json.Marshal(g.Developers)
		pubsJSON, _ := json.Marshal(g.Publishers)
		tagsJSON, _ := json.Marshal(g.Tags)
		catsJSON, _ := json.Marshal(g.Categories)
		featsJSON, _ := json.Marshal(g.Features)
		platsJSON, _ := json.Marshal(g.Platforms)
		argsJSON, _ := json.Marshal(g.Arguments)

		_, err = stmt.ExecContext(ctx,
			g.ID, g.GameID, g.PluginID, g.Source, g.Name, g.SortingName,
			g.Icon, g.CoverImage, g.BackgroundImage, g.LogoImage,
			g.IsInstalled, g.InstallDirectory, g.InstallSize,
			g.Playtime, g.PlayCount, g.LastActivity,
			g.Description, g.ReleaseDate, g.ReleaseYear, g.Version,
			g.UserScore, g.CriticScore, g.CommunityScore,
			g.Hidden, g.Favorite, g.IsCustomGame,
			string(genresJSON), string(devsJSON), string(pubsJSON), string(tagsJSON),
			string(catsJSON), string(featsJSON), string(platsJSON),
			g.TrailerURL, g.Executable, string(argsJSON),
			g.Added, g.Modified,
		)
		if err != nil {
			return fmt.Errorf("error inserting game %s: %w", g.Name, err)
		}
		if recordStore {
			if err := storemeta.Save(ctx, tx, g); err != nil {
				return err
			}
		}
	}

	return tx.Commit()
}

// Search performs a fast search using the FTS5 virtual table.
func (r *Repo) Search(ctx context.Context, term string, limit int) ([]*models.Game, error) {
	if limit <= 0 {
		limit = 100
	}

	query := fmt.Sprintf(`
	SELECT %s
	FROM games g
	JOIN games_fts fts ON g.id = fts.id
	WHERE games_fts MATCH ? AND g.hidden = 0
	ORDER BY g.sorting_name ASC
	LIMIT ?;
	`, gameColumnsFor("g"))

	rows, err := r.conn.QueryContext(ctx, query, term+"*", limit)
	if err != nil {
		return nil, fmt.Errorf("FTS5 search error: %w", err)
	}
	defer rows.Close()

	var result []*models.Game
	for rows.Next() {
		game, err := scanGame(rows)
		if err != nil {
			return nil, err
		}
		result = append(result, game)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}

	return result, nil
}

// List returns the library as shown by the UI. The filter accepts "all",
// "installed", "favorites", and "recent"; unknown values fall back to "all".
func (r *Repo) List(ctx context.Context, filter string, limit int) ([]*models.Game, error) {
	if limit <= 0 {
		limit = 1000
	}

	where := "hidden = 0"
	order := "sorting_name ASC"
	switch strings.ToLower(strings.TrimSpace(filter)) {
	case "hidden":
		where = "hidden = 1"
	case "installed":
		where += " AND is_installed = 1"
	case "favorites":
		where += " AND favorite = 1"
	case "recent":
		where += " AND last_activity IS NOT NULL"
		order = "last_activity DESC"
	}

	query := fmt.Sprintf(`SELECT %s FROM games WHERE %s ORDER BY %s LIMIT ?;`,
		gameColumns, where, order)
	rows, err := r.conn.QueryContext(ctx, query, limit)
	if err != nil {
		return nil, fmt.Errorf("error listing games: %w", err)
	}
	defer rows.Close()

	var games []*models.Game
	for rows.Next() {
		game, err := scanGame(rows)
		if err != nil {
			return nil, err
		}
		games = append(games, game)
	}
	return games, rows.Err()
}

// Get loads all of a game's metadata by its internal ID.
func (r *Repo) Get(ctx context.Context, id string) (*models.Game, error) {
	query := fmt.Sprintf(`SELECT %s FROM games WHERE id = ?;`, gameColumns)
	game, err := scanGame(r.conn.QueryRowContext(ctx, query, id))
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	return game, nil
}

// RecordSession updates play statistics collected by the local launcher.
func (r *Repo) RecordSession(ctx context.Context, id string, seconds uint64, newSession bool) error {
	if strings.TrimSpace(id) == "" {
		return fmt.Errorf("invalid game id")
	}
	result, err := r.conn.ExecContext(ctx, `
UPDATE games SET
	playtime = playtime + ?,
	play_count = play_count + ?,
	last_activity = CURRENT_TIMESTAMP,
	modified = CURRENT_TIMESTAMP
WHERE id = ?;`, seconds, boolToInt(newSession), id)
	if err != nil {
		return fmt.Errorf("record play session: %w", err)
	}
	if affected, _ := result.RowsAffected(); affected == 0 {
		return ErrNotFound
	}
	return nil
}

func boolToInt(value bool) int {
	if value {
		return 1
	}
	return 0
}

// DeleteByGameIDPrefix removes games from a source whose GameID starts with the
// given prefix. It is used when removing a local folder/ROM so no orphaned cards
// are left in the library.
func (r *Repo) DeleteByGameIDPrefix(ctx context.Context, source, prefix string) (int64, error) {
	result, err := r.conn.ExecContext(ctx, `
DELETE FROM games
WHERE source = ? AND substr(game_id, 1, length(?)) = ?;`, source, prefix, prefix)
	if err != nil {
		return 0, fmt.Errorf("remove games from %s: %w", source, err)
	}
	return result.RowsAffected()
}

// UpdateMetadata writes only the fields enriched by metadata providers,
// preserving installation state, progress, and user flags.
func (r *Repo) UpdateMetadata(ctx context.Context, game *models.Game) error {
	if game == nil || game.ID == "" {
		return fmt.Errorf("invalid game to update metadata")
	}

	genresJSON, _ := json.Marshal(game.Genres)
	devsJSON, _ := json.Marshal(game.Developers)
	pubsJSON, _ := json.Marshal(game.Publishers)
	featuresJSON, _ := json.Marshal(game.Features)
	tagsJSON, _ := json.Marshal(game.Tags)
	platformsJSON, _ := json.Marshal(game.Platforms)

	result, err := r.conn.ExecContext(ctx, `
UPDATE games SET
	name = COALESCE(NULLIF(?, ''), name),
	sorting_name = COALESCE(NULLIF(?, ''), sorting_name),
	description = COALESCE(NULLIF(?, ''), description),
	release_date = COALESCE(?, release_date),
	release_year = CASE WHEN ? > 0 THEN ? ELSE release_year END,
	critic_score = COALESCE(?, critic_score),
	community_score = COALESCE(?, community_score),
	genres_json = CASE WHEN ? IN ('', '[]', 'null') THEN genres_json ELSE ? END,
	developers_json = CASE WHEN ? IN ('', '[]', 'null') THEN developers_json ELSE ? END,
	publishers_json = CASE WHEN ? IN ('', '[]', 'null') THEN publishers_json ELSE ? END,
	tags_json = CASE WHEN ? IN ('', '[]', 'null') THEN tags_json ELSE ? END,
	features_json = CASE WHEN ? IN ('', '[]', 'null') THEN features_json ELSE ? END,
	platforms_json = CASE WHEN ? IN ('', '[]', 'null') THEN platforms_json ELSE ? END,
	trailer_url = COALESCE(NULLIF(?, ''), trailer_url),
	icon = COALESCE(NULLIF(?, ''), icon),
	cover_image = COALESCE(NULLIF(?, ''), cover_image),
	background_image = COALESCE(NULLIF(?, ''), background_image),
	logo_image = COALESCE(NULLIF(?, ''), logo_image),
	modified = CURRENT_TIMESTAMP
WHERE id = ?;`,
		game.Name,
		game.SortingName,
		game.Description,
		game.ReleaseDate,
		game.ReleaseYear, game.ReleaseYear,
		game.CriticScore, game.CommunityScore,
		string(genresJSON), string(genresJSON),
		string(devsJSON), string(devsJSON),
		string(pubsJSON), string(pubsJSON),
		string(tagsJSON), string(tagsJSON),
		string(featuresJSON), string(featuresJSON),
		string(platformsJSON), string(platformsJSON),
		game.TrailerURL,
		game.Icon,
		game.CoverImage,
		game.BackgroundImage,
		game.LogoImage,
		game.ID,
	)
	if err != nil {
		return fmt.Errorf("update metadata for %s: %w", game.Name, err)
	}
	if affected, err := result.RowsAffected(); err == nil && affected == 0 {
		return ErrNotFound
	}
	return nil
}

// UpdateDetails writes the editable fields from the properties window.
// Unlike UpdateMetadata, empty fields are cleared on purpose: the user is
// confirming the form's final state.
func (r *Repo) UpdateDetails(ctx context.Context, game *models.Game) error {
	if game == nil || game.ID == "" {
		return fmt.Errorf("invalid game to update")
	}

	genresJSON, _ := json.Marshal(game.Genres)
	devsJSON, _ := json.Marshal(game.Developers)
	pubsJSON, _ := json.Marshal(game.Publishers)
	tagsJSON, _ := json.Marshal(game.Tags)
	categoriesJSON, _ := json.Marshal(game.Categories)
	featuresJSON, _ := json.Marshal(game.Features)
	platformsJSON, _ := json.Marshal(game.Platforms)

	result, err := r.conn.ExecContext(ctx, `
UPDATE games SET
	name = ?,
	sorting_name = ?,
	description = ?,
	release_date = ?,
	release_year = ?,
	version = ?,
	user_score = ?,
	critic_score = ?,
	community_score = ?,
	genres_json = ?,
	developers_json = ?,
	publishers_json = ?,
	tags_json = ?,
	categories_json = ?,
	features_json = ?,
	platforms_json = ?,
	trailer_url = ?,
	playtime = ?,
	last_activity = ?,
	modified = CURRENT_TIMESTAMP
WHERE id = ?;`,
		game.Name,
		game.SortingName,
		game.Description,
		game.ReleaseDate,
		game.ReleaseYear,
		game.Version,
		game.UserScore,
		game.CriticScore,
		game.CommunityScore,
		string(genresJSON),
		string(devsJSON),
		string(pubsJSON),
		string(tagsJSON),
		string(categoriesJSON),
		string(featuresJSON),
		string(platformsJSON),
		game.TrailerURL,
		game.Playtime,
		game.LastActivity,
		game.ID,
	)
	if err != nil {
		return fmt.Errorf("update properties for %s: %w", game.Name, err)
	}
	if affected, err := result.RowsAffected(); err == nil && affected == 0 {
		return ErrNotFound
	}
	return nil
}

// SetFavorite updates the user's favorite flag without rewriting game metadata.
func (r *Repo) SetFavorite(ctx context.Context, id string, favorite bool) error {
	if strings.TrimSpace(id) == "" {
		return fmt.Errorf("invalid game ID")
	}
	result, err := r.conn.ExecContext(ctx,
		`UPDATE games SET favorite = ?, modified = CURRENT_TIMESTAMP WHERE id = ?;`,
		favorite, id,
	)
	if err != nil {
		return fmt.Errorf("update game favorite: %w", err)
	}
	if affected, err := result.RowsAffected(); err == nil && affected == 0 {
		return ErrNotFound
	}
	return nil
}

// SetHidden updates only the user's library visibility flag. Store upserts
// intentionally preserve this column, so a later sync cannot unhide a game.
func (r *Repo) SetHidden(ctx context.Context, id string, hidden bool) error {
	if strings.TrimSpace(id) == "" {
		return fmt.Errorf("invalid game ID")
	}
	result, err := r.conn.ExecContext(ctx,
		`UPDATE games SET hidden = ?, modified = CURRENT_TIMESTAMP WHERE id = ?;`,
		hidden, id,
	)
	if err != nil {
		return fmt.Errorf("update game visibility: %w", err)
	}
	if affected, err := result.RowsAffected(); err == nil && affected == 0 {
		return ErrNotFound
	}
	return nil
}

// SetArtwork updates one explicitly selected artwork field.
func (r *Repo) SetArtwork(ctx context.Context, id, field, image string) error {
	var column string
	switch field {
	case "icon":
		column = "icon"
	case "cover":
		column = "cover_image"
	case "background":
		column = "background_image"
	case "logo":
		column = "logo_image"
	default:
		return fmt.Errorf("unknown image field")
	}
	result, err := r.conn.ExecContext(ctx, "UPDATE games SET "+column+" = ?, modified = CURRENT_TIMESTAMP WHERE id = ?", image, id)
	if err != nil {
		return err
	}
	if count, err := result.RowsAffected(); err == nil && count == 0 {
		return ErrNotFound
	}
	return nil
}
