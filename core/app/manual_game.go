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

// AddManualGame cadastra um executável escolhido pelo usuário. O jogo entra na
// biblioteca imediatamente, sem passar por loja, rede ou autenticação.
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
		PluginID:         "linux",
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
		return "", "", nil, fmt.Errorf("selecione um executável")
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
		return "", "", nil, fmt.Errorf("executável não encontrado: %s", absolute)
	}

	switch strings.ToLower(filepath.Ext(absolute)) {
	case ".exe":
		wine, lookupErr := exec.LookPath("wine")
		if lookupErr != nil {
			return "", "", nil, fmt.Errorf("para adicionar .exe instale o Wine (comando wine não encontrado)")
		}
		return absolute, wine, []string{absolute}, nil
	case ".sh":
		if info.Mode().Perm()&0o111 != 0 {
			return absolute, absolute, nil, nil
		}
		shell, lookupErr := exec.LookPath("sh")
		if lookupErr != nil {
			return "", "", nil, fmt.Errorf("script .sh sem permissão de execução e sh não encontrado")
		}
		return absolute, shell, []string{absolute}, nil
	}

	if info.Mode().Perm()&0o111 == 0 {
		return "", "", nil, fmt.Errorf("%s não tem permissão de execução (+x)", absolute)
	}
	return absolute, absolute, nil, nil
}
