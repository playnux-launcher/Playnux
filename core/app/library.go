package app

import (
	"context"
	"encoding/json"
	"errors"
	"sort"
	"strings"

	"github.com/playnux/core/database"
	"github.com/playnux/core/models"
	"github.com/playnux/core/store"
)

const (
	settingLocalSelection = "local.selected"
	settingLibraryUnify   = "library.unify"
	settingLibraryOrder   = "library.priority"
)

// LibrarySettings are the library display preferences.
type LibrarySettings struct {
	Unify    bool     `json:"unify"`
	Priority []string `json:"priority"`
}

// LocalApp is an application installed on the system that the user can add.
type LocalApp struct {
	ID      string `json:"id"`
	Name    string `json:"name"`
	Source  string `json:"source"`
	Icon    string `json:"icon"`
	Added   bool   `json:"added"`
	Running bool   `json:"running"`
}

// LocalApps lists the game apps detected on the system (desktop/Flatpak).
func (c *App) LocalApps(ctx context.Context) []LocalApp {
	local, _ := c.localLibrary()
	if local == nil {
		return nil
	}
	existing := make(map[string]bool)
	if games, err := c.db.ListGames(ctx, "all", 5000); err == nil {
		for _, game := range games {
			existing[game.GameID] = true
		}
	}
	apps := make([]LocalApp, 0)
	for _, game := range local.Candidates() {
		apps = append(apps, LocalApp{
			ID:     game.GameID,
			Name:   game.Name,
			Source: game.Source,
			Icon:   game.Icon,
			Added:  existing[game.GameID],
		})
	}
	return apps
}

// AddLocalApps adds only the selected applications to the library.
func (c *App) AddLocalApps(ctx context.Context, ids []string) ([]*models.Game, error) {
	local, storeID := c.localLibrary()
	if local == nil {
		return nil, errors.New("system game source is not registered")
	}
	selection := append([]string(nil), local.Selection()...)
	seen := make(map[string]bool, len(selection))
	for _, id := range selection {
		seen[id] = true
	}
	for _, id := range ids {
		id = strings.TrimSpace(id)
		if id == "" || seen[id] {
			continue
		}
		seen[id] = true
		selection = append(selection, id)
	}
	if err := c.saveSelection(ctx, selection); err != nil {
		return nil, err
	}
	local.SetSelection(selection)
	return c.manager.Sync(ctx, storeID)
}

func (c *App) saveSelection(ctx context.Context, selection []string) error {
	raw, err := json.Marshal(selection)
	if err != nil {
		return err
	}
	return c.db.SetSetting(ctx, settingLocalSelection, string(raw))
}

func (c *App) loadSelection(ctx context.Context) error {
	local, storeID := c.localLibrary()
	if local == nil {
		return nil
	}
	raw, err := c.db.GetSetting(ctx, settingLocalSelection)
	if err != nil && !errors.Is(err, database.ErrSettingNotFound) {
		return err
	}
	var selection []string
	if err == nil && json.Unmarshal([]byte(raw), &selection) == nil {
		local.SetSelection(selection)
	}

	// Older builds registered desktop shortcuts without the installed flag.
	games, err := c.db.ListGames(ctx, "all", 5000)
	if err != nil {
		return err
	}
	legacy := make(map[string]*models.Game)
	for _, game := range games {
		if game.PluginID == storeID && !game.IsInstalled {
			legacy[game.GameID] = game
		}
	}
	if len(legacy) == 0 {
		return nil
	}
	var repaired []*models.Game
	for _, candidate := range local.Candidates() {
		if game := legacy[candidate.GameID]; game != nil {
			game.IsInstalled = true
			game.Executable, game.Arguments = candidate.Executable, candidate.Arguments
			repaired = append(repaired, game)
		}
	}
	return c.db.UpsertGames(ctx, repaired)
}

// ClearLibrary deletes every imported game, the configured folders, and the
// app selection. Sessions and store keys stay saved.
func (c *App) ClearLibrary(ctx context.Context) error {
	if err := c.db.ClearLibrary(ctx); err != nil {
		return err
	}
	if local, _ := c.localLibrary(); local != nil {
		if err := c.saveFolders(ctx, settingLocalFolders, nil); err != nil {
			return err
		}
		local.SetFolders(nil)
		if err := c.saveSelection(ctx, nil); err != nil {
			return err
		}
		local.SetSelection(nil)
	}
	if emulation, _ := c.emulationLibrary(); emulation != nil {
		if err := c.saveFolders(ctx, settingROMFolders, nil); err != nil {
			return err
		}
		emulation.SetFolders(nil)
		if err := c.saveEmulationFolderProfiles(ctx, nil); err != nil {
			return err
		}
		emulation.SetFolderProfiles(nil)
	}
	return nil
}

// LibrarySettings reads the unification preferences.
func (c *App) LibrarySettings(context.Context) (LibrarySettings, error) {
	c.libraryMu.RLock()
	defer c.libraryMu.RUnlock()
	return LibrarySettings{Unify: c.library.Unify, Priority: append([]string(nil), c.library.Priority...)}, nil
}

// SaveLibrarySettings persists the unify option and the priority order.
func (c *App) SaveLibrarySettings(ctx context.Context, settings LibrarySettings) error {
	priority := cleanPriority(settings.Priority, c.storePriority())
	rawOrder, err := json.Marshal(priority)
	if err != nil {
		return err
	}
	rawUnify, err := json.Marshal(settings.Unify)
	if err != nil {
		return err
	}
	if err := c.db.SetSetting(ctx, settingLibraryOrder, string(rawOrder)); err != nil {
		return err
	}
	if err := c.db.SetSetting(ctx, settingLibraryUnify, string(rawUnify)); err != nil {
		return err
	}
	c.libraryMu.Lock()
	c.library = LibrarySettings{Unify: settings.Unify, Priority: priority}
	c.libraryMu.Unlock()
	return nil
}

func cleanPriority(priority, defaults []string) []string {
	seen := make(map[string]bool)
	result := make([]string, 0, len(priority)+len(defaults))
	for _, id := range priority {
		id = strings.TrimSpace(strings.ToLower(id))
		if id == "" || seen[id] {
			continue
		}
		seen[id] = true
		result = append(result, id)
	}
	for _, id := range defaults {
		if !seen[id] {
			result = append(result, id)
		}
	}
	return result
}

// storePriority builds the initial order from the registered plugins. The user
// stays free to reorder it in the settings.
func (c *App) storePriority() []string {
	ids := append([]string{manualPluginID}, c.providerIDs()...)
	return ids
}

func (c *App) loadLibrarySettings(ctx context.Context) error {
	settings := LibrarySettings{Priority: c.storePriority()}
	if raw, err := c.db.GetSetting(ctx, settingLibraryUnify); err == nil {
		_ = json.Unmarshal([]byte(raw), &settings.Unify)
	}
	if raw, err := c.db.GetSetting(ctx, settingLibraryOrder); err == nil {
		var priority []string
		if json.Unmarshal([]byte(raw), &priority) == nil && len(priority) > 0 {
			settings.Priority = cleanPriority(priority, c.storePriority())
		}
	}
	c.libraryMu.Lock()
	c.library = settings
	c.libraryMu.Unlock()
	return nil
}

// CopyGameArtwork brings the images from another copy of the game (another
// store) to the displayed entry. It is the "which one is featured" of the
// properties.
func (c *App) CopyGameArtwork(ctx context.Context, targetID, sourceID string) (*models.Game, error) {
	if targetID == sourceID {
		return c.GetGame(ctx, targetID)
	}
	source, err := c.db.GetGame(ctx, sourceID)
	if err != nil {
		return nil, err
	}
	fields := map[string]string{
		"icon":       source.Icon,
		"cover":      source.CoverImage,
		"background": source.BackgroundImage,
		"logo":       source.LogoImage,
	}
	for field, image := range fields {
		if strings.TrimSpace(image) == "" {
			continue
		}
		if err := c.db.SetGameArtwork(ctx, targetID, field, image); err != nil {
			return nil, err
		}
	}
	return c.GetGame(ctx, targetID)
}

// ── Title unification ──────────────────────────────────────────────────────

func normalizedTitle(name string) string {
	name = strings.ToLower(strings.TrimSpace(name))
	var builder strings.Builder
	space := false
	for _, char := range name {
		switch {
		case char >= 'a' && char <= 'z', char >= '0' && char <= '9':
			builder.WriteRune(char)
			space = false
		case char >= 'à' && char <= 'ÿ':
			// Keeps accented letters common in titles.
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

func (c *App) unifiablePlugin(id string) bool {
	if id == manualPluginID {
		return true
	}
	provider, ok := c.providers[id]
	if !ok {
		return false
	}
	unifiable, ok := provider.(store.UnifiableProvider)
	return ok && unifiable.Unifiable()
}

func (c *App) applyLibraryView(games []*models.Game) []*models.Game {
	c.libraryMu.RLock()
	settings := c.library
	c.libraryMu.RUnlock()
	groups := make(map[string][]*models.Game)
	order := make([]string, 0, len(games))
	for _, game := range games {
		if !c.unifiablePlugin(game.PluginID) {
			continue
		}
		key := normalizedTitle(game.Name)
		if key == "" {
			continue
		}
		if !settings.Unify {
			key = game.PluginID + ":" + key
		}
		if _, ok := groups[key]; !ok {
			order = append(order, key)
		}
		groups[key] = append(groups[key], game)
	}

	merged := make(map[*models.Game]*models.Game, len(groups))
	used := make(map[*models.Game]bool, len(groups))
	for _, key := range order {
		group := groups[key]
		if len(group) < 2 {
			continue
		}
		representative := chooseRepresentative(group, settings.Priority)
		combined := mergeGames(representative, group)
		merged[representative] = combined
		for _, game := range group {
			used[game] = true
		}
	}

	result := make([]*models.Game, 0, len(games))
	for _, game := range games {
		if replacement, ok := merged[game]; ok {
			result = append(result, replacement)
			continue
		}
		if used[game] {
			continue
		}
		result = append(result, game)
	}
	return result
}

func chooseRepresentative(group []*models.Game, priority []string) *models.Game {
	rank := make(map[string]int, len(priority))
	for index, id := range priority {
		rank[id] = index
	}
	at := func(index int) int {
		if value, ok := rank[group[index].PluginID]; ok {
			return value
		}
		return len(priority) + 1
	}
	best := 0
	for index := 1; index < len(group); index++ {
		left, right := at(index), at(best)
		if left < right {
			best = index
			continue
		}
		if left == right && group[index].IsInstalled && !group[best].IsInstalled {
			best = index
		}
	}
	return group[best]
}

func mergeGames(representative *models.Game, group []*models.Game) *models.Game {
	combined := *representative
	variants := make([]models.GameVariant, 0, len(group))
	combined.IsInstalled = false
	for _, game := range group {
		combined.IsInstalled = combined.IsInstalled || game.IsInstalled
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
		variants = append(variants, models.GameVariant{
			ID:              game.ID,
			Name:            game.Name,
			Source:          game.Source,
			PluginID:        game.PluginID,
			Icon:            game.Icon,
			CoverImage:      game.CoverImage,
			BackgroundImage: game.BackgroundImage,
			LogoImage:       game.LogoImage,
			TrailerURL:      game.TrailerURL,
			IsInstalled:     game.IsInstalled,
		})
	}
	sort.SliceStable(variants, func(i, j int) bool {
		return variants[i].Name < variants[j].Name
	})
	combined.Variants = variants
	return &combined
}

func (c *App) withVariants(ctx context.Context, game *models.Game) *models.Game {
	if game == nil {
		return nil
	}
	c.libraryMu.RLock()
	unify := c.library.Unify
	c.libraryMu.RUnlock()
	if !c.unifiablePlugin(game.PluginID) {
		return game
	}
	games, err := c.db.ListGames(ctx, "all", 5000)
	if err != nil {
		return game
	}
	key := normalizedTitle(game.Name)
	var group []*models.Game
	for _, candidate := range c.filterLibraryImports(ctx, games) {
		if (unify || candidate.PluginID == game.PluginID) && c.unifiablePlugin(candidate.PluginID) && normalizedTitle(candidate.Name) == key {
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
