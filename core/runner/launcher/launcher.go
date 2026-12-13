// Package launcher starts games through the stores' official URIs and monitors
// the resulting process to enable and disable Deep Sleep.
package launcher

import (
	"fmt"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"time"

	gamemodel "github.com/playnux/core/game"
	"github.com/playnux/core/sources/contracts"
)

// ProcessChecker reports whether the game is running. In production it is the
// /proc Scanner; in tests it can be a deterministic fake.
type ProcessChecker interface {
	Running(game *gamemodel.Game) bool
}

// Sink receives the gameplay state transitions. The Wails layer implements the
// visual freeze; the launcher knows no interface details.
type Sink interface {
	Sleep(game *gamemodel.Game)
	Wake(game *gamemodel.Game)
}

// SessionSink optionally receives the start and end of a detected game process.
type SessionSink interface {
	GameSessionStarted(game *gamemodel.Game)
	GameSessionStopped(game *gamemodel.Game)
}

// Launcher keeps at most one monitor per game.
type Launcher struct {
	providers map[string]store.StoreProvider
	checker   ProcessChecker
	sink      Sink

	PollInterval time.Duration
	StartTimeout time.Duration
	ExitGrace    time.Duration

	mu            sync.Mutex
	running       map[string]bool
	closed        bool
	pluginFailure func(string, error)
}

func (l *Launcher) SetPluginFailureHandler(handler func(string, error)) { l.pluginFailure = handler }

// New creates the launcher. A nil sink disables only the Deep Sleep
// notifications, which is useful when testing command startup.
func New(providers map[string]store.StoreProvider, checker ProcessChecker, sink Sink) *Launcher {
	if checker == nil {
		checker = noopChecker{}
	}
	return &Launcher{
		providers:    providers,
		checker:      checker,
		sink:         sink,
		PollInterval: time.Second,
		StartTimeout: 2 * time.Minute,
		ExitGrace:    3 * time.Second,
		running:      map[string]bool{},
	}
}

// Launch starts the store command and returns as soon as the process is
// created. The gameplay monitor keeps running in the background.
type Options struct {
	Directory   string            `json:"directory"`
	Arguments   []string          `json:"arguments"`
	Runner      string            `json:"runner,omitempty"`
	ProtonPath  string            `json:"proton_path,omitempty"`
	Command     string            `json:"-"`
	CommandArgs []string          `json:"-"`
	Environment map[string]string `json:"-"`
}

func (l *Launcher) Launch(game *gamemodel.Game) error {
	return l.LaunchWithOptions(game, Options{})
}

func (l *Launcher) LaunchWithOptions(game *gamemodel.Game, options Options) error {
	if game == nil {
		return fmt.Errorf("launcher: invalid game")
	}
	provider := l.providers[game.PluginID]
	if !l.markRunning(game.ID) {
		return fmt.Errorf("launcher: %s is already running", game.Name)
	}

	command := options.Command
	args := append([]string(nil), options.CommandArgs...)
	if command == "" {
		// A custom Proton/Wine runner does not need the store client to be
		// installed; only fall back to the provider when no override exists.
		if provider != nil {
			var err error
			command, args, err = guardedLaunchCommand(provider, game)
			if err != nil {
				l.unmarkRunning(game.ID)
				if l.pluginFailure != nil {
					l.pluginFailure(game.PluginID, err)
				}
				return err
			}
		}
		if command == "" && strings.TrimSpace(game.Executable) != "" {
			// Local and manual games carry the ready command in the game itself.
			command, args = game.Executable, append([]string(nil), game.Arguments...)
		}
		if command == "" {
			l.unmarkRunning(game.ID)
			err := fmt.Errorf("plugin %s did not provide a launch command for %s", game.PluginID, game.Name)
			if provider != nil && l.pluginFailure != nil {
				l.pluginFailure(game.PluginID, err)
			}
			return err
		}
	}
	cmd := exec.Command(command, append(args, options.Arguments...)...)
	workingDirectory := game.WorkingDirectory
	if workingDirectory == "" && command == game.Executable {
		workingDirectory = game.InstallDirectory
	}
	if filepath.IsAbs(workingDirectory) {
		cmd.Dir = workingDirectory
	}
	if options.Directory != "" {
		cmd.Dir = options.Directory
	}
	if len(options.Environment) > 0 {
		cmd.Env = append(cmd.Env, cmd.Environ()...)
		for key, value := range options.Environment {
			cmd.Env = append(cmd.Env, key+"="+value)
		}
	}
	var diagnostics stderrTail
	cmd.Stderr = &diagnostics
	cmd.WaitDelay = time.Second
	if err := cmd.Start(); err != nil {
		l.unmarkRunning(game.ID)
		return fmt.Errorf("launcher: failed to start %s: %w", game.Name, err)
	}
	failed := make(chan struct{})
	go func() {
		err := cmd.Wait()
		exit, ok := err.(*exec.ExitError)
		if !ok {
			return
		}
		close(failed)
		reporter, ok := l.sink.(interface{ LaunchFailed(*gamemodel.Game, string) })
		if !ok {
			return
		}
		if exit.ExitCode() > 0 {
			message := err.Error()
			if output := strings.TrimSpace(string(diagnostics)); output != "" {
				message += "\n" + output
			}
			reporter.LaunchFailed(game, message)
		}
	}()

	go l.monitor(game, failed)
	return nil
}

func guardedLaunchCommand(provider store.StoreProvider, game *gamemodel.Game) (command string, args []string, err error) {
	defer func() {
		if recovered := recover(); recovered != nil {
			err = fmt.Errorf("plugin panic: %v", recovered)
		}
	}()
	return provider.LaunchCommand(game)
}

type stderrTail []byte

func (tail *stderrTail) Write(data []byte) (int, error) {
	const maxBytes = 2048
	n := len(data)
	if n >= maxBytes {
		*tail = append((*tail)[:0], data[n-maxBytes:]...)
		return n, nil
	}
	if excess := len(*tail) + n - maxBytes; excess > 0 {
		*tail = (*tail)[:copy(*tail, (*tail)[excess:])]
	}
	*tail = append(*tail, data...)
	return n, nil
}

// Close stops the monitors. The game processes are not terminated.
func (l *Launcher) Close() {
	l.mu.Lock()
	l.closed = true
	l.mu.Unlock()
}

func (l *Launcher) monitor(game *gamemodel.Game, failed <-chan struct{}) {
	defer l.unmarkRunning(game.ID)

	deadline := time.Now().Add(l.StartTimeout)
	for time.Now().Before(deadline) && !l.isClosed() {
		select {
		case <-failed:
			return
		default:
		}
		if l.checker.Running(game) {
			sessionSink, hasSessionSink := l.sink.(SessionSink)
			if hasSessionSink {
				sessionSink.GameSessionStarted(game)
			}
			l.sleep(game)
			l.waitUntilStopped(game)
			if hasSessionSink {
				sessionSink.GameSessionStopped(game)
			}
			l.wake(game)
			return
		}
		l.pause()
	}
}

// waitUntilStopped requires a few negative reads in a row so the UI is not
// woken up during a Proton or store launcher process handoff.
func (l *Launcher) waitUntilStopped(game *gamemodel.Game) {
	missing := 0
	for !l.isClosed() {
		l.pause()
		if l.checker.Running(game) {
			missing = 0
			continue
		}
		missing++
		if time.Duration(missing)*l.PollInterval >= l.ExitGrace {
			return
		}
	}
}

func (l *Launcher) sleep(game *gamemodel.Game) {
	if l.sink != nil {
		l.sink.Sleep(game)
	}
}

func (l *Launcher) wake(game *gamemodel.Game) {
	if l.sink != nil {
		l.sink.Wake(game)
	}
}

func (l *Launcher) pause() {
	interval := l.PollInterval
	if interval <= 0 {
		interval = time.Second
	}
	time.Sleep(interval)
}

func (l *Launcher) isClosed() bool {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.closed
}

func (l *Launcher) markRunning(id string) bool {
	l.mu.Lock()
	defer l.mu.Unlock()
	if l.closed || l.running[id] {
		return false
	}
	l.running[id] = true
	return true
}

func (l *Launcher) unmarkRunning(id string) {
	l.mu.Lock()
	delete(l.running, id)
	l.mu.Unlock()
}

type noopChecker struct{}

func (noopChecker) Running(*gamemodel.Game) bool { return false }
