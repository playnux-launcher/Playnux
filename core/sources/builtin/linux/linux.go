// Package linux integrates native Linux games from .desktop entries and
// exported Flatpak applications.
package linux

import (
	"bufio"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"

	gamemodel "github.com/playnux/core/game"
	"github.com/playnux/core/plugins/api"
	"github.com/playnux/core/sources/contracts"
)

// Provider is the local source of system games. It requires no login.
type Provider struct {
	mu sync.RWMutex

	selection   []string
	desktopDirs []string
	flatpakDirs []string
	dataAPI     pluginapi.PluginDataAPI
	libraryAPI  pluginapi.GameLibraryAPI
}

func NewProvider() *Provider {
	home, _ := os.UserHomeDir()
	return &Provider{
		desktopDirs: []string{
			"/usr/share/applications",
			filepath.Join(home, ".local/share/applications"),
		},
		flatpakDirs: []string{
			filepath.Join(home, ".local/share/flatpak/exports/share/applications"),
			"/var/lib/flatpak/exports/share/applications",
		},
	}
}

func (p *Provider) ID() string   { return "linux" }
func (p *Provider) Name() string { return "Linux / Flatpak" }

// IsLocal tells the Core that this source only reads the disk.
func (p *Provider) IsLocal() bool { return true }

func (p *Provider) UseCredentials(context.Context, store.Credentials) error { return nil }

// SetSelection defines which system applications enter the library. The
// .desktop/Flatpak scan is no longer automatic: the user picks the apps in
// the Add game dialog.
func (p *Provider) SetSelection(ids []string) {
	cleaned := make([]string, 0, len(ids))
	seen := make(map[string]bool, len(ids))
	for _, id := range ids {
		id = strings.TrimSpace(id)
		if id == "" || seen[id] {
			continue
		}
		seen[id] = true
		cleaned = append(cleaned, id)
	}
	sort.Strings(cleaned)
	p.mu.Lock()
	p.selection = cleaned
	p.mu.Unlock()
}

// Selection returns the IDs chosen by the user.
func (p *Provider) Selection() []string {
	p.mu.RLock()
	defer p.mu.RUnlock()
	return append([]string(nil), p.selection...)
}

// Candidates lists the game applications installed on the system, without
// filtering by the saved selection. The UI shows this list with checkboxes.
func (p *Provider) Candidates() []*gamemodel.Game {
	games := make(map[string]*gamemodel.Game)
	for _, dir := range p.desktopDirs {
		scanDesktopDir(dir, false, games)
	}
	for _, dir := range p.flatpakDirs {
		scanDesktopDir(dir, true, games)
	}
	result := make([]*gamemodel.Game, 0, len(games))
	for _, game := range games {
		result = append(result, game)
	}
	sort.Slice(result, func(i, j int) bool {
		return strings.ToLower(result[i].Name) < strings.ToLower(result[j].Name)
	})
	return result
}

// FetchLibrary returns the chosen applications. Flatpak exports replace the
// generic .desktop entry for the same application.
func (p *Provider) ListOwnedGames(ctx context.Context) ([]*gamemodel.Game, error) {
	if dataAPI := p.pluginDataAPI(); dataAPI != nil {
		data, err := dataAPI.GetPluginData(ctx)
		if err != nil {
			return nil, err
		}
		var selected []string
		if raw := data.Fields["selected_game_ids"]; len(raw) > 0 {
			if err := json.Unmarshal(raw, &selected); err != nil {
				return nil, fmt.Errorf("linux selected_game_ids: %w", err)
			}
			p.SetSelection(selected)
		}
	}
	games := make(map[string]*gamemodel.Game)

	p.mu.RLock()
	selected := make(map[string]bool, len(p.selection))
	for _, id := range p.selection {
		selected[id] = true
	}
	p.mu.RUnlock()

	for _, dir := range p.desktopDirs {
		scanDesktopDir(dir, false, games)
	}
	for _, dir := range p.flatpakDirs {
		scanDesktopDir(dir, true, games)
	}
	for key, game := range games {
		if !selected[game.GameID] {
			delete(games, key)
		}
	}

	result := make([]*gamemodel.Game, 0, len(games))
	for _, game := range games {
		result = append(result, game)
	}
	sort.Slice(result, func(i, j int) bool {
		return strings.ToLower(result[i].Name) < strings.ToLower(result[j].Name)
	})
	return result, nil
}

// LaunchCommand uses the command already resolved by the scanner. Flatpaks
// run with "flatpak run <app_id>".
func (p *Provider) LaunchCommand(game *gamemodel.Game) (string, []string, error) {
	if game == nil {
		return "", nil, fmt.Errorf("linux: invalid game")
	}
	executable := strings.TrimSpace(game.Executable)
	if executable == "" {
		return "", nil, fmt.Errorf("linux: no executable found for %s", game.Name)
	}
	return executable, append([]string(nil), game.Arguments...), nil
}

func (p *Provider) InstallCommand(*gamemodel.Game) (string, []string, error) {
	return "", nil, fmt.Errorf("linux: install the application through the package manager or Flatpak")
}

func (p *Provider) UninstallCommand(*gamemodel.Game) (string, []string, error) {
	return "", nil, fmt.Errorf("linux: remove the game through the package manager or delete the folder")
}

func (p *Provider) Unifiable() bool { return true }

// ── .desktop entries ──────────────────────────────────────────────────────

func scanDesktopDir(dir string, flatpakExport bool, games map[string]*gamemodel.Game) {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return
	}
	for _, entry := range entries {
		if entry.IsDir() || !strings.HasSuffix(entry.Name(), ".desktop") {
			continue
		}
		game := readDesktopGame(filepath.Join(dir, entry.Name()), flatpakExport)
		if game == nil || IsImportedLibraryTool(game) {
			continue
		}
		// Flatpak exports and the native .desktop of the same application show
		// up with equal names. Keep a single entry, preferring the Flatpak export.
		key := "app:" + strings.ToLower(strings.TrimSpace(game.Name))
		if existing, ok := games[key]; ok && existing.Source == "Flatpak" && game.Source != "Flatpak" {
			continue
		}
		games[key] = game
	}
}

func readDesktopGame(path string, flatpakExport bool) *gamemodel.Game {
	values, err := parseDesktopFile(path)
	if err != nil {
		return nil
	}
	if truthy(values["Hidden"]) || truthy(values["NoDisplay"]) {
		return nil
	}
	categories := splitList(values["Categories"])
	if !hasCategory(categories, "Game") || isToolCategory(categories) {
		return nil
	}

	name := strings.TrimSpace(values["Name"])
	if name == "" {
		name = strings.TrimSuffix(filepath.Base(path), ".desktop")
	}
	if isLibraryTool(name) {
		return nil
	}

	flatpakID := strings.TrimSpace(values["X-Flatpak"])
	if flatpakID == "" && flatpakExport {
		flatpakID = strings.TrimSuffix(filepath.Base(path), ".desktop")
	}
	if flatpakID != "" {
		return &gamemodel.Game{
			GameID:      flatpakID,
			PluginID:    "linux",
			Source:      "Flatpak",
			IsInstalled: true,
			Name:        name,
			SortingName: name,
			Description: strings.TrimSpace(values["Comment"]),
			Executable:  "flatpak",
			Arguments:   []string{"run", flatpakID},
			Icon:        strings.TrimSpace(values["Icon"]),
			Genres:      categoryNames(categories),
			Platforms:   []string{"PC (Linux)"},
			Tags:        []string{"Flatpak"},
		}
	}

	args := splitExec(values["Exec"])
	if len(args) == 0 {
		return nil
	}
	gameID := strings.TrimSuffix(filepath.Base(path), ".desktop")
	return &gamemodel.Game{
		GameID:      gameID,
		PluginID:    "linux",
		Source:      "Linux",
		IsInstalled: true,
		Name:        name,
		SortingName: name,
		Description: strings.TrimSpace(values["Comment"]),
		Executable:  args[0],
		Arguments:   args[1:],
		Icon:        strings.TrimSpace(values["Icon"]),
		Genres:      categoryNames(categories),
		Platforms:   []string{"PC (Linux)"},
		Tags:        []string{"Desktop"},
	}
}

func parseDesktopFile(path string) (map[string]string, error) {
	file, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer file.Close()

	values := make(map[string]string)
	scanner := bufio.NewScanner(io.LimitReader(file, 1<<20))
	section := ""
	for scanner.Scan() {
		line := strings.TrimSpace(scanner.Text())
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		if strings.HasPrefix(line, "[") && strings.HasSuffix(line, "]") {
			section = line[1 : len(line)-1]
			continue
		}
		if section != "Desktop Entry" {
			continue
		}
		key, value, ok := strings.Cut(line, "=")
		if !ok {
			continue
		}
		key = strings.TrimSpace(key)
		// Localized entries use Name[pt_BR], but the name without a locale is
		// stable and does not depend on the environment where the library was
		// imported.
		if key == "Name" || key == "Exec" || key == "Icon" || key == "Comment" ||
			key == "Categories" || key == "Hidden" || key == "NoDisplay" || key == "X-Flatpak" {
			values[key] = strings.TrimSpace(value)
		}
	}
	if err := scanner.Err(); err != nil {
		return nil, err
	}
	return values, nil
}

// splitExec parses the Exec line (quotes, escapes, and XDG Desktop Entry
// placeholders) and returns the binary followed by its arguments.
func splitExec(raw string) []string {
	var tokens []string
	var current strings.Builder
	quote := rune(0)
	escaped := false

	flush := func() {
		if current.Len() > 0 {
			tokens = append(tokens, current.String())
			current.Reset()
		}
	}

	for _, r := range raw {
		if escaped {
			current.WriteRune(r)
			escaped = false
			continue
		}
		if r == '\\' {
			escaped = true
			continue
		}
		if quote != 0 {
			if r == quote {
				quote = 0
			} else {
				current.WriteRune(r)
			}
			continue
		}
		switch r {
		case '\'', '"':
			quote = r
		case ' ', '\t':
			flush()
		default:
			current.WriteRune(r)
		}
	}
	flush()

	cleaned := tokens[:0]
	for _, token := range tokens {
		switch token {
		case "%f", "%F", "%u", "%U", "%i", "%c", "%k":
			continue
		}
		cleaned = append(cleaned, strings.ReplaceAll(token, "%%", "%"))
	}
	return cleaned
}

func truthy(value string) bool {
	switch strings.ToLower(strings.TrimSpace(value)) {
	case "true", "1", "yes":
		return true
	}
	return false
}

func splitList(value string) []string {
	var result []string
	for _, item := range strings.Split(value, ";") {
		item = strings.TrimSpace(item)
		if item != "" {
			result = append(result, item)
		}
	}
	return result
}

func hasCategory(categories []string, want string) bool {
	for _, category := range categories {
		if strings.EqualFold(category, want) {
			return true
		}
	}
	return false
}

// categoryNames removes menu classification metadata and keeps only the
// genres the library cares about.
func categoryNames(categories []string) []string {
	skip := map[string]bool{
		"game": true, "application": true, "kde": true, "qt": true,
		"gtk": true, "gnome": true, "x11": true, "consoleonly": true,
	}
	var result []string
	for _, category := range categories {
		if skip[strings.ToLower(category)] {
			continue
		}
		result = append(result, category)
	}
	return result
}

// isStoreLibraryPath recognizes legacy local entries that point inside a store
// library, so old imported copies do not get treated as separate games.
func isStoreLibraryPath(path string) bool {
	if resolved, err := filepath.EvalSymlinks(path); err == nil {
		path = resolved
	}
	clean := filepath.ToSlash(filepath.Clean(path))
	for _, part := range strings.Split(clean, "/") {
		switch strings.ToLower(part) {
		case "steam", ".steam", "steamapps", "steamlibrary", "steam-runtime",
			"epic games", "gog games", "heroic", "lutris":
			return true
		}
	}
	return strings.Contains(strings.ToLower(clean), "/steamapps/common/")
}
