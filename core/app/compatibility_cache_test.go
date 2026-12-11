package app

import (
	"context"
	"encoding/json"
	"errors"
	"path/filepath"
	"sync/atomic"
	"testing"
	"time"

	"github.com/playnux/core/models"
	"github.com/playnux/core/pluginapi"
)

type cachedTestPlugin struct {
	fakeCompatibilityPlugin
	calls atomic.Int32
	err   error
}

func (p *cachedTestPlugin) WithSettings(map[string]string) pluginapi.CompatibilityPlugin {
	return p
}
func (p *cachedTestPlugin) Configured() bool                     { return true }
func (p *cachedTestPlugin) CompatibilityCacheTTL() time.Duration { return 14 * 24 * time.Hour }
func (p *cachedTestPlugin) Lookup(context.Context, pluginapi.GameRef) (map[string]any, error) {
	p.calls.Add(1)
	return p.value, p.err
}

func TestCompatibilityCachePersistsAndFallsBackOffline(t *testing.T) {
	ctx := context.Background()
	path := filepath.Join(t.TempDir(), "playnux.db")
	plugin := &cachedTestPlugin{}
	plugin.value = map[string]any{"info": "known report", "private": "not declared"}
	open := func() *App {
		t.Helper()
		core, err := newApp(path, nil, nil, nil, []pluginapi.Plugin{plugin})
		if err != nil {
			t.Fatal(err)
		}
		return core
	}
	game := &models.Game{ID: "cached-game", GameID: "123", PluginID: "steam", Name: "Example"}
	read := func(core *App, stale bool) {
		t.Helper()
		response, err := core.GameCompatibility(ctx, game.ID)
		if err != nil || len(response.Blocks) != 1 {
			t.Fatalf("lookup: %+v, %v", response, err)
		}
		block := response.Blocks[0]
		if block.Stale != stale || block.CheckedAt == nil || len(block.Fields) != 1 ||
			block.Fields[0].Value != "known report" {
			t.Fatalf("unexpected compatibility block: %+v", block)
		}
	}

	core := open()
	if err := core.db.UpsertGames(ctx, []*models.Game{game}); err != nil {
		core.Close()
		t.Fatal(err)
	}
	read(core, false)
	if err := core.Close(); err != nil {
		t.Fatal(err)
	}

	plugin.err = errors.New("offline")
	core = open()
	defer core.Close()
	read(core, false)
	if plugin.calls.Load() != 1 {
		t.Fatalf("a fresh cache should survive restart; got %d requests", plugin.calls.Load())
	}
	raw, err := core.db.GetPluginData(ctx, plugin.Manifest().ID, "game", game.ID, compatibilityCacheKey)
	if err != nil {
		t.Fatal(err)
	}
	var cached cachedCompatibility
	if err := json.Unmarshal(raw, &cached); err != nil {
		t.Fatal(err)
	}
	if _, exists := cached.Values["private"]; exists {
		t.Fatal("undeclared value was cached")
	}
	cached.CheckedAt = time.Now().Add(-15 * 24 * time.Hour)
	core.saveCompatibility(ctx, plugin.Manifest().ID, game.ID, cached)
	read(core, true)
	deadline := time.Now().Add(2 * time.Second)
	for {
		raw, err = core.db.GetPluginData(ctx, plugin.Manifest().ID, "game", game.ID, compatibilityCacheKey)
		if err == nil && json.Unmarshal(raw, &cached) == nil && !cached.RetryAfter.IsZero() {
			break
		}
		if time.Now().After(deadline) {
			t.Fatal("background refresh did not record its retry delay")
		}
		time.Sleep(5 * time.Millisecond)
	}
	response, err := core.GameCompatibility(ctx, game.ID)
	if err != nil || len(response.Blocks) != 1 || response.Blocks[0].Error != "offline" || len(response.Blocks[0].Fields) != 0 {
		t.Fatalf("failed plugin should be disabled with an error block: %+v, %v", response, err)
	}
	if plugin.calls.Load() != 2 {
		t.Fatalf("disabled plugin should not be called again; got %d requests", plugin.calls.Load())
	}
}
