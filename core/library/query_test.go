package library

import (
	"context"
	"errors"
	"reflect"
	"sort"
	"strings"
	"testing"
	"time"

	gamemodel "github.com/playnux/core/game"
	store "github.com/playnux/core/sources/contracts"
)

// fakeStore is an in-memory Store that also counts the calls the library makes.
type fakeStore struct {
	games       []*gamemodel.Game
	settings    map[string]string
	named       map[string]map[string]bool
	listCalls   int
	searchCalls int
	namedCalls  int
}

func (f *fakeStore) UpsertGames(_ context.Context, games []*gamemodel.Game) error {
	f.games = append(f.games, games...)
	return nil
}

func (f *fakeStore) ListGames(_ context.Context, filter string, limit int) ([]*gamemodel.Game, error) {
	f.listCalls++
	hidden := strings.EqualFold(filter, "hidden")
	var result []*gamemodel.Game
	for _, game := range f.games {
		if game.Hidden != hidden {
			continue
		}
		switch strings.ToLower(strings.TrimSpace(filter)) {
		case "installed":
			if !game.IsInstalled {
				continue
			}
		case "favorites":
			if !game.Favorite {
				continue
			}
		case "recent":
			if game.LastActivity == nil {
				continue
			}
		}
		result = append(result, game)
	}
	sort.SliceStable(result, func(i, j int) bool {
		left, right := sortingName(result[i]), sortingName(result[j])
		if left != right {
			return left < right
		}
		return result[i].ID < result[j].ID
	})
	if limit > 0 && limit < len(result) {
		result = result[:limit]
	}
	return result, nil
}

func (f *fakeStore) SearchGamesIn(_ context.Context, term string, hidden bool, limit int) ([]*gamemodel.Game, error) {
	f.searchCalls++
	needle := strings.ToLower(term)
	var result []*gamemodel.Game
	for _, game := range f.games {
		if game.Hidden != hidden {
			continue
		}
		if strings.Contains(strings.ToLower(game.Name), needle) {
			result = append(result, game)
		}
	}
	sort.SliceStable(result, func(i, j int) bool {
		left, right := sortingName(result[i]), sortingName(result[j])
		if left != right {
			return left < right
		}
		return result[i].ID < result[j].ID
	})
	if limit > 0 && limit < len(result) {
		result = result[:limit]
	}
	return result, nil
}

func (f *fakeStore) GetGame(_ context.Context, id string) (*gamemodel.Game, error) {
	for _, game := range f.games {
		if game.ID == id {
			return game, nil
		}
	}
	return nil, errors.New("game not found")
}

func (f *fakeStore) RecordGameSession(context.Context, string, uint64, bool) error { return nil }

func (f *fakeStore) StoreMetadataNamedIDs(_ context.Context, pluginID string) (map[string]bool, error) {
	f.namedCalls++
	if f.named == nil {
		return map[string]bool{}, nil
	}
	if ids, ok := f.named[pluginID]; ok {
		return ids, nil
	}
	return map[string]bool{}, nil
}

func (f *fakeStore) SetGameArtwork(context.Context, string, string, string) error { return nil }

func (f *fakeStore) ClearLibrary(context.Context) error { return nil }

func (f *fakeStore) GetSetting(_ context.Context, key string) (string, error) {
	if value, ok := f.settings[key]; ok {
		return value, nil
	}
	return "", errors.New("setting not found")
}

func (f *fakeStore) SetSetting(_ context.Context, key, value string) error {
	if f.settings == nil {
		f.settings = make(map[string]string)
	}
	f.settings[key] = value
	return nil
}

type fakeProvider struct {
	id        string
	unifiable bool
}

func (p *fakeProvider) ID() string   { return p.id }
func (p *fakeProvider) Name() string { return p.id }
func (p *fakeProvider) UseCredentials(context.Context, store.Credentials) error {
	return nil
}
func (p *fakeProvider) ListOwnedGames(context.Context) ([]*gamemodel.Game, error) {
	return nil, nil
}
func (p *fakeProvider) LaunchCommand(*gamemodel.Game) (string, []string, error) {
	return "", nil, nil
}
func (p *fakeProvider) InstallCommand(*gamemodel.Game) (string, []string, error) {
	return "", nil, nil
}
func (p *fakeProvider) UninstallCommand(*gamemodel.Game) (string, []string, error) {
	return "", nil, nil
}
func (p *fakeProvider) Unifiable() bool { return p.unifiable }

type unresolvedProvider struct {
	*fakeProvider
	unresolved func(*gamemodel.Game) bool
}

func (p *unresolvedProvider) IsUnresolvedImport(game *gamemodel.Game) bool {
	return p.unresolved(game)
}

type resettableLocalProvider struct {
	*fakeProvider
	selection  []string
	clearCalls int
}

func (p *resettableLocalProvider) Candidates() []*gamemodel.Game { return nil }
func (p *resettableLocalProvider) Selection() []string           { return p.selection }
func (p *resettableLocalProvider) SetSelection(ids []string)     { p.selection = ids }
func (p *resettableLocalProvider) ClearLibrarySelection(context.Context) error {
	p.clearCalls++
	p.selection = nil
	return nil
}

func TestClearResetsSelectedLocalSourceOnly(t *testing.T) {
	data := &fakeStore{settings: map[string]string{selectionSetting: `["old-app"]`}}
	local := &resettableLocalProvider{fakeProvider: &fakeProvider{id: "linux"}, selection: []string{"old-app"}}
	emulation := &fakeProvider{id: "emulation"}
	service := New(data, map[string]store.StoreProvider{"linux": local, "emulation": emulation})

	if err := service.Clear(context.Background()); err != nil {
		t.Fatal(err)
	}
	if local.clearCalls != 1 || len(local.Selection()) != 0 {
		t.Fatalf("local reset calls=%d selection=%v, want one reset and empty selection", local.clearCalls, local.Selection())
	}
	if data.settings[selectionSetting] != "null" {
		t.Fatalf("legacy local selection = %q, want null", data.settings[selectionSetting])
	}
	if _, ok := any(emulation).(store.LibrarySelectionResetter); ok {
		t.Fatal("emulation provider must not implement the library selection reset capability")
	}
}

func boolPointer(value bool) *bool { return &value }

func TestGetGamesDefaultsReturnFullLibrary(t *testing.T) {
	recent := time.Now().Add(-time.Hour)
	store := &fakeStore{
		settings: map[string]string{},
		games: []*gamemodel.Game{
			{ID: "1", GameID: "s1", PluginID: "steam", Source: "Steam", Name: "Beta", IsInstalled: true, Favorite: true, LastActivity: &recent, Description: "desc"},
			{ID: "2", GameID: "g1", PluginID: "gog", Source: "GOG", Name: "Zeta"},
			{ID: "3", GameID: "h1", PluginID: "steam", Source: "Steam", Name: "Hidden", Hidden: true},
		},
	}
	service := New(store, nil)

	page, err := service.GetGames(context.Background(), gamemodel.GameQuery{})
	if err != nil {
		t.Fatal(err)
	}
	if page.Total != 2 || len(page.Items) != 2 {
		t.Fatalf("total=%d items=%d, want 2", page.Total, len(page.Items))
	}
	if page.Items[0]["name"] != "Beta" || page.Items[1]["name"] != "Zeta" {
		t.Fatalf("order = %v, %v", page.Items[0]["name"], page.Items[1]["name"])
	}
	if page.Counts != (gamemodel.GameCounts{All: 2, Installed: 1, Favorites: 1, Recent: 1}) {
		t.Fatalf("counts = %+v", page.Counts)
	}
	if !reflect.DeepEqual(page.Sources, []string{"gog", "steam"}) {
		t.Fatalf("sources = %v", page.Sources)
	}
	if page.Items[0]["description"] != "desc" {
		t.Fatalf("default projection lost description: %v", page.Items[0])
	}
	if _, ok := page.Items[0]["cover_image"]; !ok {
		t.Fatalf("default projection lost cover_image: %v", page.Items[0])
	}
}

func TestGetGamesCombinesFiltersAndSearch(t *testing.T) {
	recent := time.Now().Add(-time.Hour)
	store := &fakeStore{
		games: []*gamemodel.Game{
			{ID: "1", GameID: "s1", PluginID: "steam", Source: "Steam", Name: "Alpha", IsInstalled: true, Favorite: true, LastActivity: &recent},
			{ID: "2", GameID: "g1", PluginID: "gog", Source: "GOG", Name: "Beta", IsInstalled: true},
			{ID: "3", GameID: "s2", PluginID: "steam", Source: "Steam", Name: "Gamma", Favorite: true},
			{ID: "4", GameID: "s3", PluginID: "steam", Source: "Steam", Name: "Delta", IsInstalled: true, Favorite: true},
		},
	}
	service := New(store, nil)
	ctx := context.Background()

	page, err := service.GetGames(ctx, gamemodel.GameQuery{
		Filters: &gamemodel.GameFilters{
			Installed: boolPointer(true),
			Favorite:  boolPointer(true),
			Source:    []string{"steam"},
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	if got := itemNames(page); !reflect.DeepEqual(got, []string{"Alpha", "Delta"}) {
		t.Fatalf("combined filters = %v", got)
	}

	page, err = service.GetGames(ctx, gamemodel.GameQuery{
		Search:  "alp",
		Filters: &gamemodel.GameFilters{Installed: boolPointer(true)},
	})
	if err != nil {
		t.Fatal(err)
	}
	if got := itemNames(page); !reflect.DeepEqual(got, []string{"Alpha"}) {
		t.Fatalf("search+filter = %v", got)
	}
	if store.searchCalls != 1 {
		t.Fatalf("search calls = %d, want 1", store.searchCalls)
	}

	page, err = service.GetGames(ctx, gamemodel.GameQuery{
		Search:  "beta",
		Filters: &gamemodel.GameFilters{Source: []string{"steam"}},
	})
	if err != nil {
		t.Fatal(err)
	}
	if page.Total != 0 || len(page.Items) != 0 {
		t.Fatalf("search+source mismatch = %v", itemNames(page))
	}
}

func TestGetGamesProjectionAndHidden(t *testing.T) {
	store := &fakeStore{
		games: []*gamemodel.Game{
			{ID: "1", GameID: "s1", PluginID: "steam", Source: "Steam", Name: "Visible", Description: "long"},
			{ID: "2", GameID: "s2", PluginID: "steam", Source: "Steam", Name: "Hidden", Hidden: true},
		},
	}
	service := New(store, nil)
	ctx := context.Background()

	page, err := service.GetGames(ctx, gamemodel.GameQuery{
		Fields:  []string{"id", "name", "cover"},
		Filters: &gamemodel.GameFilters{Hidden: boolPointer(true)},
	})
	if err != nil {
		t.Fatal(err)
	}
	if page.Total != 1 || len(page.Items) != 1 {
		t.Fatalf("hidden page = %v", page.Items)
	}
	item := page.Items[0]
	if len(item) != 3 || item["id"] != "2" || item["name"] != "Hidden" || item["cover_image"] != "" {
		t.Fatalf("projected hidden item = %v", item)
	}
	if _, found := item["description"]; found {
		t.Fatalf("projection included description: %v", item)
	}
	// Counts and sources still describe the normal library.
	if page.Counts.All != 1 {
		t.Fatalf("counts with hidden page = %+v", page.Counts)
	}
	if !reflect.DeepEqual(page.Sources, []string{"steam"}) {
		t.Fatalf("sources with hidden page = %v", page.Sources)
	}

	if _, err := service.GetGames(ctx, gamemodel.GameQuery{Fields: []string{"password"}}); err == nil || !strings.Contains(err.Error(), "unsupported game field") {
		t.Fatalf("unknown field error = %v", err)
	}
}

func TestGetGamesSortPaginationAndValidation(t *testing.T) {
	store := &fakeStore{
		games: []*gamemodel.Game{
			{ID: "1", GameID: "1", PluginID: "steam", Source: "Steam", Name: "Game 10", Playtime: 10},
			{ID: "2", GameID: "2", PluginID: "steam", Source: "Steam", Name: "Game 2", Playtime: 20},
			{ID: "3", GameID: "3", PluginID: "steam", Source: "Steam", Name: "Game 1", Playtime: 30},
		},
	}
	service := New(store, nil)
	ctx := context.Background()

	page, err := service.GetGames(ctx, gamemodel.GameQuery{
		Sort:   &gamemodel.GameSort{Field: "playtime", Order: "desc"},
		Limit:  2,
		Offset: 1,
	})
	if err != nil {
		t.Fatal(err)
	}
	if page.Total != 3 || len(page.Items) != 2 {
		t.Fatalf("pagination total=%d items=%d", page.Total, len(page.Items))
	}
	if got := itemNames(page); !reflect.DeepEqual(got, []string{"Game 2", "Game 10"}) {
		t.Fatalf("playtime page = %v", got)
	}

	page, err = service.GetGames(ctx, gamemodel.GameQuery{Sort: &gamemodel.GameSort{Field: "name", Order: "asc"}})
	if err != nil {
		t.Fatal(err)
	}
	if got := itemNames(page); !reflect.DeepEqual(got, []string{"Game 1", "Game 2", "Game 10"}) {
		t.Fatalf("natural name sort = %v", got)
	}

	page, err = service.GetGames(ctx, gamemodel.GameQuery{Offset: 10})
	if err != nil {
		t.Fatal(err)
	}
	if page.Items == nil || len(page.Items) != 0 {
		t.Fatalf("page past the end = %#v", page.Items)
	}

	if _, err := service.GetGames(ctx, gamemodel.GameQuery{Sort: &gamemodel.GameSort{Field: "source"}}); err == nil {
		t.Fatal("unsupported sort field should fail")
	}
	if _, err := service.GetGames(ctx, gamemodel.GameQuery{Sort: &gamemodel.GameSort{Field: "name", Order: "sideways"}}); err == nil {
		t.Fatal("unsupported sort order should fail")
	}
	if _, err := service.GetGames(ctx, gamemodel.GameQuery{Limit: -1}); err == nil {
		t.Fatal("negative limit should fail")
	}
}

func TestGetGamesUnifiesAndFiltersMergedGames(t *testing.T) {
	data := &fakeStore{
		games: []*gamemodel.Game{
			{ID: "s1", GameID: "s1", PluginID: "steam", Source: "Steam", Name: "Hades", IsInstalled: true},
			{ID: "g1", GameID: "g1", PluginID: "gog", Source: "GOG", Name: "Hades", Favorite: true},
			{ID: "e1", GameID: "e1", PluginID: "epic", Source: "Epic", Name: "Celeste"},
		},
	}
	providers := map[string]store.StoreProvider{
		"steam": &fakeProvider{id: "steam", unifiable: true},
		"gog":   &fakeProvider{id: "gog", unifiable: true},
		"epic":  &fakeProvider{id: "epic", unifiable: true},
	}
	service := New(data, providers)
	service.prefs = Preferences{Unify: true, Priority: []string{"steam", "gog", "epic"}}
	ctx := context.Background()

	page, err := service.GetGames(ctx, gamemodel.GameQuery{})
	if err != nil {
		t.Fatal(err)
	}
	if page.Total != 2 {
		t.Fatalf("unified total = %d, want 2", page.Total)
	}
	if page.Counts != (gamemodel.GameCounts{All: 2, Installed: 1, Favorites: 1}) {
		t.Fatalf("unified counts = %+v", page.Counts)
	}
	hades := findItem(page, "Hades")
	if hades == nil {
		t.Fatalf("missing unified Hades: %v", itemNames(page))
	}
	if hades["plugin_id"] != "steam" || hades["is_installed"] != true || hades["favorite"] != true {
		t.Fatalf("merged fields = %v", hades)
	}
	variants, ok := hades["variants"].([]gamemodel.GameVariant)
	if !ok || len(variants) != 2 {
		t.Fatalf("variants = %#v", hades["variants"])
	}

	page, err = service.GetGames(ctx, gamemodel.GameQuery{Filters: &gamemodel.GameFilters{Favorite: boolPointer(true)}})
	if err != nil {
		t.Fatal(err)
	}
	if got := itemNames(page); !reflect.DeepEqual(got, []string{"Hades"}) {
		t.Fatalf("favorite filter = %v", got)
	}

	page, err = service.GetGames(ctx, gamemodel.GameQuery{Filters: &gamemodel.GameFilters{Source: []string{"gog"}}})
	if err != nil {
		t.Fatal(err)
	}
	if got := itemNames(page); !reflect.DeepEqual(got, []string{"Hades"}) {
		t.Fatalf("variant source filter = %v", got)
	}
}

func TestGetGamesDoesNotQueryMetadataPerGame(t *testing.T) {
	games := make([]*gamemodel.Game, 0, 25)
	for index := 0; index < 25; index++ {
		games = append(games, &gamemodel.Game{
			ID:       "id-" + string(rune('a'+index%26)),
			GameID:   "tool-" + string(rune('a'+index%26)),
			PluginID: "linux",
			Source:   "Linux",
			Name:     "Tool " + string(rune('a'+index%26)),
		})
	}
	data := &fakeStore{
		games: games,
		named: map[string]map[string]bool{"linux": {"tool-a": true}},
	}
	provider := &unresolvedProvider{
		fakeProvider: &fakeProvider{id: "linux"},
		unresolved:   func(*gamemodel.Game) bool { return true },
	}
	service := New(data, map[string]store.StoreProvider{"linux": provider})

	page, err := service.GetGames(context.Background(), gamemodel.GameQuery{})
	if err != nil {
		t.Fatal(err)
	}
	if page.Total != 1 || page.Items[0]["name"] != "Tool a" {
		t.Fatalf("resolved import = %v", itemNames(page))
	}
	if data.namedCalls != 1 {
		t.Fatalf("metadata batch calls = %d, want 1", data.namedCalls)
	}
	if data.listCalls != 1 {
		t.Fatalf("library list calls = %d, want 1", data.listCalls)
	}
}

func itemNames(page gamemodel.GamePage) []string {
	names := make([]string, 0, len(page.Items))
	for _, item := range page.Items {
		name, _ := item["name"].(string)
		names = append(names, name)
	}
	return names
}

func findItem(page gamemodel.GamePage, name string) map[string]any {
	for _, item := range page.Items {
		if item["name"] == name {
			return item
		}
	}
	return nil
}
