package linux

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"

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

func (p *Provider) ClearLibrarySelection(ctx context.Context) error {
	p.SetSelection(nil)
	if dataAPI := p.pluginDataAPI(); dataAPI != nil {
		_, err := dataAPI.AddPluginData(ctx, pluginapi.PluginDataUpdate{Fields: map[string]json.RawMessage{"selected_game_ids": json.RawMessage(`[]`)}})
		return err
	}
	return nil
}

// RunAction uses only generic plugin-owned data and source-library operations.
// Candidate discovery and candidate selection stay inside this plugin.
func (p *Provider) RunAction(ctx context.Context, actionID string, args json.RawMessage) (json.RawMessage, error) {
	switch actionID {
	case "linux.list-candidates":
		candidates := p.Candidates()
		library := p.gameLibraryAPI()
		if library == nil {
			return nil, fmt.Errorf("local games plugin is not ready")
		}
		page, err := library.GetGames(ctx, game.GameQuery{Fields: []string{"game_id", "plugin_id"}, Limit: 0})
		if err != nil {
			return nil, err
		}
		present := make(map[string]bool, len(page.Items))
		for _, item := range page.Items {
			id, _ := item["game_id"].(string)
			pluginID, _ := item["plugin_id"].(string)
			if id != "" && pluginID == p.ID() {
				present[id] = true
			}
		}
		result := make([]pluginapi.GameCandidate, 0, len(candidates))
		for _, candidate := range candidates {
			if candidate == nil {
				continue
			}
			result = append(result, pluginapi.GameCandidate{
				ID: candidate.GameID, Name: candidate.Name, Executable: candidate.Executable,
				Source: candidate.Source, Icon: candidate.Icon, Added: present[candidate.GameID],
			})
		}
		return json.Marshal(result)
	case "linux.add-games":
		var input struct {
			CandidateIDs []string `json:"candidate_ids"`
			IDs          []string `json:"ids"`
		}
		if err := json.Unmarshal(args, &input); err != nil {
			return nil, fmt.Errorf("linux.add-games: invalid arguments: %w", err)
		}
		ids := input.CandidateIDs
		if len(ids) == 0 {
			ids = input.IDs
		}
		dataAPI, library := p.pluginDataAPI(), p.gameLibraryAPI()
		if dataAPI == nil || library == nil {
			return nil, fmt.Errorf("local games plugin is not ready")
		}
		available := make(map[string]bool)
		for _, candidate := range p.Candidates() {
			if candidate != nil {
				available[candidate.GameID] = true
			}
		}
		selected := make(map[string]bool)
		for _, id := range p.Selection() {
			selected[id] = true
		}
		for _, id := range ids {
			id = strings.TrimSpace(id)
			if id == "" || !available[id] {
				return nil, fmt.Errorf("linux.add-games: candidate %q is no longer available", id)
			}
			selected[id] = true
		}
		merged := make([]string, 0, len(selected))
		for id := range selected {
			merged = append(merged, id)
		}
		p.SetSelection(merged)
		encoded, err := json.Marshal(merged)
		if err != nil {
			return nil, err
		}
		if _, err := dataAPI.AddPluginData(ctx, pluginapi.PluginDataUpdate{Fields: map[string]json.RawMessage{
			"selected_game_ids": encoded,
		}}); err != nil {
			return nil, err
		}
		count, err := library.SyncLibrary(ctx)
		if err != nil {
			return nil, err
		}
		return json.Marshal(map[string]any{"games": count})
	default:
		return nil, fmt.Errorf("unknown local plugin action %q", actionID)
	}
}
