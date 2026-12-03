package app

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"github.com/playnux/core/database"
	"github.com/playnux/core/models"
)

// ── Pastas locais ───────────────────────────────────────────────────────────

// LocalFolders devolve as pastas DRM-free configuradas.
func (c *App) LocalFolders() []string {
	if c.linux == nil {
		return nil
	}
	return c.linux.Folders()
}

// RomFolders devolve as pastas extras de ROMs (além das padrão do EmuDeck).
func (c *App) RomFolders() []string {
	if c.emulation == nil {
		return nil
	}
	return c.emulation.Folders()
}

// AddLocalFolder salva uma pasta DRM-free e sincroniza a fonte local.
func (c *App) AddLocalFolder(ctx context.Context, path string) ([]*models.Game, error) {
	if c.linux == nil {
		return nil, fmt.Errorf("fonte de jogos Linux não registrada")
	}
	return c.addFolder(ctx, settingLocalFolders, path, c.linux.Folders(), c.linux.SetFolders, "linux")
}

// RemoveLocalFolder deixa de escanear uma pasta DRM-free.
func (c *App) RemoveLocalFolder(ctx context.Context, path string) ([]*models.Game, error) {
	if c.linux == nil {
		return nil, fmt.Errorf("fonte de jogos Linux não registrada")
	}
	return c.removeFolder(ctx, settingLocalFolders, path, c.linux.Folders(), c.linux.SetFolders, "linux")
}

// AddRomFolder salva uma pasta extra de ROMs e sincroniza a emulação.
func (c *App) AddRomFolder(ctx context.Context, path string) ([]*models.Game, error) {
	if c.emulation == nil {
		return nil, fmt.Errorf("fonte de emulação não registrada")
	}
	return c.addFolder(ctx, settingROMFolders, path, c.emulation.Folders(), c.emulation.SetFolders, "emulation")
}

// RemoveRomFolder deixa de escanear uma pasta extra de ROMs.
func (c *App) RemoveRomFolder(ctx context.Context, path string) ([]*models.Game, error) {
	if c.emulation == nil {
		return nil, fmt.Errorf("fonte de emulação não registrada")
	}
	return c.removeFolder(ctx, settingROMFolders, path, c.emulation.Folders(), c.emulation.SetFolders, "emulation")
}

func (c *App) addFolder(ctx context.Context, setting, path string, current []string, apply func([]string), storeID string) ([]*models.Game, error) {
	folder, err := normalizeFolder(path)
	if err != nil {
		return nil, err
	}
	for _, existing := range current {
		if existing == folder {
			return c.manager.Sync(ctx, storeID)
		}
	}
	folders := append(append([]string(nil), current...), folder)
	sort.Strings(folders)
	if err := c.saveFolders(ctx, setting, folders); err != nil {
		return nil, err
	}
	apply(folders)
	return c.manager.Sync(ctx, storeID)
}

func (c *App) removeFolder(ctx context.Context, setting, path string, current []string, apply func([]string), storeID string) ([]*models.Game, error) {
	folder, err := normalizeFolderPath(path)
	if err != nil {
		return nil, err
	}
	folders := make([]string, 0, len(current))
	for _, existing := range current {
		if existing != folder {
			folders = append(folders, existing)
		}
	}
	if err := c.saveFolders(ctx, setting, folders); err != nil {
		return nil, err
	}
	apply(folders)
	if storeID == "emulation" && c.emulation != nil {
		mapping, mapErr := c.emulationFolderProfiles(ctx)
		if mapErr != nil {
			return nil, mapErr
		}
		if _, found := mapping[folder]; found {
			delete(mapping, folder)
			if err := c.saveEmulationFolderProfiles(ctx, mapping); err != nil {
				return nil, err
			}
			c.emulation.SetFolderProfiles(mapping)
		}
	}

	// Remove os cartões que pertenciam à pasta antes de sincronizar novamente.
	source, prefix := "", ""
	switch storeID {
	case "linux":
		source, prefix = "Local", "local:"+folder+"/"
	case "emulation":
		source, prefix = "Emulação", "rom:"+folder+"/"
	}
	if prefix != "" {
		if _, err := c.db.DeleteGamesByGameIDPrefix(ctx, source, prefix); err != nil {
			return nil, err
		}
	}
	return c.manager.Sync(ctx, storeID)
}

func (c *App) saveFolders(ctx context.Context, key string, folders []string) error {
	raw, err := json.Marshal(folders)
	if err != nil {
		return err
	}
	return c.db.SetSetting(ctx, key, string(raw))
}

func (c *App) loadFolders(ctx context.Context) error {
	if c.linux != nil {
		folders, err := c.settingFolders(ctx, settingLocalFolders)
		if err != nil {
			return err
		}
		c.linux.SetFolders(folders)
	}
	if c.emulation != nil {
		folders, err := c.settingFolders(ctx, settingROMFolders)
		if err != nil {
			return err
		}
		c.emulation.SetFolders(folders)
	}
	return nil
}

func (c *App) settingFolders(ctx context.Context, key string) ([]string, error) {
	raw, err := c.db.GetSetting(ctx, key)
	if errors.Is(err, database.ErrSettingNotFound) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	var folders []string
	if err := json.Unmarshal([]byte(raw), &folders); err != nil {
		// Preferência corrompida não deve impedir o app de abrir.
		return nil, nil
	}
	return folders, nil
}

func normalizeFolder(path string) (string, error) {
	absolute, err := normalizeFolderPath(path)
	if err != nil {
		return "", err
	}
	info, err := os.Stat(absolute)
	if err != nil {
		return "", fmt.Errorf("pasta não encontrada: %s", absolute)
	}
	if !info.IsDir() {
		return "", fmt.Errorf("%s não é uma pasta", absolute)
	}
	return absolute, nil
}

func normalizeFolderPath(path string) (string, error) {
	path = strings.TrimSpace(path)
	if path == "" {
		return "", fmt.Errorf("informe o caminho de uma pasta")
	}
	if path == "~" || strings.HasPrefix(path, "~/") {
		home, err := os.UserHomeDir()
		if err != nil {
			return "", err
		}
		if path == "~" {
			path = home
		} else {
			path = filepath.Join(home, strings.TrimPrefix(path, "~/"))
		}
	}
	absolute, err := filepath.Abs(path)
	if err != nil {
		return "", err
	}
	return filepath.Clean(absolute), nil
}
