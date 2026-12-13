// Package gameproc locates a game's process in Linux's /proc.
//
// Playnux injects nothing into the game: to know when to enable Deep Sleep,
// we compare the user's processes with the install directory and with the
// variables Steam/Heroic export when starting the game.
package gameproc

import (
	"os"
	"path/filepath"
	"strconv"
	"strings"

	gamemodel "github.com/playnux/core/game"
)

// Process is a point-in-time reading of a system process.
type Process struct {
	PID     int
	Cmdline []string
	Env     map[string]string
	Cwd     string
	Zombie  bool
}

// Scanner reads the processes under ProcRoot. In production ProcRoot is
// "/proc"; in tests it can point to a temporary directory.
type Scanner struct {
	ProcRoot string
	// Exclude allows ignoring known PIDs (for example, Playnux itself).
	Exclude map[int]bool
}

func NewScanner() *Scanner {
	return &Scanner{ProcRoot: "/proc"}
}

// Find returns the PID of the first process that looks like the game.
func (s *Scanner) Find(game *gamemodel.Game) (int, bool) {
	if game == nil {
		return 0, false
	}
	for _, process := range s.List() {
		if s.Exclude[process.PID] || process.Zombie {
			continue
		}
		if Match(game, process) {
			return process.PID, true
		}
	}
	return 0, false
}

// Running reports whether any instance of the game is still active.
func (s *Scanner) Running(game *gamemodel.Game) bool {
	_, ok := s.Find(game)
	return ok
}

// List reads every numeric process under ProcRoot.
func (s *Scanner) List() []Process {
	root := s.ProcRoot
	if root == "" {
		root = "/proc"
	}
	entries, err := os.ReadDir(root)
	if err != nil {
		return nil
	}

	processes := make([]Process, 0, len(entries))
	for _, entry := range entries {
		if !entry.IsDir() {
			continue
		}
		pid, err := strconv.Atoi(entry.Name())
		if err != nil || pid <= 0 {
			continue
		}
		process := readProcess(root, pid)
		if len(process.Cmdline) == 0 {
			continue
		}
		processes = append(processes, process)
	}
	return processes
}

func readProcess(root string, pid int) Process {
	dir := filepath.Join(root, strconv.Itoa(pid))
	process := Process{PID: pid, Env: map[string]string{}}

	if raw, err := os.ReadFile(filepath.Join(dir, "cmdline")); err == nil {
		for _, part := range strings.Split(string(raw), "\x00") {
			if part != "" {
				process.Cmdline = append(process.Cmdline, part)
			}
		}
	}
	if len(process.Cmdline) == 0 {
		return process
	}

	if raw, err := os.ReadFile(filepath.Join(dir, "environ")); err == nil {
		for _, entry := range strings.Split(string(raw), "\x00") {
			key, value, ok := strings.Cut(entry, "=")
			if ok && key != "" {
				process.Env[key] = value
			}
		}
	}
	if cwd, err := os.Readlink(filepath.Join(dir, "cwd")); err == nil {
		process.Cwd = cwd
	}
	if raw, err := os.ReadFile(filepath.Join(dir, "stat")); err == nil {
		// The third field is the state; the process name may contain spaces and
		// parentheses, so the last ")" is used as the anchor.
		if idx := strings.LastIndexByte(string(raw), ')'); idx >= 0 {
			fields := strings.Fields(string(raw)[idx+1:])
			process.Zombie = len(fields) > 0 && fields[0] == "Z"
		}
	}
	return process
}

// Match applies the generic rule: the process runs from inside the game
// folder. Store-specific rules come from the plugin's ProcessMatcher.
func Match(game *gamemodel.Game, process Process) bool {
	if game == nil {
		return false
	}

	dir := strings.TrimSpace(game.InstallDirectory)
	if dir == "" {
		return false
	}
	dir = filepath.Clean(dir)
	for _, arg := range process.Cmdline {
		if pathWithin(arg, dir) {
			return true
		}
	}
	if process.Cwd != "" && pathWithin(process.Cwd, dir) {
		return true
	}
	return false
}

// pathWithin compares a path (including Wine arguments with drive prefixes,
// such as Z:\home\user\...) with the install directory. The comparison
// ignores case because Wine prefixes are case-insensitive.
func pathWithin(candidate, dir string) bool {
	candidate = strings.TrimSpace(strings.Trim(candidate, `"'`))
	if candidate == "" || dir == "" {
		return false
	}
	// Wine arguments use "\"; normalize them for the comparison.
	normalized := strings.ReplaceAll(candidate, `\`, "/")
	dir = strings.ReplaceAll(dir, `\`, "/")
	if strings.HasPrefix(normalized, "Z:") {
		normalized = normalized[2:]
	}
	normalized = strings.TrimRight(filepath.Clean(normalized), "/")
	dir = strings.TrimRight(filepath.Clean(dir), "/")
	if normalized == "" || dir == "" {
		return false
	}
	lowerCandidate := strings.ToLower(normalized)
	lowerDir := strings.ToLower(dir)
	return lowerCandidate == lowerDir || strings.HasPrefix(lowerCandidate, lowerDir+"/")
}
