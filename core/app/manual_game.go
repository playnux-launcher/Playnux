package app

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"

	"github.com/playnux/core/models"
)

// manualPluginID identifies the internal domain of manually added games. It is
// not a plugin: the Core knows how to run these games on its own.
const manualPluginID = "manual"

// AddManualGame registers an executable chosen by the user. The game enters the
// library immediately, without going through a store, network, or authentication.
func (c *App) AddManualGame(ctx context.Context, executable, name string) (*models.Game, error) {
	path, command, args, err := resolveManualExecutable(executable)
	if err != nil {
		return nil, err
	}
	if strings.TrimSpace(name) == "" {
		name = strings.TrimSuffix(filepath.Base(path), filepath.Ext(path))
		name = strings.NewReplacer("_", " ", ".", " ").Replace(name)
		name = strings.Join(strings.Fields(name), " ")
	}
	if name == "" {
		name = filepath.Base(path)
	}

	info, _ := os.Stat(path)
	var size uint64
	if info != nil {
		size = uint64(info.Size())
	}
	tags := []string{"Manual"}
	if strings.EqualFold(filepath.Ext(path), ".exe") {
		tags = append(tags, "Wine")
	}

	game := &models.Game{
		GameID:           "manual:" + path,
		PluginID:         manualPluginID,
		Source:           "Manual",
		Name:             name,
		SortingName:      name,
		Executable:       command,
		Arguments:        args,
		InstallDirectory: filepath.Dir(path),
		InstallSize:      size,
		IsInstalled:      true,
		Platforms:        []string{"PC (Linux)"},
		Tags:             tags,
	}
	if err := c.db.UpsertGames(ctx, []*models.Game{game}); err != nil {
		return nil, err
	}
	return c.db.GetGame(ctx, game.ID)
}

func resolveManualExecutable(raw string) (path, command string, args []string, err error) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return "", "", nil, fmt.Errorf("select an executable")
	}
	if raw == "~" || strings.HasPrefix(raw, "~/") {
		home, homeErr := os.UserHomeDir()
		if homeErr != nil {
			return "", "", nil, homeErr
		}
		if raw == "~" {
			raw = home
		} else {
			raw = filepath.Join(home, strings.TrimPrefix(raw, "~/"))
		}
	}
	absolute, err := filepath.Abs(raw)
	if err != nil {
		return "", "", nil, err
	}
	info, err := os.Stat(absolute)
	if err != nil || info.IsDir() {
		return "", "", nil, fmt.Errorf("executable not found: %s", absolute)
	}

	switch strings.ToLower(filepath.Ext(absolute)) {
	case ".exe":
		wine, lookupErr := exec.LookPath("wine")
		if lookupErr != nil {
			return "", "", nil, fmt.Errorf("to add .exe files, install Wine (wine command not found)")
		}
		return absolute, wine, []string{absolute}, nil
	case ".sh":
		if info.Mode().Perm()&0o111 != 0 {
			return absolute, absolute, nil, nil
		}
		shell, lookupErr := exec.LookPath("sh")
		if lookupErr != nil {
			return "", "", nil, fmt.Errorf("shell script is not executable and sh was not found")
		}
		return absolute, shell, []string{absolute}, nil
	}

	if info.Mode().Perm()&0o111 == 0 {
		return "", "", nil, fmt.Errorf("%s is not executable (+x)", absolute)
	}
	return absolute, absolute, nil, nil
}
