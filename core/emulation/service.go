// Package emulation owns emulator profiles and their saved folder mappings.
package emulation

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"github.com/playnux/core/database"
	emutypes "github.com/playnux/core/emulation/types"
	"github.com/playnux/core/sources/contracts"
)

const (
	FoldersSetting        = "emulation.folders"
	FolderProfilesSetting = "emulation.folder_profiles"
)

type Store interface {
	ListCustomEmulators(context.Context) ([]database.EmulatorRecord, error)
	SaveCustomEmulator(context.Context, database.EmulatorRecord) error
	DeleteCustomEmulator(context.Context, string) error
	GetSetting(context.Context, string) (string, error)
	SetSetting(context.Context, string, string) error
	DeleteGamesByGameIDPrefix(context.Context, string, string) (int64, error)
}

type Service struct {
	db        Store
	providers map[string]store.StoreProvider
}

func New(db Store, providers map[string]store.StoreProvider) *Service {
	return &Service{db: db, providers: providers}
}

func (s *Service) Load(ctx context.Context) error {
	provider, _ := s.provider()
	if provider == nil {
		return nil
	}
	if err := s.LoadFolders(ctx); err != nil {
		return err
	}
	records, err := s.db.ListCustomEmulators(ctx)
	if err != nil {
		return err
	}
	definitions := make([]emutypes.EmulatorDefinition, 0, len(records))
	for _, record := range records {
		var profiles []emutypes.EmulatorProfile
		if record.ProfilesJSON != "" {
			_ = json.Unmarshal([]byte(record.ProfilesJSON), &profiles)
		}
		definitions = append(definitions, emutypes.EmulatorDefinition{
			ID: record.ID, Name: record.Name, Executable: record.Executable,
			FlatpakID: record.FlatpakID, Profiles: profiles, Custom: true,
		})
	}
	provider.SetCustom(definitions)
	mapping, err := s.FolderProfiles(ctx)
	if err != nil {
		return err
	}
	provider.SetFolderProfiles(mapping)
	return nil
}

// LoadFolders restores extra ROM folders from persistent settings.
func (s *Service) LoadFolders(ctx context.Context) error {
	provider, _ := s.provider()
	if provider == nil {
		return nil
	}
	raw, err := s.db.GetSetting(ctx, FoldersSetting)
	if err != nil && err != database.ErrSettingNotFound {
		return err
	}
	var folders []string
	if err == nil {
		_ = json.Unmarshal([]byte(raw), &folders)
	}
	provider.SetFolders(folders)
	return nil
}

// AddROMFolder validates and persists an extra ROM folder. A non-empty profile
// is validated and saved before the folder is added, matching the UI workflow.
func (s *Service) AddROMFolder(ctx context.Context, path, profileID string) (string, error) {
	return s.addROMFolder(ctx, path, profileID, true)
}

// AddROMSourceFolder registers a ROM folder without changing its saved profile.
func (s *Service) AddROMSourceFolder(ctx context.Context, path string) (string, error) {
	return s.addROMFolder(ctx, path, "", false)
}

func (s *Service) addROMFolder(ctx context.Context, path, profileID string, updateProfile bool) (string, error) {
	provider, sourceID := s.provider()
	if provider == nil {
		return "", fmt.Errorf("emulation provider is not registered")
	}
	folder, err := NormalizeROMFolder(path)
	if err != nil {
		return "", err
	}
	if updateProfile && profileID != "" {
		profile, found := provider.FindEmulatorProfile(profileID)
		if !found {
			return "", fmt.Errorf("emulator profile not found")
		}
		if profile.Executable == "" && profile.FlatpakID == "" {
			return "", fmt.Errorf("configure the emulator executable before scanning")
		}
	}
	if updateProfile {
		if err := s.SetFolderProfile(ctx, folder, profileID); err != nil {
			return "", err
		}
	}
	folders := provider.Folders()
	for _, existing := range folders {
		if existing == folder {
			return sourceID, nil
		}
	}
	folders = append(append([]string(nil), folders...), folder)
	sort.Strings(folders)
	if err := saveFolderList(ctx, s.db, folders); err != nil {
		return "", err
	}
	provider.SetFolders(folders)
	return sourceID, nil
}

// RemoveROMFolder updates folder/profile settings and removes games that the
// provider identifies as belonging to this folder. The caller then syncs the
// source to refresh the remaining library entries.
func (s *Service) RemoveROMFolder(ctx context.Context, path string) (string, error) {
	provider, sourceID := s.provider()
	if provider == nil {
		return "", fmt.Errorf("emulation provider is not registered")
	}
	folder, err := NormalizeROMFolderPath(path)
	if err != nil {
		return "", err
	}
	folders := make([]string, 0, len(provider.Folders()))
	for _, existing := range provider.Folders() {
		if existing != folder {
			folders = append(folders, existing)
		}
	}
	if err := saveFolderList(ctx, s.db, folders); err != nil {
		return "", err
	}
	provider.SetFolders(folders)

	mapping, err := s.FolderProfiles(ctx)
	if err != nil {
		return "", err
	}
	if _, found := mapping[folder]; found {
		delete(mapping, folder)
		if err := s.SaveFolderProfiles(ctx, mapping); err != nil {
			return "", err
		}
		provider.SetFolderProfiles(mapping)
	}
	if scoped, ok := s.providers[sourceID].(store.FolderSourceProvider); ok {
		scope := scoped.FolderScope(folder)
		if scope.GameIDPrefix != "" {
			if _, err := s.db.DeleteGamesByGameIDPrefix(ctx, scope.Source, scope.GameIDPrefix); err != nil {
				return "", err
			}
		}
	}
	return sourceID, nil
}

func saveFolderList(ctx context.Context, db Store, folders []string) error {
	if folders == nil {
		folders = []string{}
	}
	raw, err := json.Marshal(folders)
	if err != nil {
		return err
	}
	return db.SetSetting(ctx, FoldersSetting, string(raw))
}

func NormalizeROMFolder(path string) (string, error) {
	absolute, err := NormalizeROMFolderPath(path)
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

func normalizeROMFolder(path string) (string, error) { return NormalizeROMFolder(path) }

func NormalizeROMFolderPath(path string) (string, error) {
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

func normalizeROMFolderPath(path string) (string, error) { return NormalizeROMFolderPath(path) }

func (s *Service) Catalog() []emutypes.EmulatorDefinition {
	provider, _ := s.provider()
	if provider == nil {
		return nil
	}
	return provider.Catalog()
}

func (s *Service) Save(ctx context.Context, input emutypes.CustomEmulator) error {
	provider, _ := s.provider()
	if provider == nil {
		return fmt.Errorf("emulation provider is not registered")
	}
	if provider.IsBuiltIn(input.ID) {
		return fmt.Errorf("this emulator is built in and cannot be overwritten")
	}
	normalized, err := provider.Normalize(emutypes.EmulatorDefinition{
		ID: input.ID, Name: input.Name, Executable: input.Executable,
		FlatpakID: input.FlatpakID, Profiles: input.Profiles,
	})
	if err != nil {
		return err
	}
	raw, err := json.Marshal(normalized.Profiles)
	if err != nil {
		return err
	}
	if err := s.db.SaveCustomEmulator(ctx, database.EmulatorRecord{
		ID: normalized.ID, Name: normalized.Name, Executable: normalized.Executable,
		FlatpakID: normalized.FlatpakID, ProfilesJSON: string(raw),
	}); err != nil {
		return err
	}
	return s.Load(ctx)
}

func (s *Service) Remove(ctx context.Context, id string) error {
	provider, _ := s.provider()
	if provider == nil {
		return fmt.Errorf("emulation provider is not registered")
	}
	id = strings.TrimSpace(id)
	if id == "" || provider.IsBuiltIn(id) {
		return fmt.Errorf("only custom emulators can be removed")
	}
	if err := s.db.DeleteCustomEmulator(ctx, id); err != nil {
		return err
	}
	mapping, err := s.FolderProfiles(ctx)
	if err != nil {
		return err
	}
	for folder, profileID := range mapping {
		if strings.HasPrefix(profileID, id+":") || profileID == id {
			delete(mapping, folder)
		}
	}
	if err := s.SaveFolderProfiles(ctx, mapping); err != nil {
		return err
	}
	provider.SetFolderProfiles(mapping)
	return s.Load(ctx)
}

func (s *Service) FolderProfiles(ctx context.Context) (map[string]string, error) {
	raw, err := s.db.GetSetting(ctx, FolderProfilesSetting)
	if err != nil {
		if err == database.ErrSettingNotFound {
			return make(map[string]string), nil
		}
		return nil, err
	}
	mapping := make(map[string]string)
	if err := json.Unmarshal([]byte(raw), &mapping); err != nil {
		return make(map[string]string), nil
	}
	return mapping, nil
}

func (s *Service) SaveFolderProfiles(ctx context.Context, mapping map[string]string) error {
	if mapping == nil {
		mapping = make(map[string]string)
	}
	raw, err := json.Marshal(mapping)
	if err != nil {
		return err
	}
	return s.db.SetSetting(ctx, FolderProfilesSetting, string(raw))
}

func (s *Service) SetFolderProfile(ctx context.Context, folder, profileID string) error {
	mapping, err := s.FolderProfiles(ctx)
	if err != nil {
		return err
	}
	if profileID == "" {
		delete(mapping, folder)
	} else {
		mapping[folder] = profileID
	}
	if err := s.SaveFolderProfiles(ctx, mapping); err != nil {
		return err
	}
	if provider, _ := s.provider(); provider != nil {
		provider.SetFolderProfiles(mapping)
	}
	return nil
}

func (s *Service) Profiles() map[string]string {
	provider, _ := s.provider()
	if provider == nil {
		return nil
	}
	return provider.FolderProfiles()
}

func (s *Service) FindProfile(profileID string) (emutypes.EmulatorProfile, bool) {
	provider, _ := s.provider()
	if provider == nil {
		return emutypes.EmulatorProfile{}, false
	}
	return provider.FindEmulatorProfile(profileID)
}

func (s *Service) Folders() []string {
	provider, _ := s.provider()
	if provider == nil {
		return nil
	}
	return provider.Folders()
}

func (s *Service) SetFolders(folders []string) {
	provider, _ := s.provider()
	if provider != nil {
		provider.SetFolders(folders)
	}
}

func (s *Service) ClearFolders(ctx context.Context) error {
	if err := s.db.SetSetting(ctx, FoldersSetting, "[]"); err != nil {
		return err
	}
	if err := s.SaveFolderProfiles(ctx, nil); err != nil {
		return err
	}
	if provider, _ := s.provider(); provider != nil {
		provider.SetFolders(nil)
		provider.SetFolderProfiles(nil)
	}
	return nil
}

func (s *Service) provider() (store.EmulationLibrary, string) {
	for id, provider := range s.providers {
		if emulation, ok := provider.(store.EmulationLibrary); ok {
			return emulation, id
		}
	}
	return nil, ""
}

func ValidateProfile(profile emutypes.EmulatorProfile) error {
	if strings.TrimSpace(profile.Executable) == "" && strings.TrimSpace(profile.FlatpakID) == "" {
		return fmt.Errorf("inform an emulator executable or Flatpak ID")
	}
	if len(profile.Extensions) == 0 {
		return fmt.Errorf("inform at least one ROM extension")
	}
	for _, extension := range profile.Extensions {
		if strings.TrimSpace(extension) == "" {
			return fmt.Errorf("empty ROM extension")
		}
	}
	return nil
}
