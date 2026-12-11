package app

import (
	"context"
	"io"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"github.com/playnux/core/models"
	"github.com/playnux/core/runner/gameproc"
	"github.com/playnux/core/store"
)

type GameRuntime struct {
	Configured string `json:"configured"`
	Automatic  string `json:"automatic"`
	Running    string `json:"running"`
	LastUsed   string `json:"last_used,omitempty"`
}

func (c *App) GameRuntime(ctx context.Context, id string) (GameRuntime, error) {
	game, err := c.GetGame(ctx, id)
	if err != nil {
		return GameRuntime{}, err
	}
	automatic := c.automaticRunner(game)
	var configured, lastUsed string
	if provider, ok := c.providers[game.PluginID]; ok {
		if reporter, ok := provider.(store.RuntimeReporter); ok {
			report := pluginValue(c, game.PluginID, game.PluginID, func() store.RuntimeReport { return reporter.Runtime(game) })
			if report.Automatic != "" {
				automatic = report.Automatic
			}
			configured = report.Configured
			lastUsed = report.LastUsed
		}
	}
	result := GameRuntime{Configured: configured, Automatic: automatic, LastUsed: lastUsed}
	if result.Configured == "" {
		result.Configured = c.configuredRunner(ctx, game, automatic)
	}
	for _, process := range gameproc.NewScanner().List() {
		if process.Zombie || !c.matchesProcess(game, process) {
			continue
		}
		if name := c.runningProcessName(game, process); name != "" {
			result.Running = name
			break
		}
	}
	return result, nil
}

// configuredRuntime describes the runner without knowing the store: it uses the
// location reported by the plugin and the game's own executable.
func (c *App) configuredRuntime(game *models.Game) string {
	if locator := c.installLocator(game); locator != nil {
		if install, ok := locator.LocateInstall(game.GameID); ok {
			if strings.EqualFold(install.Platform, "linux") {
				return "Native Linux"
			}
			if name := strings.TrimSpace(install.WineName); name != "" {
				return name
			}
			if name := runnerFromPath(install.WineBinary); name != "" {
				return name
			}
			if strings.EqualFold(install.Platform, "windows") {
				return "Windows · client-managed runner"
			}
		}
	}
	if executable := strings.TrimSpace(game.Executable); executable != "" {
		if name := runnerFromPath(executable); name != "" {
			return name
		}
		return "Native Linux"
	}
	switch installedPlatform(game) {
	case "linux":
		return "Native Linux"
	case "windows":
		return "Windows · client-managed runner"
	}
	return ""
}

func installedPlatform(game *models.Game) string {
	if !game.IsInstalled || game.InstallDirectory == "" {
		return ""
	}
	var linux, windows bool
	_ = filepath.WalkDir(game.InstallDirectory, func(path string, entry os.DirEntry, err error) error {
		if err != nil {
			return nil
		}
		if entry.IsDir() {
			relative, _ := filepath.Rel(game.InstallDirectory, path)
			if relative != "." && strings.Count(relative, string(filepath.Separator)) >= 2 {
				return filepath.SkipDir
			}
			return nil
		}
		if !entry.Type().IsRegular() {
			return nil
		}
		name := strings.ToLower(entry.Name())
		for _, helper := range []string{"crash", "setup", "unins", "redist", "vcredist", "steamerror"} {
			if strings.Contains(name, helper) {
				return nil
			}
		}
		switch {
		case strings.HasSuffix(name, ".exe"):
			windows = windows || hasSignature(path, "MZ")
		case !strings.Contains(name, ".so") && !strings.HasSuffix(name, ".dll"):
			if info, err := entry.Info(); err == nil && info.Mode().Perm()&0111 != 0 {
				linux = linux || hasSignature(path, "\x7fELF")
			}
		}
		if linux && windows {
			return filepath.SkipAll
		}
		return nil
	})
	if linux && !windows {
		return "linux"
	}
	if windows && !linux {
		return "windows"
	}
	return ""
}

func hasSignature(path, signature string) bool {
	file, err := os.Open(path)
	if err != nil {
		return false
	}
	defer file.Close()
	header := make([]byte, len(signature))
	_, err = io.ReadFull(file, header)
	return err == nil && string(header) == signature
}

func (c *App) matchesProcess(game *models.Game, process gameproc.Process) bool {
	if provider, ok := c.providers[game.PluginID]; ok {
		if matcher, ok := provider.(store.ProcessMatcher); ok {
			if pluginValue(c, game.PluginID, game.PluginID, func() bool { return matcher.MatchesProcess(game, processInfo(process)) }) {
				return true
			}
		}
	}
	return gameproc.Match(game, process)
}

func (c *App) runningProcessName(game *models.Game, process gameproc.Process) string {
	if provider, ok := c.providers[game.PluginID]; ok {
		if namer, ok := provider.(store.ProcessRunnerNamer); ok {
			if name := pluginValue(c, game.PluginID, game.PluginID, func() string { return namer.ProcessRunner(processInfo(process)) }); name != "" {
				return name
			}
		}
	}
	for _, argument := range process.Cmdline {
		if name := runnerFromPath(argument); name != "" {
			return name
		}
	}
	return ""
}

// processChecker feeds Deep Sleep with the same per-plugin rules used by
// GameRuntime, without the launcher knowing stores.
type processChecker struct{ core *App }

func (p processChecker) Running(game *models.Game) bool {
	for _, process := range gameproc.NewScanner().List() {
		if !process.Zombie && p.core.matchesProcess(game, process) {
			return true
		}
	}
	return false
}

func processInfo(process gameproc.Process) store.ProcessInfo {
	return store.ProcessInfo{PID: process.PID, Cmdline: process.Cmdline, Env: process.Env, Cwd: process.Cwd}
}

func runnerFromPath(path string) string {
	if path == "" || strings.HasPrefix(path, "-") {
		return ""
	}
	leaf := filepath.Base(path)
	switch strings.ToLower(leaf) {
	case "wine", "wine64", "wine-preloader", "wine64-preloader", "wineserver":
		for dir := filepath.Dir(path); dir != "." && dir != "/"; dir = filepath.Dir(dir) {
			name := filepath.Base(dir)
			lower := strings.ToLower(name)
			if strings.Contains(lower, "proton") || strings.HasPrefix(lower, "wine-") {
				return name
			}
		}
		return "Wine"
	case "proton":
		name := filepath.Base(filepath.Dir(path))
		if strings.Contains(strings.ToLower(name), "proton") {
			return name
		}
		return "Proton · version undetected"
	}
	lower := strings.ToLower(leaf)
	if strings.HasPrefix(lower, "proton ") || strings.HasPrefix(lower, "proton-") ||
		strings.HasPrefix(lower, "ge-proton") || strings.HasPrefix(lower, "wine-") {
		return leaf
	}
	return ""
}

// compatibilityToolDirectories gathers Proton/Wine folders declared by the
// plugins, without the runner knowing Heroic or any other client.
func (c *App) compatibilityToolDirectories() []string {
	seen := make(map[string]bool)
	var directories []string
	for _, id := range c.providerIDs() {
		tools, ok := c.providers[id].(store.CompatibilityToolLocations)
		if !ok {
			continue
		}
		for _, directory := range tools.CompatibilityToolDirectories() {
			if directory == "" || seen[directory] {
				continue
			}
			seen[directory] = true
			directories = append(directories, directory)
		}
	}
	return directories
}

// runtimeLocations gathers the folders of every plugin that knows where the
// client keeps its libraries. No store ID is queried directly.
func (c *App) runtimeLocations() []store.RuntimeLocations {
	ids := make([]string, 0, len(c.providers))
	for id := range c.providers {
		ids = append(ids, id)
	}
	sort.Strings(ids)
	locations := make([]store.RuntimeLocations, 0, len(ids))
	for _, id := range ids {
		if typed, ok := c.providers[id].(store.RuntimeLocations); ok {
			locations = append(locations, typed)
		}
	}
	return locations
}
