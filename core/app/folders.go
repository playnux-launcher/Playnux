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
	"github.com/playnux/core/store"
)

// ── Local folders ─────────────────────────────────────────────────────────

// LocalFolders returns the configured DRM-free folders.
func (c *App) LocalFolders() []string {
	local, _ := c.localLibrary()
	if local == nil {
		return nil
	}
	return local.Folders()
}

// RomFolders returns the extra ROM folders (beyond EmuDeck's defaults).
func (c *App) RomFolders() []string {
	emulation, _ := c.emulationLibrary()
	if emulation == nil {
		return nil
	}
	return emulation.Folders()
}

// AddLocalFolder saves a DRM-free folder and syncs the local source.
func (c *App) AddLocalFolder(ctx context.Context, path string) ([]*models.Game, error) {
	local, storeID := c.localLibrary()
	if local == nil {
		return nil, fmt.Errorf("system game source is not registered")
	}
	return c.addFolder(ctx, settingLocalFolders, path, local.Folders(), local.SetFolders, storeID)
}

// RemoveLocalFolder stops scanning a DRM-free folder.
func (c *App) RemoveLocalFolder(ctx context.Context, path string) ([]*models.Game, error) {
	local, storeID := c.localLibrary()
	if local == nil {
		return nil, fmt.Errorf("system game source is not registered")
	}
	return c.removeFolder(ctx, settingLocalFolders, path, local.Folders(), local.SetFolders, storeID)
}

// AddRomFolder saves an extra ROM folder and syncs emulation.
func (c *App) AddRomFolder(ctx context.Context, path string) ([]*models.Game, error) {
	emulation, storeID := c.emulationLibrary()
	if emulation == nil {
		return nil, fmt.Errorf("emulation source is not registered")
	}
	return c.addFolder(ctx, settingROMFolders, path, emulation.Folders(), emulation.SetFolders, storeID)
}

// RemoveRomFolder stops scanning an extra ROM folder.
func (c *App) RemoveRomFolder(ctx context.Context, path string) ([]*models.Game, error) {
	emulation, storeID := c.emulationLibrary()
	if emulation == nil {
		return nil, fmt.Errorf("emulation source is not registered")
	}
	return c.removeFolder(ctx, settingROMFolders, path, emulation.Folders(), emulation.SetFolders, storeID)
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
	if emulation, emulationID := c.emulationLibrary(); emulation != nil && storeID == emulationID {
		mapping, mapErr := c.emulationFolderProfiles(ctx)
		if mapErr != nil {
			return nil, mapErr
		}
		if _, found := mapping[folder]; found {
			delete(mapping, folder)
			if err := c.saveEmulationFolderProfiles(ctx, mapping); err != nil {
				return nil, err
			}
			emulation.SetFolderProfiles(mapping)
		}
	}

	// Removes the cards that belonged to the folder before syncing again.
	if provider, ok := c.providers[storeID]; ok {
		if scoped, ok := provider.(store.FolderSourceProvider); ok {
			scope := scoped.FolderScope(folder)
			if scope.GameIDPrefix != "" {
				if _, err := c.db.DeleteGamesByGameIDPrefix(ctx, scope.Source, scope.GameIDPrefix); err != nil {
					return nil, err
				}
			}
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
	if local, _ := c.localLibrary(); local != nil {
		folders, err := c.settingFolders(ctx, settingLocalFolders)
		if err != nil {
			return err
		}
		local.SetFolders(folders)
	}
	if emulation, _ := c.emulationLibrary(); emulation != nil {
		folders, err := c.settingFolders(ctx, settingROMFolders)
		if err != nil {
			return err
		}
		emulation.SetFolders(folders)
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
		// A corrupted preference must not stop the app from opening.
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
		return "", fmt.Errorf("folder not found: %s", absolute)
	}
	if !info.IsDir() {
		return "", fmt.Errorf("%s is not a folder", absolute)
	}
	return absolute, nil
}

func normalizeFolderPath(path string) (string, error) {
	path = strings.TrimSpace(path)
	if path == "" {
		return "", fmt.Errorf("provide a folder path")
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
