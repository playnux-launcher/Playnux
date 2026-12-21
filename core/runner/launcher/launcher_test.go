package launcher

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	gamemodel "github.com/playnux/core/game"
	"github.com/playnux/core/sources/contracts"
)

type fakeChecker struct {
	mu      sync.Mutex
	running bool
}

func (f *fakeChecker) Running(*gamemodel.Game) bool {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.running
}

func (f *fakeChecker) set(value bool) {
	f.mu.Lock()
	f.running = value
	f.mu.Unlock()
}

type fakeSink struct {
	slept chan *gamemodel.Game
	woke  chan *gamemodel.Game
}

func (f *fakeSink) Sleep(game *gamemodel.Game) { f.slept <- game }
func (f *fakeSink) Wake(game *gamemodel.Game)  { f.woke <- game }

type localProvider struct{ fakeProvider }

func (localProvider) ID() string { return "linux" }
func (localProvider) LaunchCommand(game *gamemodel.Game) (string, []string, error) {
	return game.Executable, nil, nil
}

type fakeProvider struct{}

func (fakeProvider) ID() string   { return "fake" }
func (fakeProvider) Name() string { return "Fake" }
func (fakeProvider) UseCredentials(context.Context, store.Credentials) error {
	return nil
}
func (fakeProvider) IsAuthenticated() bool { return true }
func (fakeProvider) ListOwnedGames(context.Context) ([]*gamemodel.Game, error) {
	return nil, nil
}
func (fakeProvider) LaunchCommand(*gamemodel.Game) (string, []string, error) {
	return "true", nil, nil
}
func (fakeProvider) InstallCommand(*gamemodel.Game) (string, []string, error) {
	return "", nil, nil
}

func (fakeProvider) UninstallCommand(*gamemodel.Game) (string, []string, error) {
	return "true", nil, nil
}

func TestLaunchSleepsAndWakesWithProcess(t *testing.T) {
	checker := &fakeChecker{running: true}
	sink := &fakeSink{slept: make(chan *gamemodel.Game, 1), woke: make(chan *gamemodel.Game, 1)}
	instance := New(map[string]store.StoreProvider{"fake": fakeProvider{}}, checker, sink)
	instance.PollInterval = 5 * time.Millisecond
	instance.StartTimeout = 100 * time.Millisecond
	instance.ExitGrace = 10 * time.Millisecond
	defer instance.Close()

	game := &gamemodel.Game{ID: "1", GameID: "42", PluginID: "fake", Name: "Fake Game"}
	if err := instance.Launch(game); err != nil {
		t.Fatal(err)
	}

	select {
	case got := <-sink.slept:
		if got.ID != game.ID {
			t.Fatalf("sleep for %q, want %q", got.ID, game.ID)
		}
	case <-time.After(time.Second):
		t.Fatal("Deep Sleep was not enabled")
	}

	checker.set(false)
	select {
	case got := <-sink.woke:
		if got.ID != game.ID {
			t.Fatalf("wake for %q, want %q", got.ID, game.ID)
		}
	case <-time.After(time.Second):
		t.Fatal("Deep Sleep was not disabled")
	}
}

func TestLaunchRejectsDuplicateWhileMonitoring(t *testing.T) {
	checker := &fakeChecker{running: true}
	sink := &fakeSink{slept: make(chan *gamemodel.Game, 1), woke: make(chan *gamemodel.Game, 1)}
	instance := New(map[string]store.StoreProvider{"fake": fakeProvider{}}, checker, sink)
	instance.PollInterval = 5 * time.Millisecond
	instance.ExitGrace = 5 * time.Millisecond
	instance.StartTimeout = 100 * time.Millisecond
	defer instance.Close()

	game := &gamemodel.Game{ID: "1", GameID: "42", PluginID: "fake", Name: "Fake Game"}
	if err := instance.Launch(game); err != nil {
		t.Fatal(err)
	}
	if err := instance.Launch(game); err == nil {
		t.Fatal("expected an error when launching the same game twice")
	}
	checker.set(false)
	<-time.After(50 * time.Millisecond)
}

func TestLaunchReportsUnknownStore(t *testing.T) {
	instance := New(nil, nil, nil)
	instance.Close()
	if err := instance.Launch(&gamemodel.Game{PluginID: "missing", Name: "X"}); err == nil {
		t.Fatal("expected an error for an unknown store")
	}
}

func TestLaunchLocalGameUsesInstallDirectory(t *testing.T) {
	dir := t.TempDir()
	script := filepath.Join(dir, "play.sh")
	if err := os.WriteFile(script, []byte("#!/bin/sh\ncat asset.txt > result.txt\n"), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "asset.txt"), []byte("game data"), 0o600); err != nil {
		t.Fatal(err)
	}
	instance := New(map[string]store.StoreProvider{"linux": localProvider{}}, &fakeChecker{}, nil)
	defer instance.Close()
	game := &gamemodel.Game{
		ID: "local-game", PluginID: "linux", Name: "Local Game",
		Executable: script, InstallDirectory: dir,
	}
	if err := instance.Launch(game); err != nil {
		t.Fatal(err)
	}
	deadline := time.Now().Add(time.Second)
	for time.Now().Before(deadline) {
		content, _ := os.ReadFile(filepath.Join(dir, "result.txt"))
		if string(content) == "game data" {
			return
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Fatal("the game did not find the file relative to the install directory")
}

type diagnosticSink struct {
	fakeSink
	failed chan string
}

func (sink *diagnosticSink) LaunchFailed(_ *gamemodel.Game, message string) { sink.failed <- message }

func TestLaunchReportsProcessFailureWithDiagnostics(t *testing.T) {
	sink := &diagnosticSink{failed: make(chan string, 1)}
	instance := New(map[string]store.StoreProvider{"fake": fakeProvider{}}, &fakeChecker{}, sink)
	defer instance.Close()
	game := &gamemodel.Game{ID: "broken", PluginID: "fake", Name: "Test failure"}
	if err := instance.LaunchWithOptions(game, Options{
		Command:     "/bin/sh",
		CommandArgs: []string{"-c", "printf '%s\\n' 'runtime missing' >&2; exit 7"},
	}); err != nil {
		t.Fatal(err)
	}
	select {
	case message := <-sink.failed:
		if !strings.Contains(message, "exit status 7") || !strings.Contains(message, "runtime missing") {
			t.Fatalf("diagnostics = %q", message)
		}
	case <-time.After(time.Second):
		t.Fatal("the asynchronous error was not recorded")
	}
}

type sessionRecorder struct {
	started chan *gamemodel.Game
	stopped chan *gamemodel.Game
}

func (r *sessionRecorder) GameSessionStarted(game *gamemodel.Game) { r.started <- game }
func (r *sessionRecorder) GameSessionStopped(game *gamemodel.Game) { r.stopped <- game }

func TestSessionSinkReceivesStartAndStopOnClose(t *testing.T) {
	checker := &fakeChecker{running: true}
	sink := &fakeSink{slept: make(chan *gamemodel.Game, 1), woke: make(chan *gamemodel.Game, 1)}
	sessions := &sessionRecorder{started: make(chan *gamemodel.Game, 1), stopped: make(chan *gamemodel.Game, 1)}
	instance := New(map[string]store.StoreProvider{"fake": fakeProvider{}}, checker, sink)
	instance.PollInterval = 5 * time.Millisecond
	instance.StartTimeout = 200 * time.Millisecond
	instance.ExitGrace = 5 * time.Millisecond
	instance.SetSessionSink(sessions)

	game := &gamemodel.Game{ID: "session", GameID: "9", PluginID: "fake", Name: "Session Game"}
	if err := instance.Launch(game); err != nil {
		t.Fatal(err)
	}
	select {
	case got := <-sessions.started:
		if got.ID != game.ID {
			t.Fatalf("started game = %q, want %q", got.ID, game.ID)
		}
	case <-time.After(time.Second):
		t.Fatal("session sink did not receive the start")
	}
	done := make(chan struct{})
	go func() {
		instance.Close()
		close(done)
	}()
	select {
	case got := <-sessions.stopped:
		if got.ID != game.ID {
			t.Fatalf("stopped game = %q, want %q", got.ID, game.ID)
		}
	case <-time.After(time.Second):
		t.Fatal("session sink did not receive the stop on Close")
	}
	select {
	case <-done:
	case <-time.After(time.Second):
		t.Fatal("Close did not return after stopping the monitor")
	}
	select {
	case <-sessions.stopped:
		t.Fatal("duplicate stop event")
	default:
	}
}

func TestFailureHandlerReceivesProcessFailure(t *testing.T) {
	failed := make(chan string, 1)
	checker := &fakeChecker{}
	instance := New(map[string]store.StoreProvider{"fake": fakeProvider{}}, checker, nil)
	instance.SetFailureHandler(func(_ *gamemodel.Game, message string) { failed <- message })
	defer instance.Close()

	game := &gamemodel.Game{ID: "broken-handler", PluginID: "fake", Name: "Test failure"}
	if err := instance.LaunchWithOptions(game, Options{
		Command:     "/bin/sh",
		CommandArgs: []string{"-c", "printf '%s\\n' 'runtime missing' >&2; exit 7"},
	}); err != nil {
		t.Fatal(err)
	}
	select {
	case message := <-failed:
		if !strings.Contains(message, "exit status 7") || !strings.Contains(message, "runtime missing") {
			t.Fatalf("diagnostics = %q", message)
		}
	case <-time.After(time.Second):
		t.Fatal("the failure handler did not receive the process error")
	}
}
