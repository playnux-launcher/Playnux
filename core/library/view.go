package library

import (
	"context"
	"encoding/json"
	"slices"
	"sort"
	"strings"

	gamemodel "github.com/playnux/core/game"
	"github.com/playnux/core/sources/contracts"
)

func (s *Service) GameWithVariants(ctx context.Context, id string) (*gamemodel.Game, error) {
	game, err := s.GetGame(ctx, id)
	if err != nil {
		return nil, err
	}
	return s.withVariants(ctx, game), nil
}

func (s *Service) filterImports(ctx context.Context, games []*gamemodel.Game) []*gamemodel.Game {
	synced := s.syncedLibraries(ctx)
	named := s.namedStoreMetadata(ctx, games)
	return slices.DeleteFunc(games, func(game *gamemodel.Game) bool {
		provider, registered := s.providers[game.PluginID]
		if registered {
			if classifier, ok := provider.(store.LibraryClassifier); ok && classifier.IsLibraryExtra(game) {
				return true
			}
			if checker, ok := provider.(store.UnresolvedImportChecker); ok && checker.IsUnresolvedImport(game) {
				if ids, ok := named[game.PluginID]; ok && !ids[game.GameID] {
					return true
				}
			}
		}
		playable, authoritative := synced[game.PluginID]
		return authoritative && !game.IsInstalled && !game.IsCustomGame && !playable[game.GameID]
	})
}

// namedStoreMetadata loads, once per store, the game IDs whose store snapshot
// has a name. A failed lookup keeps the games, like the old per-game check.
func (s *Service) namedStoreMetadata(ctx context.Context, games []*gamemodel.Game) map[string]map[string]bool {
	result := make(map[string]map[string]bool)
	loaded := make(map[string]bool)
	for _, game := range games {
		if loaded[game.PluginID] {
			continue
		}
		provider, registered := s.providers[game.PluginID]
		if !registered {
			continue
		}
		if _, ok := provider.(store.UnresolvedImportChecker); !ok {
			continue
		}
		loaded[game.PluginID] = true
		ids, err := s.db.StoreMetadataNamedIDs(ctx, game.PluginID)
		if err != nil {
			continue
		}
		result[game.PluginID] = ids
	}
	return result
}

func (s *Service) syncedLibraries(ctx context.Context) map[string]map[string]bool {
	result := make(map[string]map[string]bool)
	for id, provider := range s.providers {
		if _, ok := provider.(store.FullLibraryProvider); !ok {
			continue
		}
		raw, err := s.db.GetSetting(ctx, syncedSettingPrefix+id)
		if err != nil {
			continue
		}
		var ids map[string]bool
		if json.Unmarshal([]byte(raw), &ids) == nil {
			result[id] = ids
		}
	}
	return result
}

func (s *Service) applyView(ctx context.Context, games []*gamemodel.Game) []*gamemodel.Game {
	s.mu.RLock()
	prefs := s.prefs
	s.mu.RUnlock()
	groups := make(map[string][]*gamemodel.Game)
	order := make([]string, 0, len(games))
	for _, game := range games {
		if !s.unifiable(game.PluginID) {
			continue
		}
		key := normalizedTitle(game.Name)
		if key == "" {
			continue
		}
		if !prefs.Unify {
			key = game.PluginID + ":" + key
		}
		if _, ok := groups[key]; !ok {
			order = append(order, key)
		}
		groups[key] = append(groups[key], game)
	}

	merged := make(map[*gamemodel.Game]*gamemodel.Game, len(groups))
	used := make(map[*gamemodel.Game]bool, len(groups))
	for _, key := range order {
		group := groups[key]
		if len(group) < 2 {
			continue
		}
		representative := chooseRepresentative(group, prefs.Priority)
		merged[representative] = mergeGames(representative, group)
		for _, game := range group {
			used[game] = true
		}
	}

	result := make([]*gamemodel.Game, 0, len(games))
	for _, game := range games {
		if replacement, ok := merged[game]; ok {
			result = append(result, replacement)
			continue
		}
		if !used[game] {
			result = append(result, game)
		}
	}
	return result
}

func (s *Service) unifiable(id string) bool {
	if id == manualSourceID {
		return true
	}
	provider, ok := s.providers[id]
	if !ok {
		return false
	}
	unifiable, ok := provider.(store.UnifiableProvider)
	return ok && unifiable.Unifiable()
}

func (s *Service) withVariants(ctx context.Context, game *gamemodel.Game) *gamemodel.Game {
	if game == nil {
		return nil
	}
	s.mu.RLock()
	prefs := s.prefs
	s.mu.RUnlock()
	if !s.unifiable(game.PluginID) {
		return game
	}
	games, err := s.db.ListGames(ctx, "all", 0)
	if err != nil {
		return game
	}
	key := normalizedTitle(game.Name)
	var group []*gamemodel.Game
	for _, candidate := range s.filterImports(ctx, games) {
		if (prefs.Unify || candidate.PluginID == game.PluginID) && s.unifiable(candidate.PluginID) && normalizedTitle(candidate.Name) == key {
			group = append(group, candidate)
		}
	}
	if len(group) < 2 {
		return game
	}
	for _, candidate := range group {
		if candidate.ID == game.ID {
			return mergeGames(game, group)
		}
	}
	return game
}

func normalizedTitle(name string) string {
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

func chooseRepresentative(group []*gamemodel.Game, priority []string) *gamemodel.Game {
	rank := make(map[string]int, len(priority))
	for index, id := range priority {
		rank[id] = index
	}
	position := func(index int) int {
		if value, ok := rank[group[index].PluginID]; ok {
			return value
		}
		return len(priority) + 1
	}
	best := 0
	for index := 1; index < len(group); index++ {
		left, right := position(index), position(best)
		if left < right || (left == right && group[index].IsInstalled && !group[best].IsInstalled) {
			best = index
		}
	}
	return group[best]
}

func mergeGames(representative *gamemodel.Game, group []*gamemodel.Game) *gamemodel.Game {
	combined := *representative
	variants := make([]gamemodel.GameVariant, 0, len(group))
	combined.IsInstalled = false
	combined.Favorite = false
	for _, game := range group {
		combined.IsInstalled = combined.IsInstalled || game.IsInstalled
		combined.Favorite = combined.Favorite || game.Favorite
		if game.InstallSize > combined.InstallSize {
			combined.InstallSize = game.InstallSize
		}
		if game.Playtime > combined.Playtime {
			combined.Playtime = game.Playtime
		}
		if game.LastActivity != nil && (combined.LastActivity == nil || game.LastActivity.After(*combined.LastActivity)) {
			last := *game.LastActivity
			combined.LastActivity = &last
		}
		if combined.Description == "" {
			combined.Description = game.Description
		}
		if combined.CoverImage == "" {
			combined.CoverImage = game.CoverImage
		}
		if combined.BackgroundImage == "" {
			combined.BackgroundImage = game.BackgroundImage
		}
		if combined.LogoImage == "" {
			combined.LogoImage = game.LogoImage
		}
		if combined.Icon == "" {
			combined.Icon = game.Icon
		}
		if combined.TrailerURL == "" {
			combined.TrailerURL = game.TrailerURL
		}
		variants = append(variants, gamemodel.GameVariant{
			ID: game.ID, Name: game.Name, Source: game.Source, PluginID: game.PluginID,
			Icon: game.Icon, CoverImage: game.CoverImage, BackgroundImage: game.BackgroundImage,
			LogoImage: game.LogoImage, TrailerURL: game.TrailerURL, IsInstalled: game.IsInstalled,
		})
	}
	sort.SliceStable(variants, func(i, j int) bool { return variants[i].Name < variants[j].Name })
	combined.Variants = variants
	return &combined
}
