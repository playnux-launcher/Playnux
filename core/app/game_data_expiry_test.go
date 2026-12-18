package app

import (
	"context"
	"encoding/json"
	"errors"
	"testing"
	"time"

	gamemodel "github.com/playnux/core/game"
	"github.com/playnux/core/plugins/api"
)

type expiryTestPlugin struct {
	api   pluginapi.GameDataAPI
	calls int
	fail  bool
}

func (p *expiryTestPlugin) Manifest() pluginapi.Manifest {
	return pluginapi.Manifest{
		APIVersion: pluginapi.SupportedAPIVersion,
		ID:         "expiry-test",
		Name:       "Expiry test",
		Version:    "1.0.0",
		Kind:       pluginapi.KindUtility,
		DataFields: []pluginapi.PluginDataField{{
			Key: "value", Entity: pluginapi.EntityGame, Label: "Value", Type: "text",
		}},
	}
}

func TestDisplayReadDoesNotStartMetadataLookups(t *testing.T) {
	plugin := &expiryTestPlugin{}
	core, err := newApp(":memory:", nil, nil, nil, []pluginapi.Plugin{plugin})
	if err != nil {
		t.Fatal(err)
	}
	defer core.Close()
	ctx := context.Background()
	game := &gamemodel.Game{ID: "on-demand-game", GameID: "2", PluginID: "steam", Name: "Example"}
	if err := core.db.UpsertGames(ctx, []*gamemodel.Game{game}); err != nil {
		t.Fatal(err)
	}
	if _, err := core.GetGameData(ctx, game.ID); err != nil {
		t.Fatal(err)
	}
	if len(core.gameDataJobs) != 0 {
		t.Fatal("plugin API read should not enqueue refreshes")
	}
	view, err := core.GetGameData(ctx, game.ID)
	if err != nil {
		t.Fatal(err)
	}
	if string(view.Game["name"]) != `"Example"` || plugin.calls != 0 || len(core.gameDataJobs) != 0 {
		t.Fatalf("display read should be read-only: view=%+v calls=%d queued=%d", view, plugin.calls, len(core.gameDataJobs))
	}
}

func (p *expiryTestPlugin) SetGameDataAPI(api pluginapi.GameDataAPI) { p.api = api }

func (p *expiryTestPlugin) RefreshGameData(ctx context.Context, gameID string) error {
	p.calls++
	if p.fail {
		return errors.New("temporary source error")
	}
	expires := time.Now().UTC().Add(24 * time.Hour)
	_, err := p.api.AddGameData(ctx, gameID, pluginapi.GameDataUpdate{
		Fields:    map[string]json.RawMessage{"value": json.RawMessage(`"fresh"`)},
		ExpiresAt: &expires,
	})
	return err
}

func setupExpiredGame(t *testing.T, fail bool) (*App, *expiryTestPlugin, string) {
	t.Helper()
	plugin := &expiryTestPlugin{fail: fail}
	core, err := newApp(":memory:", nil, nil, nil, []pluginapi.Plugin{plugin})
	if err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()
	game := &gamemodel.Game{ID: "expiry-game", GameID: "1", PluginID: "steam", Name: "Example"}
	if err := core.db.UpsertGames(ctx, []*gamemodel.Game{game}); err != nil {
		core.Close()
		t.Fatal(err)
	}
	past := time.Now().UTC().Add(-time.Hour)
	if err := core.db.SavePluginGameData(ctx, plugin.Manifest().ID, game.ID, map[string]json.RawMessage{
		"value": json.RawMessage(`"old"`),
	}, past.Add(-24*time.Hour), &past); err != nil {
		core.Close()
		t.Fatal(err)
	}
	return core, plugin, game.ID
}

func TestExpiredDataIsQueuedOnceAndRefreshedInWorker(t *testing.T) {
	core, plugin, gameID := setupExpiredGame(t, false)
	defer core.Close()
	if err := core.RefreshExpiredPluginGameData(context.Background()); err != nil {
		t.Fatal(err)
	}
	if plugin.calls != 0 || len(core.gameDataJobs) != 1 {
		t.Fatalf("scan should queue, not run, network work: calls=%d jobs=%d", plugin.calls, len(core.gameDataJobs))
	}
	if err := core.RefreshExpiredPluginGameData(context.Background()); err != nil {
		t.Fatal(err)
	}
	if len(core.gameDataJobs) != 1 {
		t.Fatalf("same job was queued twice: %d", len(core.gameDataJobs))
	}
	job := <-core.gameDataJobs
	core.processGameDataJob(context.Background(), job)
	core.finishGameDataJob(job)
	if plugin.calls != 1 {
		t.Fatalf("worker refresh calls = %d", plugin.calls)
	}
	view, err := core.GetGameData(context.Background(), gameID, "expiry-test")
	if err != nil {
		t.Fatal(err)
	}
	if string(view.Plugins["expiry-test"].Fields["value"]) != `"fresh"` {
		t.Fatalf("refresh result not persisted: %+v", view)
	}
}

type compatRefreshPlugin struct {
	api   pluginapi.GameDataAPI
	calls int
}

func (*compatRefreshPlugin) Manifest() pluginapi.Manifest {
	return pluginapi.Manifest{
		APIVersion: pluginapi.SupportedAPIVersion,
		ID:         "compat-refresh",
		Name:       "Compatibility refresh test",
		Version:    "1.0.0",
		Kind:       pluginapi.KindCompatibility,
	}
}

func (p *compatRefreshPlugin) SetGameDataAPI(api pluginapi.GameDataAPI) { p.api = api }
func (*compatRefreshPlugin) Configured() bool                             { return true }
func (p *compatRefreshPlugin) RefreshGameData(context.Context, string) error {
	p.calls++
	return nil
}

func TestNewGamesQueueCompatibilityRefreshInBackground(t *testing.T) {
	plugin := &compatRefreshPlugin{}
	core, err := newApp(":memory:", nil, nil, nil, []pluginapi.Plugin{plugin})
	if err != nil {
		t.Fatal(err)
	}
	defer core.Close()
	ctx := context.Background()
	fresh := &gamemodel.Game{ID: "fresh-compat-game", GameID: "10", PluginID: "steam", Name: "Fresh"}
	known := &gamemodel.Game{ID: "known-compat-game", GameID: "11", PluginID: "steam", Name: "Known"}
	if err := core.db.UpsertGames(ctx, []*gamemodel.Game{fresh, known}); err != nil {
		t.Fatal(err)
	}
	if err := core.db.SavePluginGameData(ctx, "compat-refresh", known.ID, map[string]json.RawMessage{
		"status": json.RawMessage(`"done"`),
	}, time.Now().UTC(), nil); err != nil {
		t.Fatal(err)
	}

	core.queueCompatibilityRefreshes(ctx, []*gamemodel.Game{fresh, known})
	if plugin.calls != 0 || len(core.gameDataJobs) != 1 {
		t.Fatalf("import hook should only queue missing snapshots: calls=%d jobs=%d", plugin.calls, len(core.gameDataJobs))
	}
	core.queueCompatibilityRefreshes(ctx, []*gamemodel.Game{fresh})
	if len(core.gameDataJobs) != 1 {
		t.Fatalf("queued refresh duplicated: %d", len(core.gameDataJobs))
	}
	job := <-core.gameDataJobs
	if job.PluginID != "compat-refresh" || job.GameID != fresh.ID {
		t.Fatalf("unexpected job: %+v", job)
	}
	core.processGameDataJob(ctx, job)
	core.finishGameDataJob(job)
	if plugin.calls != 1 {
		t.Fatalf("worker calls = %d", plugin.calls)
	}
	if _, disabled := core.pluginDisabled("compat-refresh"); disabled {
		t.Fatal("background compatibility refresh must never disable the plugin")
	}
}

func TestFailedExpiryRefreshKeepsPreviousSnapshot(t *testing.T) {
	core, plugin, gameID := setupExpiredGame(t, true)
	defer core.Close()
	if err := core.RefreshExpiredPluginGameData(context.Background()); err != nil {
		t.Fatal(err)
	}
	job := <-core.gameDataJobs
	core.processGameDataJob(context.Background(), job)
	core.finishGameDataJob(job)
	if plugin.calls != 1 {
		t.Fatalf("refresh calls = %d", plugin.calls)
	}
	if _, disabled := core.pluginDisabled(plugin.Manifest().ID); disabled {
		t.Fatal("transient refresh failure must not disable the plugin")
	}
	if !core.queueGameDataRefresh(plugin.Manifest().ID, gameID) || len(core.gameDataJobs) != 0 {
		t.Fatal("failed pair should observe the retry cooldown")
	}
	view, err := core.GetGameData(context.Background(), gameID, "expiry-test")
	if err != nil {
		t.Fatal(err)
	}
	if string(view.Plugins["expiry-test"].Fields["value"]) != `"old"` {
		t.Fatalf("failed refresh changed saved snapshot: %+v", view)
	}
}

func TestOpeningExistingGameQueuesMissingCompatibilityRefresh(t *testing.T) {
	plugin := &compatRefreshPlugin{}
	core, err := newApp(":memory:", nil, nil, nil, []pluginapi.Plugin{plugin})
	if err != nil {
		t.Fatal(err)
	}
	defer core.Close()
	ctx := context.Background()
	game := &gamemodel.Game{ID: "existing-game", GameID: "620", PluginID: "steam", Name: "Portal 2"}
	if err := core.db.UpsertGames(ctx, []*gamemodel.Game{game}); err != nil {
		t.Fatal(err)
	}
	core.QueueGameCompatibilityRefresh(ctx, game.ID)
	core.QueueGameCompatibilityRefresh(ctx, game.ID)
	if len(core.gameDataJobs) != 1 {
		t.Fatalf("existing game should queue one compatibility refresh, jobs=%d", len(core.gameDataJobs))
	}
	job := <-core.gameDataJobs
	if job.PluginID != "compat-refresh" || job.GameID != game.ID {
		t.Fatalf("unexpected job: %+v", job)
	}
	core.processGameDataJob(ctx, job)
	core.finishGameDataJob(job)
	if plugin.calls != 1 {
		t.Fatalf("worker calls = %d", plugin.calls)
	}
}
