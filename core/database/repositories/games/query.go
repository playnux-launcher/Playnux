package games

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"strings"

	gamemodel "github.com/playnux/core/game"
)

// QueryPage returns one SQL-filtered, ordered and paginated page. When Unify
// is enabled, each row is the chosen representative of its normalized-title
// group; callers load only the groups present on the page to merge variants.
func (r *Repo) QueryPage(ctx context.Context, spec gamemodel.GameViewSpec) ([]*gamemodel.Game, int, error) {
	if !spec.Unify {
		return r.queryPageFlat(ctx, spec)
	}
	return r.queryPageUnified(ctx, spec)
}

// QueryCounts returns the visible library counts and sources independently of
// search, filters and pagination.
func (r *Repo) QueryCounts(ctx context.Context, spec gamemodel.GameViewSpec) (gamemodel.GameCounts, []string, error) {
	if !spec.Unify {
		return r.queryCountsFlat(ctx, spec)
	}
	return r.queryCountsUnified(ctx, spec)
}

// QueryGroups loads every member of the requested normalized-title groups in
// the same candidate scope used by QueryPage. Groups with fewer than two rows
// are not unified by the caller.
func (r *Repo) QueryGroups(ctx context.Context, spec gamemodel.GameViewSpec, keys []string) (map[string][]*gamemodel.Game, error) {
	result := make(map[string][]*gamemodel.Game, len(keys))
	if len(keys) == 0 || !spec.Unify {
		return result, nil
	}
	where, args := candidateWhere(spec, spec.Hidden)
	groupExpr, groupArgs := groupExpressionArgs(spec)
	args = append(append([]any{}, groupArgs...), args...)
	keyJSON, err := json.Marshal(keys)
	if err != nil {
		return nil, err
	}
	args = append(args, string(keyJSON))
	query := fmt.Sprintf(`
		WITH visible AS (
			SELECT g.*, %s AS group_key
			FROM games g
			WHERE %s
		)
		SELECT %s FROM visible g
		WHERE g.group_key IN (SELECT value FROM json_each(?))
		ORDER BY COALESCE(NULLIF(g.sorting_name, ''), g.name) ASC, g.id ASC;`,
		groupExpr, where, gameColumnsFor("g"))
	rows, err := r.conn.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, fmt.Errorf("query game groups: %w", err)
	}
	defer rows.Close()
	for rows.Next() {
		game, err := scanGame(rows)
		if err != nil {
			return nil, err
		}
		key := groupKeyFor(spec, game)
		result[key] = append(result[key], game)
	}
	return result, rows.Err()
}

func (r *Repo) queryPageFlat(ctx context.Context, spec gamemodel.GameViewSpec) ([]*gamemodel.Game, int, error) {
	where, args := candidateWhere(spec, spec.Hidden)
	post, postArgs := postFilters(spec.Filters, "g")
	countQuery := fmt.Sprintf(`SELECT COUNT(*) FROM games g WHERE %s%s;`, where, post)
	argsWithPost := append(append([]any{}, args...), postArgs...)
	var total int
	if err := r.conn.QueryRowContext(ctx, countQuery, argsWithPost...).Scan(&total); err != nil {
		return nil, 0, fmt.Errorf("count games: %w", err)
	}
	query := fmt.Sprintf(`SELECT %s FROM games g WHERE %s%s %s LIMIT ? OFFSET ?;`,
		gameColumnsFor("g"), where, post, flatOrder(spec.Sort))
	pageArgs := append(append([]any{}, argsWithPost...), paginationArgs(spec)...)
	rows, err := r.conn.QueryContext(ctx, query, pageArgs...)
	if err != nil {
		return nil, 0, fmt.Errorf("query games: %w", err)
	}
	defer rows.Close()
	items, err := scanGames(rows)
	return items, total, err
}

func (r *Repo) queryPageUnified(ctx context.Context, spec gamemodel.GameViewSpec) ([]*gamemodel.Game, int, error) {
	where, baseArgs := candidateWhere(spec, spec.Hidden)
	groupExpr, groupArgs := groupExpressionArgs(spec)
	rankExpr, rankArgs := priorityExpression(spec.Priority)

	args := []any{}
	args = append(args, groupArgs...)
	args = append(args, baseArgs...)
	args = append(args, rankArgs...)
	post, postArgs := unifiedPostFilters(spec.Filters)
	args = append(args, postArgs...)

	groupedSQL := fmt.Sprintf(`
		WITH visible AS (
			SELECT g.*, %s AS group_key
			FROM games g
			WHERE %s
		),
		ranked AS (
			SELECT visible.*, ROW_NUMBER() OVER (
				PARTITION BY group_key
				ORDER BY %s ASC, is_installed DESC,
					COALESCE(NULLIF(sorting_name, ''), name) ASC, id ASC
			) AS rn
			FROM visible
		),
		grouped AS (
			SELECT group_key,
				MAX(is_installed) AS any_installed,
				MAX(favorite) AS any_favorite,
				MAX(CASE WHEN last_activity IS NOT NULL THEN 1 ELSE 0 END) AS any_recent,
				MAX(hidden) AS any_hidden,
				MAX(playtime) AS max_playtime,
				MAX(last_activity) AS max_last_activity,
				json_group_array(DISTINCT LOWER(plugin_id)) AS sources_json
			FROM visible
			GROUP BY group_key
		)`, groupExpr, where, rankExpr)

	countQuery := groupedSQL + fmt.Sprintf(`
		SELECT COUNT(*) FROM grouped
		JOIN ranked rep ON rep.group_key = grouped.group_key AND rep.rn = 1
		JOIN games g ON g.id = rep.id
		WHERE 1=1%s;`, post)
	// The grouped source_match expression has no placeholders when there are no
	// sources; rebuild args without the duplicated source arguments in that case.
	countArgs := args
	var total int
	if err := r.conn.QueryRowContext(ctx, countQuery, countArgs...).Scan(&total); err != nil {
		return nil, 0, fmt.Errorf("count unified games: %w", err)
	}

	order := unifiedOrder(spec.Sort)
	pageQuery := groupedSQL + fmt.Sprintf(`
		SELECT %s
		FROM ranked rep
		JOIN grouped ON grouped.group_key = rep.group_key
		JOIN games g ON g.id = rep.id
		WHERE rep.rn = 1%s
		%s
		LIMIT ? OFFSET ?;`, gameColumnsFor("g"), post, order)
	pageArgs := append(append([]any{}, countArgs...), paginationArgs(spec)...)
	rows, err := r.conn.QueryContext(ctx, pageQuery, pageArgs...)
	if err != nil {
		return nil, 0, fmt.Errorf("query unified games: %w", err)
	}
	defer rows.Close()
	items, err := scanGames(rows)
	return items, total, err
}

func (r *Repo) queryCountsFlat(ctx context.Context, spec gamemodel.GameViewSpec) (gamemodel.GameCounts, []string, error) {
	where, args := candidateWhere(spec, false)
	query := fmt.Sprintf(`
		SELECT COUNT(*),
			COALESCE(SUM(CASE WHEN g.is_installed = 1 THEN 1 ELSE 0 END), 0),
			COALESCE(SUM(CASE WHEN g.favorite = 1 THEN 1 ELSE 0 END), 0),
			COALESCE(SUM(CASE WHEN g.last_activity IS NOT NULL THEN 1 ELSE 0 END), 0)
		FROM games g WHERE %s;`, where)
	var counts gamemodel.GameCounts
	if err := r.conn.QueryRowContext(ctx, query, args...).Scan(&counts.All, &counts.Installed, &counts.Favorites, &counts.Recent); err != nil {
		return gamemodel.GameCounts{}, nil, fmt.Errorf("count library: %w", err)
	}
	sources, err := r.querySources(ctx, fmt.Sprintf(`SELECT DISTINCT g.plugin_id FROM games g WHERE %s AND g.plugin_id <> '' ORDER BY g.plugin_id ASC;`, where), args)
	return counts, sources, err
}

func (r *Repo) queryCountsUnified(ctx context.Context, spec gamemodel.GameViewSpec) (gamemodel.GameCounts, []string, error) {
	where, baseArgs := candidateWhere(spec, false)
	groupExpr, groupArgs := groupExpressionArgs(spec)
	rankExpr, rankArgs := priorityExpression(spec.Priority)
	args := append(append(append([]any{}, groupArgs...), baseArgs...), rankArgs...)
	cte := fmt.Sprintf(`
		WITH visible AS (
			SELECT g.*, %s AS group_key
			FROM games g
			WHERE %s
		),
		ranked AS (
			SELECT visible.*, ROW_NUMBER() OVER (
				PARTITION BY group_key
				ORDER BY %s ASC, is_installed DESC,
					COALESCE(NULLIF(sorting_name, ''), name) ASC, id ASC
			) AS rn
			FROM visible
		)`, groupExpr, where, rankExpr)
	query := cte + `
		SELECT COUNT(*),
			COALESCE(SUM(any_installed), 0),
			COALESCE(SUM(any_favorite), 0),
			COALESCE(SUM(any_recent), 0)
		FROM (
			SELECT group_key, MAX(is_installed) AS any_installed,
				MAX(favorite) AS any_favorite,
				MAX(CASE WHEN last_activity IS NOT NULL THEN 1 ELSE 0 END) AS any_recent
			FROM visible GROUP BY group_key
		);`
	var counts gamemodel.GameCounts
	if err := r.conn.QueryRowContext(ctx, query, args...).Scan(&counts.All, &counts.Installed, &counts.Favorites, &counts.Recent); err != nil {
		return gamemodel.GameCounts{}, nil, fmt.Errorf("count unified library: %w", err)
	}
	sourcesQuery := cte + `
		SELECT DISTINCT plugin_id FROM ranked
		WHERE rn = 1 AND plugin_id <> ''
		ORDER BY plugin_id ASC;`
	sources, err := r.querySources(ctx, sourcesQuery, args)
	return counts, sources, err
}

func (r *Repo) querySources(ctx context.Context, query string, args []any) ([]string, error) {
	rows, err := r.conn.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, fmt.Errorf("query library sources: %w", err)
	}
	defer rows.Close()
	sources := make([]string, 0)
	for rows.Next() {
		var source string
		if err := rows.Scan(&source); err != nil {
			return nil, err
		}
		sources = append(sources, source)
	}
	return sources, rows.Err()
}

func scanGames(rows interface {
	Next() bool
	Scan(...any) error
	Err() error
}) ([]*gamemodel.Game, error) {
	items := make([]*gamemodel.Game, 0)
	for rows.Next() {
		game, err := scanGame(rows)
		if err != nil {
			return nil, err
		}
		items = append(items, game)
	}
	return items, rows.Err()
}

func candidateWhere(spec gamemodel.GameViewSpec, hidden bool) (string, []any) {
	parts := []string{"g.hidden = ?"}
	args := []any{boolToInt(hidden)}
	if search := strings.TrimSpace(spec.Search); search != "" {
		parts = append(parts, "g.id IN (SELECT id FROM games_fts WHERE games_fts MATCH ?)")
		args = append(args, search+"*")
	}
	if len(spec.ExcludeIDs) > 0 {
		if raw, err := json.Marshal(spec.ExcludeIDs); err == nil {
			parts = append(parts, "g.id NOT IN (SELECT value FROM json_each(?))")
			args = append(args, string(raw))
		}
	}
	for _, pluginID := range spec.UnresolvedPlugins {
		parts = append(parts, `NOT (g.plugin_id = ? AND NOT EXISTS (
			SELECT 1 FROM store_game_metadata sm
			WHERE sm.plugin_id = g.plugin_id AND sm.game_id = g.game_id
			  AND COALESCE(json_extract(sm.payload, '$.name'), '') <> ''
		))`)
		args = append(args, pluginID)
	}
	for _, pluginID := range spec.SyncedPlugins {
		parts = append(parts, `NOT (g.plugin_id = ? AND g.is_installed = 0 AND g.is_custom_game = 0 AND NOT EXISTS (
			SELECT 1 FROM json_each((SELECT value FROM settings WHERE key = ?)) je
			WHERE je.key = g.game_id AND je.value = 1
		))`)
		args = append(args, pluginID, "library.synced."+pluginID)
	}
	return strings.Join(parts, " AND "), args
}

func postFilters(filters *gamemodel.GameFilters, alias string) (string, []any) {
	return buildPostFilters(filters, func(current *gamemodel.GameFilters) ([]string, []any) {
		parts := make([]string, 0, 4)
		args := make([]any, 0, 4)
		if current.Installed != nil {
			parts = append(parts, alias+".is_installed = ?")
			args = append(args, boolToInt(*current.Installed))
		}
		if current.Favorite != nil {
			parts = append(parts, alias+".favorite = ?")
			args = append(args, boolToInt(*current.Favorite))
		}
		if current.Recent != nil {
			if *current.Recent {
				parts = append(parts, alias+".last_activity IS NOT NULL")
			} else {
				parts = append(parts, alias+".last_activity IS NULL")
			}
		}
		if current.Hidden != nil {
			parts = append(parts, alias+".hidden = ?")
			args = append(args, boolToInt(*current.Hidden))
		}
		if sources := normalizedSources(current.Source); len(sources) > 0 {
			placeholders := strings.TrimSuffix(strings.Repeat("?,", len(sources)), ",")
			parts = append(parts, "LOWER("+alias+".plugin_id) IN ("+placeholders+")")
			for _, source := range sources {
				args = append(args, source)
			}
		}
		return parts, args
	})
}

func unifiedPostFilters(filters *gamemodel.GameFilters) (string, []any) {
	return buildPostFilters(filters, func(current *gamemodel.GameFilters) ([]string, []any) {
		parts := make([]string, 0, 4)
		args := make([]any, 0, 4)
		if current.Installed != nil {
			parts = append(parts, "grouped.any_installed = ?")
			args = append(args, boolToInt(*current.Installed))
		}
		if current.Favorite != nil {
			parts = append(parts, "grouped.any_favorite = ?")
			args = append(args, boolToInt(*current.Favorite))
		}
		if current.Recent != nil {
			parts = append(parts, "grouped.any_recent = ?")
			args = append(args, boolToInt(*current.Recent))
		}
		if current.Hidden != nil {
			parts = append(parts, "grouped.any_hidden = ?")
			args = append(args, boolToInt(*current.Hidden))
		}
		if sources := normalizedSources(current.Source); len(sources) > 0 {
			placeholders := strings.TrimSuffix(strings.Repeat("?,", len(sources)), ",")
			parts = append(parts, "EXISTS (SELECT 1 FROM json_each(grouped.sources_json) WHERE value IN ("+placeholders+"))")
			for _, source := range sources {
				args = append(args, source)
			}
		}
		return parts, args
	})
}

func buildPostFilters(filters *gamemodel.GameFilters, fields func(*gamemodel.GameFilters) ([]string, []any)) (string, []any) {
	if filters == nil {
		return "", nil
	}
	parts, args := fields(filters)
	for index := range filters.All {
		clause, subArgs := buildPostFilters(&filters.All[index], fields)
		if clause != "" {
			parts = append(parts, strings.TrimPrefix(clause, " AND "))
			args = append(args, subArgs...)
		}
	}
	if len(filters.Any) > 0 {
		orParts := make([]string, 0, len(filters.Any))
		orArgs := make([]any, 0)
		for index := range filters.Any {
			clause, subArgs := buildPostFilters(&filters.Any[index], fields)
			if clause == "" {
				clause = "1"
			} else {
				clause = strings.TrimPrefix(clause, " AND ")
			}
			orParts = append(orParts, "("+clause+")")
			orArgs = append(orArgs, subArgs...)
		}
		parts = append(parts, "("+strings.Join(orParts, " OR ")+")")
		args = append(args, orArgs...)
	}
	if filters.Not != nil {
		clause, subArgs := buildPostFilters(filters.Not, fields)
		if clause == "" {
			parts = append(parts, "0")
		} else {
			parts = append(parts, "NOT ("+strings.TrimPrefix(clause, " AND ")+")")
			args = append(args, subArgs...)
		}
	}
	if len(parts) == 0 {
		return "", nil
	}
	return " AND " + strings.Join(parts, " AND "), args
}

func normalizedSources(sources []string) []string {
	seen := make(map[string]bool, len(sources))
	result := make([]string, 0, len(sources))
	for _, source := range sources {
		id := strings.ToLower(strings.TrimSpace(source))
		if id == "" || seen[id] {
			continue
		}
		seen[id] = true
		result = append(result, id)
	}
	return result
}

func groupExpression(spec gamemodel.GameViewSpec) string {
	expr, _ := groupExpressionArgs(spec)
	return expr
}

func groupExpressionArgs(spec gamemodel.GameViewSpec) (string, []any) {
	ids := make([]string, 0, len(spec.UnifiablePlugins))
	seen := make(map[string]bool, len(spec.UnifiablePlugins))
	for _, id := range spec.UnifiablePlugins {
		id = strings.ToLower(strings.TrimSpace(id))
		if id == "" || seen[id] {
			continue
		}
		seen[id] = true
		ids = append(ids, id)
	}
	if len(ids) == 0 {
		return "'i:' || g.id", nil
	}
	placeholders := strings.TrimSuffix(strings.Repeat("?,", len(ids)), ",")
	args := make([]any, 0, len(ids))
	for _, id := range ids {
		args = append(args, id)
	}
	return fmt.Sprintf("CASE WHEN LOWER(g.plugin_id) IN (%s) AND pnx_normalized_title(g.name) <> '' THEN 't:' || pnx_normalized_title(g.name) ELSE 'i:' || g.id END", placeholders), args
}

func priorityExpression(priority []string) (string, []any) {
	if len(priority) == 0 {
		return fmt.Sprintf("%d", len(priority)+1), nil
	}
	parts := make([]string, 0, len(priority))
	args := make([]any, 0, len(priority))
	for index, id := range priority {
		parts = append(parts, "WHEN ? THEN "+fmt.Sprintf("%d", index))
		args = append(args, strings.ToLower(strings.TrimSpace(id)))
	}
	return "CASE LOWER(plugin_id) " + strings.Join(parts, " ") + fmt.Sprintf(" ELSE %d END", len(priority)+1), args
}

func flatOrder(spec *gamemodel.GameSort) string {
	field, order := sortSpec(spec)
	switch field {
	case "name":
		return "ORDER BY g.name COLLATE PNX_NAME " + strings.ToUpper(order) + ", g.id ASC"
	case "playtime":
		return "ORDER BY g.playtime " + strings.ToUpper(order) + ", g.id ASC"
	case "last_activity":
		return "ORDER BY (g.last_activity IS NULL) ASC, g.last_activity " + strings.ToUpper(order) + ", g.id ASC"
	case "added":
		return "ORDER BY g.added " + strings.ToUpper(order) + ", g.id ASC"
	case "release_date":
		return "ORDER BY (g.release_date IS NULL) ASC, g.release_date " + strings.ToUpper(order) + ", g.id ASC"
	case "critic_score":
		return "ORDER BY (g.critic_score IS NULL) ASC, g.critic_score " + strings.ToUpper(order) + ", g.id ASC"
	case "community_score":
		return "ORDER BY (g.community_score IS NULL) ASC, g.community_score " + strings.ToUpper(order) + ", g.id ASC"
	default:
		return "ORDER BY COALESCE(NULLIF(g.sorting_name, ''), g.name) ASC, g.id ASC"
	}
}

func unifiedOrder(spec *gamemodel.GameSort) string {
	field, order := sortSpec(spec)
	direction := strings.ToUpper(order)
	switch field {
	case "name":
		return "ORDER BY rep.name COLLATE PNX_NAME " + direction + ", rep.id ASC"
	case "playtime":
		return "ORDER BY grouped.max_playtime " + direction + ", rep.id ASC"
	case "last_activity":
		return "ORDER BY (grouped.max_last_activity IS NULL) ASC, grouped.max_last_activity " + direction + ", rep.id ASC"
	case "added":
		return "ORDER BY rep.added " + direction + ", rep.id ASC"
	case "release_date":
		return "ORDER BY (rep.release_date IS NULL) ASC, rep.release_date " + direction + ", rep.id ASC"
	case "critic_score":
		return "ORDER BY (rep.critic_score IS NULL) ASC, rep.critic_score " + direction + ", rep.id ASC"
	case "community_score":
		return "ORDER BY (rep.community_score IS NULL) ASC, rep.community_score " + direction + ", rep.id ASC"
	default:
		return "ORDER BY COALESCE(NULLIF(rep.sorting_name, ''), rep.name) ASC, rep.id ASC"
	}
}

func sortSpec(spec *gamemodel.GameSort) (string, string) {
	if spec == nil {
		return "", "asc"
	}
	field := strings.ToLower(strings.TrimSpace(spec.Field))
	order := strings.ToLower(strings.TrimSpace(spec.Order))
	if order != "desc" {
		order = "asc"
	}
	return field, order
}

func paginationArgs(spec gamemodel.GameViewSpec) []any {
	limit := spec.Limit
	if limit <= 0 {
		limit = -1
	}
	return []any{limit, spec.Offset}
}

func groupKeyFor(spec gamemodel.GameViewSpec, game *gamemodel.Game) string {
	if game == nil {
		return ""
	}
	for _, id := range spec.UnifiablePlugins {
		if strings.EqualFold(id, game.PluginID) {
			key := normalizedTitleForGroup(game.Name)
			if key != "" {
				return "t:" + key
			}
			break
		}
	}
	return "i:" + game.ID
}

func normalizedTitleForGroup(name string) string {
	name = strings.ToLower(strings.TrimSpace(name))
	var builder strings.Builder
	space := false
	for _, char := range name {
		switch {
		case char >= 'a' && char <= 'z', char >= '0' && char <= '9', char >= 'à' && char <= 'ÿ':
			builder.WriteRune(char)
			space = false
		default:
			if !space && builder.Len() > 0 {
				builder.WriteByte(' ')
				space = true
			}
		}
	}
	return strings.TrimSpace(builder.String())
}

// ClassifierCandidates loads the minimal fields a provider classifier needs.
func (r *Repo) ClassifierCandidates(ctx context.Context, pluginIDs []string) ([]*gamemodel.Game, error) {
	if len(pluginIDs) == 0 {
		return nil, nil
	}
	ids := make([]string, 0, len(pluginIDs))
	for _, id := range pluginIDs {
		if id = strings.ToLower(strings.TrimSpace(id)); id != "" {
			ids = append(ids, id)
		}
	}
	if len(ids) == 0 {
		return nil, nil
	}
	raw, err := json.Marshal(ids)
	if err != nil {
		return nil, err
	}
	rows, err := r.conn.QueryContext(ctx, `
		SELECT id, plugin_id, game_id, name, source, executable, arguments_json
		FROM games
		WHERE LOWER(plugin_id) IN (SELECT value FROM json_each(?));`, string(raw))
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var result []*gamemodel.Game
	for rows.Next() {
		game := &gamemodel.Game{}
		var executable, arguments sql.NullString
		if err := rows.Scan(&game.ID, &game.PluginID, &game.GameID, &game.Name, &game.Source, &executable, &arguments); err != nil {
			return nil, err
		}
		game.Executable = executable.String
		if arguments.Valid && arguments.String != "" {
			_ = json.Unmarshal([]byte(arguments.String), &game.Arguments)
		}
		result = append(result, game)
	}
	return result, rows.Err()
}
