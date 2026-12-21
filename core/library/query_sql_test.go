package library

import (
	"context"
	"reflect"
	"testing"
	"time"

	"github.com/playnux/core/database"
	gamemodel "github.com/playnux/core/game"
	store "github.com/playnux/core/sources/contracts"
)

func sqlTestService(t *testing.T, games []*gamemodel.Game, providers map[string]store.StoreProvider) (*Service, *database.DB) {
	t.Helper()
	db, err := database.Open(":memory:")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = db.Close() })
	now := time.Now()
	for _, game := range games {
		if game.Added.IsZero() {
			game.Added = now
		}
		if game.Modified.IsZero() {
			game.Modified = now
		}
	}
	if err := db.UpsertGames(context.Background(), games); err != nil {
		t.Fatal(err)
	}
	service := New(db, providers)
	service.prefs = Preferences{Unify: false, Priority: []string{"manual", "steam", "gog", "epic"}}
	return service, db
}

func TestGetGamesSQLFiltersPaginationAndCounts(t *testing.T) {
	now := time.Now()
	games := []*gamemodel.Game{
		{ID: "1", GameID: "s1", PluginID: "steam", Source: "Steam", Name: "Game 10", SortingName: "game 10", IsInstalled: true},
		{ID: "2", GameID: "s2", PluginID: "steam", Source: "Steam", Name: "Game 2", SortingName: "game 2", Favorite: true, LastActivity: &now},
		{ID: "3", GameID: "g1", PluginID: "gog", Source: "GOG", Name: "Hidden", SortingName: "hidden", Hidden: true},
		{ID: "4", GameID: "s3", PluginID: "steam", Source: "Steam", Name: "Alpha", SortingName: "alpha"},
	}
	service, _ := sqlTestService(t, games, nil)
	ctx := context.Background()

	page, err := service.GetGames(ctx, gamemodel.GameQuery{
		Sort:   &gamemodel.GameSort{Field: "name", Order: "asc"},
		Limit:  2,
		Offset: 1,
	})
	if err != nil {
		t.Fatal(err)
	}
	if page.Total != 3 || len(page.Items) != 2 {
		t.Fatalf("total=%d items=%d", page.Total, len(page.Items))
	}
	if got := itemNames(page); !reflect.DeepEqual(got, []string{"Game 2", "Game 10"}) {
		t.Fatalf("natural page = %v", got)
	}
	if page.Counts != (gamemodel.GameCounts{All: 3, Installed: 1, Favorites: 1, Recent: 1}) {
		t.Fatalf("counts = %+v", page.Counts)
	}
	if !reflect.DeepEqual(page.Sources, []string{"steam"}) {
		t.Fatalf("sources = %v", page.Sources)
	}

	page, err = service.GetGames(ctx, gamemodel.GameQuery{
		Filters: &gamemodel.GameFilters{Installed: boolPointer(true), Favorite: boolPointer(true)},
	})
	if err != nil {
		t.Fatal(err)
	}
	if page.Total != 0 || len(page.Items) != 0 {
		t.Fatalf("combined filters = %v", itemNames(page))
	}

	page, err = service.GetGames(ctx, gamemodel.GameQuery{
		Filters: &gamemodel.GameFilters{Hidden: boolPointer(true)},
		Fields:  []string{"id", "name", "cover"},
	})
	if err != nil {
		t.Fatal(err)
	}
	if page.Total != 1 || len(page.Items) != 1 || page.Items[0]["name"] != "Hidden" {
		t.Fatalf("hidden page = %v", page.Items)
	}
	if len(page.Items[0]) != 3 {
		t.Fatalf("projection = %v", page.Items[0])
	}
	if page.Counts.All != 3 {
		t.Fatalf("hidden counts = %+v", page.Counts)
	}

	page, err = service.GetGames(ctx, gamemodel.GameQuery{Search: "gam", Limit: 1})
	if err != nil {
		t.Fatal(err)
	}
	if page.Total != 2 || len(page.Items) != 1 || page.Items[0]["name"] != "Game 10" {
		t.Fatalf("search page = %v total=%d", itemNames(page), page.Total)
	}
}

func TestGetGamesSQLUnifiesGroupsAndFiltersMergedFields(t *testing.T) {
	now := time.Now()
	games := []*gamemodel.Game{
		{ID: "s1", GameID: "s1", PluginID: "steam", Source: "Steam", Name: "Hades", SortingName: "hades", IsInstalled: true, CoverImage: "steam-cover"},
		{ID: "g1", GameID: "g1", PluginID: "gog", Source: "GOG", Name: "Hades", SortingName: "hades", Favorite: true, LastActivity: &now},
		{ID: "e1", GameID: "e1", PluginID: "epic", Source: "Epic", Name: "Celeste", SortingName: "celeste"},
	}
	providers := map[string]store.StoreProvider{
		"steam": &fakeProvider{id: "steam", unifiable: true},
		"gog":   &fakeProvider{id: "gog", unifiable: true},
		"epic":  &fakeProvider{id: "epic", unifiable: true},
	}
	service, _ := sqlTestService(t, games, providers)
	service.prefs = Preferences{Unify: true, Priority: []string{"steam", "gog", "epic"}}
	ctx := context.Background()

	page, err := service.GetGames(ctx, gamemodel.GameQuery{})
	if err != nil {
		t.Fatal(err)
	}
	if page.Total != 2 {
		t.Fatalf("unified total = %d, want 2", page.Total)
	}
	if page.Counts != (gamemodel.GameCounts{All: 2, Installed: 1, Favorites: 1, Recent: 1}) {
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
		t.Fatalf("unified favorite filter = %v", got)
	}
	page, err = service.GetGames(ctx, gamemodel.GameQuery{Filters: &gamemodel.GameFilters{Source: []string{"gog"}}})
	if err != nil {
		t.Fatal(err)
	}
	if got := itemNames(page); !reflect.DeepEqual(got, []string{"Hades"}) {
		t.Fatalf("unified source filter = %v", got)
	}
	page, err = service.GetGames(ctx, gamemodel.GameQuery{Search: "hades", Sort: &gamemodel.GameSort{Field: "playtime", Order: "desc"}})
	if err != nil {
		t.Fatal(err)
	}
	if got := itemNames(page); !reflect.DeepEqual(got, []string{"Hades"}) {
		t.Fatalf("unified search = %v", got)
	}
}

func TestGetGamesSQLRespectsUnresolvedImports(t *testing.T) {
	provider := &unresolvedProvider{
		fakeProvider: &fakeProvider{id: "steam"},
		unresolved:   func(game *gamemodel.Game) bool { return game.GameID == "unresolved" },
	}
	games := []*gamemodel.Game{
		{ID: "named", GameID: "named", PluginID: "steam", Source: "Steam", Name: "Named"},
		{ID: "unresolved", GameID: "unresolved", PluginID: "steam", Source: "Steam", Name: "Unresolved"},
	}
	db, err := database.Open(":memory:")
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	now := time.Now()
	games[0].Added, games[0].Modified = now, now
	games[1].Added, games[1].Modified = now, now
	if err := db.UpsertStoreGames(context.Background(), games[:1]); err != nil {
		t.Fatal(err)
	}
	if err := db.UpsertGames(context.Background(), games[1:]); err != nil {
		t.Fatal(err)
	}
	service := New(db, map[string]store.StoreProvider{"steam": provider})
	page, err := service.GetGames(context.Background(), gamemodel.GameQuery{})
	if err != nil {
		t.Fatal(err)
	}
	if page.Total != 1 || len(page.Items) != 1 || page.Items[0]["name"] != "Named" {
		t.Fatalf("resolved import = %v", page.Items)
	}
	if page.Counts.All != 1 {
		t.Fatalf("counts = %+v", page.Counts)
	}
}

func TestGetGamesSQLManyRowsLimitsPage(t *testing.T) {
	games := make([]*gamemodel.Game, 0, 2000)
	for index := 0; index < 2000; index++ {
		games = append(games, &gamemodel.Game{
			ID:          "id-" + leftPad(index),
			GameID:      "gid-" + leftPad(index),
			PluginID:    "steam",
			Source:      "Steam",
			Name:        "Game " + leftPad(index),
			SortingName: "game " + leftPad(index),
		})
	}
	service, _ := sqlTestService(t, games, nil)
	page, err := service.GetGames(context.Background(), gamemodel.GameQuery{
		Fields: []string{"id", "name"},
		Limit:  50,
		Offset: 0,
	})
	if err != nil {
		t.Fatal(err)
	}
	if page.Total != 2000 || len(page.Items) != 50 {
		t.Fatalf("total=%d items=%d", page.Total, len(page.Items))
	}
	if page.Counts.All != 2000 {
		t.Fatalf("counts = %+v", page.Counts)
	}
}

func leftPad(value int) string {
	digits := []byte("000000")
	for index := len(digits) - 1; index >= 0 && value > 0; index-- {
		digits[index] = byte('0' + value%10)
		value /= 10
	}
	return string(digits)
}

func TestGetGamesNestedFiltersSQL(t *testing.T) {
	recent := time.Now()
	games := []*gamemodel.Game{
		{ID: "1", GameID: "s1", PluginID: "steam", Source: "Steam", Name: "InstalledFavorite", IsInstalled: true, Favorite: true},
		{ID: "2", GameID: "s2", PluginID: "steam", Source: "Steam", Name: "InstalledOnly", IsInstalled: true},
		{ID: "3", GameID: "g1", PluginID: "gog", Source: "GOG", Name: "GogFavorite", Favorite: true, LastActivity: &recent},
		{ID: "4", GameID: "e1", PluginID: "epic", Source: "Epic", Name: "EpicPlain"},
	}
	providers := map[string]store.StoreProvider{
		"steam": &fakeProvider{id: "steam", unifiable: true},
		"gog":   &fakeProvider{id: "gog", unifiable: true},
		"epic":  &fakeProvider{id: "epic", unifiable: true},
	}
	service, _ := sqlTestService(t, games, providers)
	service.prefs = Preferences{Unify: true, Priority: []string{"steam", "gog", "epic"}}
	ctx := context.Background()

	// Any of (source gog) or (favorite true and installed false).
	query := gamemodel.GameQuery{Filters: &gamemodel.GameFilters{Any: []gamemodel.GameFilters{
		{Source: []string{"gog"}},
		{Favorite: boolPointer(true), Installed: boolPointer(false)},
	}}}
	page, err := service.GetGames(ctx, query)
	if err != nil {
		t.Fatal(err)
	}
	if got := itemNames(page); !reflect.DeepEqual(got, []string{"GogFavorite"}) {
		t.Fatalf("any filter = %v", got)
	}

	// All: installed and not favorite.
	query = gamemodel.GameQuery{Filters: &gamemodel.GameFilters{All: []gamemodel.GameFilters{
		{Installed: boolPointer(true)},
		{Not: &gamemodel.GameFilters{Favorite: boolPointer(true)}},
	}}}
	page, err = service.GetGames(ctx, query)
	if err != nil {
		t.Fatal(err)
	}
	if got := itemNames(page); !reflect.DeepEqual(got, []string{"InstalledOnly"}) {
		t.Fatalf("all/not filter = %v", got)
	}

	// Source matched across unified variants, not only the representative.
	query = gamemodel.GameQuery{Filters: &gamemodel.GameFilters{Any: []gamemodel.GameFilters{
		{Source: []string{"steam"}},
		{Source: []string{"epic"}},
	}}}
	page, err = service.GetGames(ctx, query)
	if err != nil {
		t.Fatal(err)
	}
	if page.Total != 3 || findItem(page, "InstalledFavorite") == nil || findItem(page, "InstalledOnly") == nil || findItem(page, "EpicPlain") == nil || findItem(page, "GogFavorite") != nil {
		t.Fatalf("unified nested source filter = %v", itemNames(page))
	}
}

func TestGetGamesNestedFiltersFallback(t *testing.T) {
	store := &fakeStore{games: []*gamemodel.Game{
		{ID: "1", GameID: "s1", PluginID: "steam", Name: "Alpha", IsInstalled: true, Favorite: true},
		{ID: "2", GameID: "g1", PluginID: "gog", Name: "Beta", IsInstalled: true},
		{ID: "3", GameID: "e1", PluginID: "epic", Name: "Gamma"},
	}}
	service := New(store, nil)
	page, err := service.GetGames(context.Background(), gamemodel.GameQuery{Filters: &gamemodel.GameFilters{
		Not: &gamemodel.GameFilters{Source: []string{"steam"}},
		Any: []gamemodel.GameFilters{{Favorite: boolPointer(true)}, {Source: []string{"gog"}}},
	}})
	if err != nil {
		t.Fatal(err)
	}
	if got := itemNames(page); !reflect.DeepEqual(got, []string{"Beta"}) {
		t.Fatalf("fallback nested filters = %v", got)
	}
}
