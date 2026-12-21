package app

import (
	"context"
	"path/filepath"
	"sync"
	"testing"
	"time"

	"github.com/playnux/core/database"
	gamemodel "github.com/playnux/core/game"
)

type recordingGameplaySink struct {
	mu      sync.Mutex
	started []string
	updated []string
	stopped []string
	failed  []string
}

func (s *recordingGameplaySink) GameplaySessionStarted(game *gamemodel.Game) {
	s.mu.Lock()
	s.started = append(s.started, game.ID)
	s.mu.Unlock()
}

func (s *recordingGameplaySink) GameplaySessionUpdated(game *gamemodel.Game) {
	s.mu.Lock()
	s.updated = append(s.updated, game.ID)
	s.mu.Unlock()
}

func (s *recordingGameplaySink) GameplaySessionStopped(game *gamemodel.Game) {
	s.mu.Lock()
	s.stopped = append(s.stopped, game.ID)
	s.mu.Unlock()
}

func (s *recordingGameplaySink) GameplayLaunchFailed(game *gamemodel.Game, message string) {
	s.mu.Lock()
	s.failed = append(s.failed, game.Name+": "+message)
	s.mu.Unlock()
}

func (s *recordingGameplaySink) counts() (started, updated, stopped, failed int) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return len(s.started), len(s.updated), len(s.stopped), len(s.failed)
}

func sessionTestGame() *gamemodel.Game {
	return &gamemodel.Game{ID: "session-game", GameID: "42", PluginID: "steam", Source: "Steam", Name: "Session Game"}
}

func storedGame(t *testing.T, core *App, id string) *gamemodel.Game {
	t.Helper()
	game, err := core.db.GetGame(context.Background(), id)
	if err != nil {
		t.Fatal(err)
	}
	return game
}

func TestPlaySessionIsTrackedOnceAndFlushedOnStop(t *testing.T) {
	previous := sessionCheckpointInterval
	sessionCheckpointInterval = 10 * time.Millisecond
	t.Cleanup(func() { sessionCheckpointInterval = previous })

	core, err := NewWithProviders(":memory:", nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer core.Close()
	ctx := context.Background()
	game := sessionTestGame()
	if err := core.db.UpsertGames(ctx, []*gamemodel.Game{game}); err != nil {
		t.Fatal(err)
	}
	sink := &recordingGameplaySink{}
	core.SetGameplaySink(sink)

	// Duplicate starts for the same game must not create a second session.
	core.GameSessionStarted(game)
	core.GameSessionStarted(game)
	time.Sleep(60 * time.Millisecond)
	core.GameSessionStopped(game)

	started, updated, stopped, _ := sink.counts()
	if started != 1 || stopped != 1 {
		t.Fatalf("events = started %d, updated %d, stopped %d; want one start and one stop", started, updated, stopped)
	}
	if updated == 0 {
		t.Fatal("expected at least one checkpoint update")
	}
	saved := storedGame(t, core, game.ID)
	if saved.PlayCount != 1 {
		t.Fatalf("play count = %d, want 1", saved.PlayCount)
	}

	// A second stop without a start is ignored.
	core.GameSessionStopped(game)
	started, _, stopped, _ = sink.counts()
	if started != 1 || stopped != 1 {
		t.Fatalf("second stop changed events: started %d, stopped %d", started, stopped)
	}
}

func TestCloseFlushesActiveSessionBeforeDatabaseCloses(t *testing.T) {
	previous := sessionCheckpointInterval
	sessionCheckpointInterval = 20 * time.Millisecond
	t.Cleanup(func() { sessionCheckpointInterval = previous })

	dbPath := filepath.Join(t.TempDir(), "playnux.db")
	core, err := NewWithProviders(dbPath, nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()
	game := sessionTestGame()
	if err := core.db.UpsertGames(ctx, []*gamemodel.Game{game}); err != nil {
		t.Fatal(err)
	}
	sink := &recordingGameplaySink{}
	core.SetGameplaySink(sink)

	core.GameSessionStarted(game)
	time.Sleep(40 * time.Millisecond)
	if err := core.Close(); err != nil {
		t.Fatal(err)
	}

	started, updated, stopped, _ := sink.counts()
	if started != 1 || updated == 0 || stopped != 0 {
		t.Fatalf("close events = started %d, updated %d, stopped %d", started, updated, stopped)
	}
	db, err := database.Open(dbPath)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	saved, err := db.GetGame(ctx, game.ID)
	if err != nil {
		t.Fatal(err)
	}
	if saved.PlayCount != 1 {
		t.Fatalf("play count after close = %d, want 1", saved.PlayCount)
	}
}

func TestLaunchFailureIsPublishedThroughGameplaySink(t *testing.T) {
	core, err := NewWithProviders(":memory:", nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer core.Close()
	sink := &recordingGameplaySink{}
	core.SetGameplaySink(sink)
	game := sessionTestGame()
	core.launchFailed(game, "exit status 7")
	_, _, _, failed := sink.counts()
	if failed != 1 {
		t.Fatalf("failure events = %d, want 1", failed)
	}
}
