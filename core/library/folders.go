package library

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
	"github.com/playnux/core/sources/contracts"
)

const localFolders = "local.folders"

// LocalFolders returns the configured folders for the local DRM-free source.
func (s *Service) LocalFolders() []string {
	local, _ := s.localLibrary()
	if local == nil {
		return nil
	}
	return local.Folders()
}

// LoadLocalFolders restores folder configuration into the local source.
func (s *Service) LoadLocalFolders(ctx context.Context) error {
	local, _ := s.localLibrary()
	if local == nil {
		return nil
	}
	folders, err := loadFolderSetting(ctx, s.db, localFolders)
	if err != nil {
		return err
	}
	local.SetFolders(folders)
	return nil
}

// AddLocalFolder persists a folder and returns the source that must be synced.
func (s *Service) AddLocalFolder(ctx context.Context, path string) (string, error) {
	local, sourceID := s.localLibrary()
	if local == nil {
		return "", errors.New("system game source is not registered")
	}
	folder, err := normalizeFolder(path)
	if err != nil {
		return "", err
	}
	folders := local.Folders()
	for _, existing := range folders {
		if existing == folder {
			return sourceID, nil
		}
	}
	folders = append(append([]string(nil), folders...), folder)
	sort.Strings(folders)
	if err := saveFolders(ctx, s.db, localFolders, folders); err != nil {
		return "", err
	}
	local.SetFolders(folders)
	return sourceID, nil
}

// RemoveLocalFolder persists the new folder list, removes games scoped to the
// removed folder when the source declares that scope, and returns its source ID.
func (s *Service) RemoveLocalFolder(ctx context.Context, path string) (string, error) {
	local, sourceID := s.localLibrary()
	if local == nil {
		return "", errors.New("system game source is not registered")
	}
	folder, err := normalizeFolderPath(path)
	if err != nil {
		return "", err
	}
	folders := make([]string, 0, len(local.Folders()))
	for _, existing := range local.Folders() {
		if existing != folder {
			folders = append(folders, existing)
		}
	}
	if err := saveFolders(ctx, s.db, localFolders, folders); err != nil {
		return "", err
	}
	local.SetFolders(folders)
	if provider, ok := s.providers[sourceID].(store.FolderSourceProvider); ok {
		scope := provider.FolderScope(folder)
		if scope.GameIDPrefix != "" {
			if _, err := s.db.DeleteGamesByGameIDPrefix(ctx, scope.Source, scope.GameIDPrefix); err != nil {
				return "", err
			}
		}
	}
	return sourceID, nil
}

func loadFolderSetting(ctx context.Context, db Store, key string) ([]string, error) {
	raw, err := db.GetSetting(ctx, key)
	if errors.Is(err, database.ErrSettingNotFound) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	var folders []string
	if json.Unmarshal([]byte(raw), &folders) != nil {
		// A corrupt preference should not prevent startup.
		return nil, nil
	}
	return folders, nil
}

func saveFolders(ctx context.Context, db Store, key string, folders []string) error {
	raw, err := json.Marshal(folders)
	if err != nil {
		return err
	}
	return db.SetSetting(ctx, key, string(raw))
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
