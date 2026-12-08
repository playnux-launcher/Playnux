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

	"github.com/playnux/core/models"
	"github.com/playnux/core/store"
)

// ProcessChecker reports whether the game is running. In production it is the
// /proc Scanner; in tests it can be a deterministic fake.
type ProcessChecker interface {
	Running(game *models.Game) bool
}

// Sink receives the gameplay state transitions. The Wails layer implements the
// visual freeze; the launcher knows no interface details.
type Sink interface {
	Sleep(game *models.Game)
	Wake(game *models.Game)
}

// Launcher keeps at most one monitor per game.
type Launcher struct {
	providers map[string]store.StoreProvider
	checker   ProcessChecker
	sink      Sink

	PollInterval time.Duration
	StartTimeout time.Duration
	ExitGrace    time.Duration

	mu      sync.Mutex
	running map[string]bool
	closed  bool
}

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

func (l *Launcher) Launch(game *models.Game) error {
	return l.LaunchWithOptions(game, Options{})
}

func (l *Launcher) LaunchWithOptions(game *models.Game, options Options) error {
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
			command, args, err = provider.LaunchCommand(game)
			if err != nil {
				l.unmarkRunning(game.ID)
				return err
			}
		}
		if command == "" && strings.TrimSpace(game.Executable) != "" {
			// Local and manual games carry the ready command in the game itself.
			command, args = game.Executable, append([]string(nil), game.Arguments...)
		}
		if command == "" {
			l.unmarkRunning(game.ID)
			return fmt.Errorf("launcher: no command provided for %s", game.Name)
		}
	}
	cmd := exec.Command(command, append(args, options.Arguments...)...)
	if command == game.Executable && filepath.IsAbs(game.InstallDirectory) {
		cmd.Dir = game.InstallDirectory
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
		reporter, ok := l.sink.(interface{ LaunchFailed(*models.Game, string) })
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

func (l *Launcher) monitor(game *models.Game, failed <-chan struct{}) {
	defer l.unmarkRunning(game.ID)

	deadline := time.Now().Add(l.StartTimeout)
	for time.Now().Before(deadline) && !l.isClosed() {
		select {
		case <-failed:
			return
		default:
		}
		if l.checker.Running(game) {
			l.sleep(game)
			l.waitUntilStopped(game)
			l.wake(game)
			return
		}
		l.pause()
	}
}

// waitUntilStopped requires a few negative reads in a row so the UI is not
// woken up during a Proton or store launcher process handoff.
func (l *Launcher) waitUntilStopped(game *models.Game) {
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

func (l *Launcher) sleep(game *models.Game) {
	if l.sink != nil {
		l.sink.Sleep(game)
	}
}

func (l *Launcher) wake(game *models.Game) {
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

func (noopChecker) Running(*models.Game) bool { return false }
