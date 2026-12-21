package emulation

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"

	coreemulation "github.com/playnux/core/emulation"
	emutypes "github.com/playnux/core/emulation/types"
	"github.com/playnux/core/game"
	"github.com/playnux/core/plugins/api"
)

func (p *Provider) SetPluginDataAPI(api pluginapi.PluginDataAPI) {
	p.mu.Lock()
	p.dataAPI = api
	p.mu.Unlock()
}

func (p *Provider) pluginDataAPI() pluginapi.PluginDataAPI {
	p.mu.RLock()
	defer p.mu.RUnlock()
	return p.dataAPI
}

func (p *Provider) SetGameLibraryAPI(api pluginapi.GameLibraryAPI) {
	p.mu.Lock()
	p.libraryAPI = api
	p.mu.Unlock()
}

func (p *Provider) gameLibraryAPI() pluginapi.GameLibraryAPI {
	p.mu.RLock()
	defer p.mu.RUnlock()
	return p.libraryAPI
}

type savedEmulationState struct {
	Folders         []string             `json:"folders"`
	FolderProfiles  map[string]string    `json:"folder_profiles"`
	CustomEmulators []EmulatorDefinition `json:"custom_emulators"`
}

func (p *Provider) savedState(ctx context.Context) (savedEmulationState, error) {
	api := p.pluginDataAPI()
	if api == nil {
		return savedEmulationState{}, fmt.Errorf("emulation plugin is not ready")
	}
	data, err := api.GetPluginData(ctx)
	if err != nil {
		return savedEmulationState{}, err
	}
	state := savedEmulationState{Folders: p.Folders(), FolderProfiles: p.FolderProfiles()}
	for _, definition := range p.Catalog() {
		if definition.Custom {
			state.CustomEmulators = append(state.CustomEmulators, definition)
		}
	}
	if state.Folders == nil {
		state.Folders = []string{}
	}
	if state.FolderProfiles == nil {
		state.FolderProfiles = map[string]string{}
	}
	if raw := data.Fields["folders"]; len(raw) > 0 {
		if err := json.Unmarshal(raw, &state.Folders); err != nil {
			return state, fmt.Errorf("emulation folders: %w", err)
		}
	}
	if raw := data.Fields["folder_profiles"]; len(raw) > 0 {
		if err := json.Unmarshal(raw, &state.FolderProfiles); err != nil {
			return state, fmt.Errorf("emulation folder_profiles: %w", err)
		}
	}
	if raw := data.Fields["custom_emulators"]; len(raw) > 0 {
		if err := json.Unmarshal(raw, &state.CustomEmulators); err != nil {
			return state, fmt.Errorf("emulation custom_emulators: %w", err)
		}
	}
	p.SetFolders(state.Folders)
	p.SetFolderProfiles(state.FolderProfiles)
	if len(data.Fields["custom_emulators"]) > 0 {
		p.SetCustom(state.CustomEmulators)
	}
	return state, nil
}

func (p *Provider) saveState(ctx context.Context, state savedEmulationState) error {
	if state.Folders == nil {
		state.Folders = []string{}
	}
	if state.FolderProfiles == nil {
		state.FolderProfiles = map[string]string{}
	}
	if state.CustomEmulators == nil {
		state.CustomEmulators = []EmulatorDefinition{}
	}
	folders, err := json.Marshal(state.Folders)
	if err != nil {
		return err
	}
	profiles, err := json.Marshal(state.FolderProfiles)
	if err != nil {
		return err
	}
	custom, err := json.Marshal(state.CustomEmulators)
	if err != nil {
		return err
	}
	_, err = p.pluginDataAPI().AddPluginData(ctx, pluginapi.PluginDataUpdate{Fields: map[string]json.RawMessage{
		"folders": folders, "folder_profiles": profiles, "custom_emulators": custom,
	}})
	if err == nil {
		p.SetFolders(state.Folders)
		p.SetFolderProfiles(state.FolderProfiles)
		p.SetCustom(state.CustomEmulators)
	}
	return err
}

func (p *Provider) RunAction(ctx context.Context, actionID string, args json.RawMessage) (json.RawMessage, error) {
	p.actionMu.Lock()
	defer p.actionMu.Unlock()
	state, err := p.savedState(ctx)
	if err != nil {
		return nil, err
	}
	library := p.gameLibraryAPI()
	if library == nil {
		return nil, fmt.Errorf("emulation plugin is not ready")
	}
	switch actionID {
	case "emulation.state":
		catalog, err := json.Marshal(p.Catalog())
		if err != nil {
			return nil, err
		}
		return json.Marshal(struct {
			Catalog        json.RawMessage   `json:"catalog"`
			Folders        []string          `json:"folders"`
			FolderProfiles map[string]string `json:"folder_profiles"`
		}{catalog, state.Folders, state.FolderProfiles})
	case "emulation.add-folder":
		var input struct {
			Path      string `json:"path"`
			ProfileID string `json:"profile_id"`
		}
		if err := json.Unmarshal(args, &input); err != nil {
			return nil, fmt.Errorf("emulation.add-folder: invalid arguments: %w", err)
		}
		folder, err := coreemulation.NormalizeROMFolder(input.Path)
		if err != nil {
			return nil, err
		}
		if input.ProfileID != "" {
			profile, found := p.FindEmulatorProfile(input.ProfileID)
			if !found {
				return nil, fmt.Errorf("emulator profile not found")
			}
			if profile.Executable == "" && profile.FlatpakID == "" {
				return nil, fmt.Errorf("configure the emulator executable before scanning")
			}
			state.FolderProfiles[folder] = input.ProfileID
		} else {
			// An empty profile selects automatic matching. Clear any previous
			// explicit mapping so editing a folder can switch back to automatic.
			delete(state.FolderProfiles, folder)
		}
		found := false
		for _, current := range state.Folders {
			if current == folder {
				found = true
				break
			}
		}
		if !found {
			state.Folders = append(state.Folders, folder)
		}
		if err := p.saveState(ctx, state); err != nil {
			return nil, err
		}
		count, err := library.SyncLibrary(ctx)
		if err != nil {
			return nil, err
		}
		return json.Marshal(map[string]any{"games": count})
	case "emulation.remove-folder":
		var input struct {
			Path string `json:"path"`
		}
		if err := json.Unmarshal(args, &input); err != nil {
			return nil, fmt.Errorf("emulation.remove-folder: invalid arguments: %w", err)
		}
		folder, err := coreemulation.NormalizeROMFolderPath(input.Path)
		if err != nil {
			return nil, err
		}
		kept := make([]string, 0, len(state.Folders))
		for _, current := range state.Folders {
			if current != folder {
				kept = append(kept, current)
			}
		}
		state.Folders = kept
		delete(state.FolderProfiles, folder)
		if err := p.saveState(ctx, state); err != nil {
			return nil, err
		}
		page, err := library.GetGames(ctx, game.GameQuery{Fields: []string{"id", "game_id", "plugin_id"}})
		if err != nil {
			return nil, err
		}
		hiddenPage, err := library.GetGames(ctx, game.GameQuery{Fields: []string{"id", "game_id", "plugin_id"}, Filters: &game.GameFilters{Hidden: boolPtr(true)}})
		if err != nil {
			return nil, err
		}
		page.Items = append(page.Items, hiddenPage.Items...)
		prefix := "rom:" + folder + "/"
		var remove []string
		seen := make(map[string]bool)
		for _, item := range page.Items {
			pluginID, _ := item["plugin_id"].(string)
			gameID, _ := item["game_id"].(string)
			id, _ := item["id"].(string)
			if pluginID == p.ID() && id != "" && strings.HasPrefix(gameID, prefix) && !seen[id] {
				remove = append(remove, id)
				seen[id] = true
			}
		}
		removed, err := library.RemoveGames(ctx, remove)
		if err != nil {
			return nil, err
		}
		if _, err := library.SyncLibrary(ctx); err != nil {
			return nil, err
		}
		return json.Marshal(map[string]any{"games": removed})
	case "emulation.save-emulator":
		var input emutypes.CustomEmulator
		if err := json.Unmarshal(args, &input); err != nil {
			return nil, fmt.Errorf("emulation.save-emulator: invalid arguments: %w", err)
		}
		if p.IsBuiltIn(input.ID) {
			return nil, fmt.Errorf("this emulator is built in and cannot be overwritten")
		}
		normalized, err := p.Normalize(EmulatorDefinition{ID: input.ID, Name: input.Name, Executable: input.Executable, FlatpakID: input.FlatpakID, Profiles: input.Profiles})
		if err != nil {
			return nil, err
		}
		for index, current := range state.CustomEmulators {
			if current.ID == normalized.ID {
				state.CustomEmulators[index] = normalized
				normalized = EmulatorDefinition{}
				break
			}
		}
		if normalized.ID != "" {
			state.CustomEmulators = append(state.CustomEmulators, normalized)
		}
		if err := p.saveState(ctx, state); err != nil {
			return nil, err
		}
		return json.RawMessage(`null`), nil
	case "emulation.remove-emulator":
		var input struct {
			ID string `json:"id"`
		}
		if err := json.Unmarshal(args, &input); err != nil {
			return nil, fmt.Errorf("emulation.remove-emulator: invalid arguments: %w", err)
		}
		if p.IsBuiltIn(input.ID) {
			return nil, fmt.Errorf("only custom emulators can be removed")
		}
		kept := make([]EmulatorDefinition, 0, len(state.CustomEmulators))
		for _, current := range state.CustomEmulators {
			if current.ID != input.ID {
				kept = append(kept, current)
			}
		}
		state.CustomEmulators = kept
		for folder, profileID := range state.FolderProfiles {
			if strings.HasPrefix(profileID, input.ID+":") || profileID == input.ID {
				delete(state.FolderProfiles, folder)
			}
		}
		if err := p.saveState(ctx, state); err != nil {
			return nil, err
		}
		return json.RawMessage(`null`), nil
	default:
		return nil, fmt.Errorf("unknown emulation action %q", actionID)
	}
}

func boolPtr(value bool) *bool { return &value }
