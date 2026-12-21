package library

import (
	"context"
	"errors"
	"fmt"
	"sort"
	"strings"
	"time"
	"unicode"

	gamemodel "github.com/playnux/core/game"
	store "github.com/playnux/core/sources/contracts"
)

// The default projection returns every persisted field of Game, with Variants
// when the unify titles option built them. Fields narrows the returned objects
// to the requested JSON names; short aliases cover the common display fields.
var gameFieldAliases = map[string]string{
	"cover":      "cover_image",
	"background": "background_image",
	"logo":       "logo_image",
	"installed":  "is_installed",
}

var gameFieldNames = map[string]bool{
	"id": true, "game_id": true, "plugin_id": true, "source": true, "name": true, "sorting_name": true,
	"icon": true, "cover_image": true, "background_image": true, "logo_image": true, "trailer_url": true,
	"is_installed": true, "install_directory": true, "working_directory": true, "install_size": true,
	"executable": true, "arguments": true, "playtime": true, "play_count": true, "last_activity": true,
	"description": true, "release_date": true, "release_year": true, "version": true,
	"user_score": true, "critic_score": true, "community_score": true,
	"hidden": true, "favorite": true, "is_custom_game": true,
	"genres": true, "developers": true, "publishers": true, "tags": true,
	"categories": true, "features": true, "platforms": true,
	"added": true, "modified": true, "variants": true,
}

// GetGames answers the single library query. Without search, filters or
// pagination it returns the whole visible library. Counts and Sources always
// describe the visible library (hidden games excluded), independent of the
// requested page.
func (s *Service) GetGames(ctx context.Context, query gamemodel.GameQuery) (gamemodel.GamePage, error) {
	if query.Limit < 0 || query.Offset < 0 {
		return gamemodel.GamePage{}, errors.New("limit and offset must not be negative")
	}
	fields, err := normalizeFields(query.Fields)
	if err != nil {
		return gamemodel.GamePage{}, err
	}
	sortField, sortOrder, err := normalizeSort(query.Sort)
	if err != nil {
		return gamemodel.GamePage{}, err
	}
	search := strings.TrimSpace(query.Search)
	hidden := query.Filters != nil && query.Filters.Hidden != nil && *query.Filters.Hidden
	if sqlStore, ok := s.db.(gameQueryStore); ok {
		return s.getGamesSQL(ctx, sqlStore, query, fields, search, hidden, sortField, sortOrder)
	}

	var candidates []*gamemodel.Game
	var base []*gamemodel.Game
	if search == "" && !hidden {
		all, err := s.db.ListGames(ctx, "all", 0)
		if err != nil {
			return gamemodel.GamePage{}, err
		}
		base = s.applyView(ctx, s.filterImports(ctx, all))
		candidates = base
	} else {
		var raw []*gamemodel.Game
		if search != "" {
			raw, err = s.db.SearchGamesIn(ctx, search, hidden, 0)
		} else {
			filter := "all"
			if hidden {
				filter = "hidden"
			}
			raw, err = s.db.ListGames(ctx, filter, 0)
		}
		if err != nil {
			return gamemodel.GamePage{}, err
		}
		candidates = s.applyView(ctx, s.filterImports(ctx, raw))
		all, err := s.db.ListGames(ctx, "all", 0)
		if err != nil {
			return gamemodel.GamePage{}, err
		}
		base = s.applyView(ctx, s.filterImports(ctx, all))
	}

	counts, sources := summarizeLibrary(base)
	filtered := filterGames(candidates, query.Filters)
	orderGames(filtered, sortField, sortOrder)
	total := len(filtered)
	items := slicePage(filtered, query.Offset, query.Limit)
	projected := make([]map[string]any, 0, len(items))
	for _, item := range items {
		projected = append(projected, projectGame(item, fields))
	}
	return gamemodel.GamePage{
		Items:   projected,
		Total:   total,
		Limit:   query.Limit,
		Offset:  query.Offset,
		Counts:  counts,
		Sources: sources,
	}, nil
}

func normalizeFields(fields []string) ([]string, error) {
	if len(fields) == 0 {
		return nil, nil
	}
	seen := make(map[string]bool, len(fields))
	result := make([]string, 0, len(fields))
	for _, field := range fields {
		name := strings.ToLower(strings.TrimSpace(field))
		if name == "" {
			continue
		}
		if alias, ok := gameFieldAliases[name]; ok {
			name = alias
		}
		if !gameFieldNames[name] {
			return nil, fmt.Errorf("unsupported game field %q", field)
		}
		if seen[name] {
			continue
		}
		seen[name] = true
		result = append(result, name)
	}
	return result, nil
}

func projectGame(game *gamemodel.Game, fields []string) map[string]any {
	all := map[string]any{
		"id":                game.ID,
		"game_id":           game.GameID,
		"plugin_id":         game.PluginID,
		"source":            game.Source,
		"name":              game.Name,
		"sorting_name":      game.SortingName,
		"icon":              game.Icon,
		"cover_image":       game.CoverImage,
		"background_image":  game.BackgroundImage,
		"logo_image":        game.LogoImage,
		"trailer_url":       game.TrailerURL,
		"is_installed":      game.IsInstalled,
		"install_directory": game.InstallDirectory,
		"working_directory": game.WorkingDirectory,
		"install_size":      game.InstallSize,
		"executable":        game.Executable,
		"arguments":         game.Arguments,
		"playtime":          game.Playtime,
		"play_count":        game.PlayCount,
		"last_activity":     game.LastActivity,
		"description":       game.Description,
		"release_date":      game.ReleaseDate,
		"release_year":      game.ReleaseYear,
		"version":           game.Version,
		"user_score":        game.UserScore,
		"critic_score":      game.CriticScore,
		"community_score":   game.CommunityScore,
		"hidden":            game.Hidden,
		"favorite":          game.Favorite,
		"is_custom_game":    game.IsCustomGame,
		"genres":            game.Genres,
		"developers":        game.Developers,
		"publishers":        game.Publishers,
		"tags":              game.Tags,
		"categories":        game.Categories,
		"features":          game.Features,
		"platforms":         game.Platforms,
		"added":             game.Added,
		"modified":          game.Modified,
	}
	if len(game.Variants) > 0 {
		all["variants"] = game.Variants
	}
	if len(fields) == 0 {
		return all
	}
	projected := make(map[string]any, len(fields))
	for _, field := range fields {
		if value, ok := all[field]; ok {
			projected[field] = value
		}
	}
	return projected
}

func normalizeSort(spec *gamemodel.GameSort) (field, order string, err error) {
	if spec == nil || strings.TrimSpace(spec.Field) == "" {
		return "", "asc", nil
	}
	field = strings.ToLower(strings.TrimSpace(spec.Field))
	switch field {
	case "name", "playtime", "last_activity", "added", "release_date", "critic_score", "community_score":
	default:
		return "", "", fmt.Errorf("unsupported sort field %q", spec.Field)
	}
	order = strings.ToLower(strings.TrimSpace(spec.Order))
	if order == "" {
		order = "asc"
	}
	if order != "asc" && order != "desc" {
		return "", "", fmt.Errorf("unsupported sort order %q", spec.Order)
	}
	return field, order, nil
}

func filterGames(games []*gamemodel.Game, filters *gamemodel.GameFilters) []*gamemodel.Game {
	if filters == nil {
		return games
	}
	result := make([]*gamemodel.Game, 0, len(games))
	for _, game := range games {
		if matchesFilters(game, filters) {
			result = append(result, game)
		}
	}
	return result
}

func matchesFilters(game *gamemodel.Game, filters *gamemodel.GameFilters) bool {
	if filters == nil {
		return true
	}
	if filters.Installed != nil && game.IsInstalled != *filters.Installed {
		return false
	}
	if filters.Favorite != nil && game.Favorite != *filters.Favorite {
		return false
	}
	if filters.Recent != nil && (game.LastActivity != nil) != *filters.Recent {
		return false
	}
	sources := make(map[string]bool)
	for _, source := range filters.Source {
		if id := strings.ToLower(strings.TrimSpace(source)); id != "" {
			sources[id] = true
		}
	}
	if len(sources) > 0 && !matchesSource(game, sources) {
		return false
	}
	for index := range filters.All {
		if !matchesFilters(game, &filters.All[index]) {
			return false
		}
	}
	if len(filters.Any) > 0 {
		matched := false
		for index := range filters.Any {
			if matchesFilters(game, &filters.Any[index]) {
				matched = true
				break
			}
		}
		if !matched {
			return false
		}
	}
	if filters.Not != nil && matchesFilters(game, filters.Not) {
		return false
	}
	return true
}

func matchesSource(game *gamemodel.Game, sources map[string]bool) bool {
	if sources[strings.ToLower(game.PluginID)] {
		return true
	}
	for _, variant := range game.Variants {
		if sources[strings.ToLower(variant.PluginID)] {
			return true
		}
	}
	return false
}

func summarizeLibrary(games []*gamemodel.Game) (gamemodel.GameCounts, []string) {
	counts := gamemodel.GameCounts{All: len(games)}
	sources := make([]string, 0)
	seen := make(map[string]bool)
	for _, game := range games {
		if game.IsInstalled {
			counts.Installed++
		}
		if game.Favorite {
			counts.Favorites++
		}
		if game.LastActivity != nil {
			counts.Recent++
		}
		if id := strings.TrimSpace(game.PluginID); id != "" && !seen[id] {
			seen[id] = true
			sources = append(sources, id)
		}
	}
	sort.Strings(sources)
	return counts, sources
}

func slicePage(games []*gamemodel.Game, offset, limit int) []*gamemodel.Game {
	if offset >= len(games) {
		return []*gamemodel.Game{}
	}
	page := games[offset:]
	if limit > 0 && limit < len(page) {
		page = page[:limit]
	}
	return page
}

func orderGames(games []*gamemodel.Game, field, order string) {
	desc := order == "desc"
	sort.SliceStable(games, func(i, j int) bool {
		return gameBefore(games[i], games[j], field, desc)
	})
}

func gameBefore(left, right *gamemodel.Game, field string, desc bool) bool {
	directional := func(cmp int) bool {
		if desc {
			return cmp > 0
		}
		return cmp < 0
	}
	switch field {
	case "":
		if cmp := strings.Compare(sortingName(left), sortingName(right)); cmp != 0 {
			return cmp < 0
		}
	case "name":
		if cmp := compareNames(left.Name, right.Name); cmp != 0 {
			return directional(cmp)
		}
	case "playtime":
		if left.Playtime != right.Playtime {
			if left.Playtime < right.Playtime {
				return !desc
			}
			return desc
		}
	case "last_activity":
		if left.LastActivity == nil || right.LastActivity == nil {
			if left.LastActivity == nil && right.LastActivity == nil {
				break
			}
			// Games never played stay at the end in both orders.
			return right.LastActivity == nil
		}
		if cmp := compareTime(*left.LastActivity, *right.LastActivity); cmp != 0 {
			return directional(cmp)
		}
	case "added":
		if cmp := compareTime(left.Added, right.Added); cmp != 0 {
			return directional(cmp)
		}
	case "release_date":
		if left.ReleaseDate == nil || right.ReleaseDate == nil {
			if left.ReleaseDate == nil && right.ReleaseDate == nil {
				break
			}
			return right.ReleaseDate == nil
		}
		if cmp := compareTime(*left.ReleaseDate, *right.ReleaseDate); cmp != 0 {
			return directional(cmp)
		}
	case "critic_score":
		if left.CriticScore == nil || right.CriticScore == nil {
			if left.CriticScore == nil && right.CriticScore == nil {
				break
			}
			return right.CriticScore == nil
		}
		if *left.CriticScore != *right.CriticScore {
			return directional(compareInt(*left.CriticScore, *right.CriticScore))
		}
	case "community_score":
		if left.CommunityScore == nil || right.CommunityScore == nil {
			if left.CommunityScore == nil && right.CommunityScore == nil {
				break
			}
			return right.CommunityScore == nil
		}
		if *left.CommunityScore != *right.CommunityScore {
			return directional(compareInt(*left.CommunityScore, *right.CommunityScore))
		}
	}
	return left.ID < right.ID
}

func sortingName(game *gamemodel.Game) string {
	if game.SortingName != "" {
		return game.SortingName
	}
	return game.Name
}

func compareTime(left, right time.Time) int {
	if left.Before(right) {
		return -1
	}
	if left.After(right) {
		return 1
	}
	return 0
}

func compareInt(left, right int) int {
	if left < right {
		return -1
	}
	if left > right {
		return 1
	}
	return 0
}

// compareNames is a case-insensitive natural comparison: numbers sort by value
// and ties fall back to the original spelling so "Game 2" comes before "Game 10".
func compareNames(left, right string) int {
	leftRunes := []rune(strings.ToLower(left))
	rightRunes := []rune(strings.ToLower(right))
	i, j := 0, 0
	for i < len(leftRunes) && j < len(rightRunes) {
		if unicode.IsDigit(leftRunes[i]) && unicode.IsDigit(rightRunes[j]) {
			startLeft, startRight := i, j
			for i < len(leftRunes) && unicode.IsDigit(leftRunes[i]) {
				i++
			}
			for j < len(rightRunes) && unicode.IsDigit(rightRunes[j]) {
				j++
			}
			leftNumber := strings.TrimLeft(string(leftRunes[startLeft:i]), "0")
			rightNumber := strings.TrimLeft(string(rightRunes[startRight:j]), "0")
			if len(leftNumber) != len(rightNumber) {
				if len(leftNumber) < len(rightNumber) {
					return -1
				}
				return 1
			}
			if leftNumber != rightNumber {
				if leftNumber < rightNumber {
					return -1
				}
				return 1
			}
			continue
		}
		if leftRunes[i] != rightRunes[j] {
			if leftRunes[i] < rightRunes[j] {
				return -1
			}
			return 1
		}
		i++
		j++
	}
	if len(leftRunes)-i != len(rightRunes)-j {
		if len(leftRunes)-i < len(rightRunes)-j {
			return -1
		}
		return 1
	}
	if left != right {
		if left < right {
			return -1
		}
		return 1
	}
	return 0
}

type gameQueryStore interface {
	QueryGamesPage(context.Context, gamemodel.GameViewSpec) ([]*gamemodel.Game, int, error)
	QueryGamesCounts(context.Context, gamemodel.GameViewSpec) (gamemodel.GameCounts, []string, error)
	QueryGameGroups(context.Context, gamemodel.GameViewSpec, []string) (map[string][]*gamemodel.Game, error)
	QueryGameClassifierCandidates(context.Context, []string) ([]*gamemodel.Game, error)
}

func (s *Service) getGamesSQL(ctx context.Context, sqlStore gameQueryStore, query gamemodel.GameQuery, fields []string, search string, hidden bool, sortField, sortOrder string) (gamemodel.GamePage, error) {
	s.mu.RLock()
	prefs := s.prefs
	s.mu.RUnlock()

	spec := gamemodel.GameViewSpec{
		Hidden:   hidden,
		Search:   search,
		Sort:     query.Sort,
		Limit:    query.Limit,
		Offset:   query.Offset,
		Unify:    prefs.Unify,
		Priority: append([]string(nil), prefs.Priority...),
	}
	if !hidden {
		spec.Filters = query.Filters
	} else if query.Filters != nil {
		copied := *query.Filters
		copied.Hidden = nil
		spec.Filters = &copied
	}
	if spec.Unify && (sortField == "" || sortField == "name") {
		// Sort already normalized by GetGames; SQL uses raw spec.
		spec.Sort = query.Sort
	}
	_ = sortField
	_ = sortOrder

	if prefs.Unify {
		unifiable := []string{manualSourceID}
		for id, provider := range s.providers {
			if unifiableProvider, ok := provider.(store.UnifiableProvider); ok && unifiableProvider.Unifiable() {
				unifiable = append(unifiable, id)
			}
		}
		sort.Strings(unifiable)
		spec.UnifiablePlugins = unifiable
	}
	for id, provider := range s.providers {
		if _, ok := provider.(store.UnresolvedImportChecker); ok {
			spec.UnresolvedPlugins = append(spec.UnresolvedPlugins, id)
		}
	}
	sort.Strings(spec.UnresolvedPlugins)
	for id := range s.syncedLibraries(ctx) {
		spec.SyncedPlugins = append(spec.SyncedPlugins, id)
	}
	sort.Strings(spec.SyncedPlugins)

	var classifierIDs []string
	for id, provider := range s.providers {
		if _, ok := provider.(store.LibraryClassifier); ok {
			classifierIDs = append(classifierIDs, id)
		}
	}
	if len(classifierIDs) > 0 {
		candidates, err := sqlStore.QueryGameClassifierCandidates(ctx, classifierIDs)
		if err != nil {
			return gamemodel.GamePage{}, err
		}
		for _, game := range candidates {
			provider, ok := s.providers[game.PluginID]
			if !ok {
				continue
			}
			classifier, ok := provider.(store.LibraryClassifier)
			if ok && classifier.IsLibraryExtra(game) {
				spec.ExcludeIDs = append(spec.ExcludeIDs, game.ID)
			}
		}
	}

	base := gamemodel.GameViewSpec{
		ExcludeIDs:        spec.ExcludeIDs,
		UnresolvedPlugins: spec.UnresolvedPlugins,
		SyncedPlugins:     spec.SyncedPlugins,
		Unify:             spec.Unify,
		UnifiablePlugins:  spec.UnifiablePlugins,
		Priority:          spec.Priority,
	}
	counts, sources, err := sqlStore.QueryGamesCounts(ctx, base)
	if err != nil {
		return gamemodel.GamePage{}, err
	}
	items, total, err := sqlStore.QueryGamesPage(ctx, spec)
	if err != nil {
		return gamemodel.GamePage{}, err
	}
	resolved := make([]*gamemodel.Game, 0, len(items))
	if spec.Unify {
		keys := make([]string, 0, len(items))
		keyByID := make(map[string]string, len(items))
		for _, item := range items {
			if s.unifiable(item.PluginID) {
				key := normalizedTitle(item.Name)
				if key != "" {
					groupKey := "t:" + key
					keys = append(keys, groupKey)
					keyByID[item.ID] = groupKey
				}
			}
		}
		groups, err := sqlStore.QueryGameGroups(ctx, spec, keys)
		if err != nil {
			return gamemodel.GamePage{}, err
		}
		for _, item := range items {
			key := keyByID[item.ID]
			group := groups[key]
			if len(group) >= 2 {
				resolved = append(resolved, mergeGames(item, group))
			} else {
				resolved = append(resolved, item)
			}
		}
	} else {
		resolved = items
	}
	projected := make([]map[string]any, 0, len(resolved))
	for _, item := range resolved {
		projected = append(projected, projectGame(item, fields))
	}
	return gamemodel.GamePage{
		Items: projected, Total: total, Limit: query.Limit, Offset: query.Offset,
		Counts: counts, Sources: sources,
	}, nil
}
