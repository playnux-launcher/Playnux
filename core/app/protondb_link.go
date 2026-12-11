package app

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"regexp"
	"strings"
)

var steamAppIDPattern = regexp.MustCompile(`^[1-9][0-9]{0,9}$`)

type SteamAppCandidate struct {
	AppID string `json:"app_id"`
	Name  string `json:"name"`
	Image string `json:"image"`
}

type GamePluginProperty struct {
	PluginID    string `json:"plugin_id"`
	PluginName  string `json:"plugin_name"`
	Key         string `json:"key"`
	Label       string `json:"label"`
	Type        string `json:"type"`
	Tab         string `json:"tab"`
	Description string `json:"description,omitempty"`
	Value       any    `json:"value,omitempty"`
}

func (c *App) GamePluginProperties(ctx context.Context, gameID string) ([]GamePluginProperty, error) {
	if _, err := c.GetGame(ctx, gameID); err != nil {
		return nil, err
	}
	properties := []GamePluginProperty{}
	for _, plugin := range c.plugins.All() {
		manifest := plugin.Manifest()
		if _, disabled := c.pluginDisabled(manifest.ID); disabled {
			continue
		}
		for _, field := range manifest.GameProperties {
			var value any
			if raw, err := c.db.GetPluginData(ctx, manifest.ID, "game", gameID, field.Key); err == nil {
				_ = json.Unmarshal(raw, &value)
			}
			properties = append(properties, GamePluginProperty{PluginID: manifest.ID, PluginName: manifest.Name, Key: field.Key, Label: field.Label, Type: field.Type, Tab: field.Tab, Description: field.Description, Value: value})
		}
	}
	return properties, nil
}

func (c *App) SetGamePluginProperty(ctx context.Context, gameID, pluginID, key string, value any) error {
	if _, err := c.GetGame(ctx, gameID); err != nil {
		return err
	}
	fieldType := ""
	for _, plugin := range c.plugins.All() {
		manifest := plugin.Manifest()
		if manifest.ID != pluginID {
			continue
		}
		if _, disabled := c.pluginDisabled(manifest.ID); disabled {
			return fmt.Errorf("plugin %s is disabled", manifest.ID)
		}
		for _, field := range manifest.GameProperties {
			if field.Key == key {
				fieldType = field.Type
				break
			}
		}
	}
	if fieldType == "" {
		return fmt.Errorf("unknown game property %s.%s", pluginID, key)
	}
	if fieldType == "steam_game" {
		encoded, err := json.Marshal(value)
		if err != nil {
			return err
		}
		var candidate SteamAppCandidate
		if err := json.Unmarshal(encoded, &candidate); err != nil || !steamAppIDPattern.MatchString(candidate.AppID) || strings.TrimSpace(candidate.Name) == "" {
			return fmt.Errorf("invalid Steam game selection")
		}
	}
	data, err := json.Marshal(value)
	if err != nil {
		return err
	}
	return c.db.PutPluginData(ctx, pluginID, "game", gameID, key, data)
}

func (c *App) SearchSteamApps(ctx context.Context, query string) ([]SteamAppCandidate, error) {
	query = strings.TrimSpace(query)
	if len([]rune(query)) < 2 {
		return []SteamAppCandidate{}, nil
	}
	endpoint := "https://store.steampowered.com/api/storesearch/?" + url.Values{"term": {query}, "l": {"english"}, "cc": {"US"}}.Encode()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, endpoint, nil)
	if err != nil {
		return nil, err
	}
	resp, err := c.httpClient().Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("Steam search returned %s", resp.Status)
	}
	var payload struct {
		Items []struct {
			ID    int    `json:"id"`
			Name  string `json:"name"`
			Type  string `json:"type"`
			Image string `json:"tiny_image"`
		} `json:"items"`
	}
	if err := json.NewDecoder(io.LimitReader(resp.Body, 2<<20)).Decode(&payload); err != nil {
		return nil, err
	}
	items := make([]SteamAppCandidate, 0, 12)
	for _, item := range payload.Items {
		if item.ID <= 0 || item.Name == "" || (item.Type != "" && item.Type != "game") {
			continue
		}
		items = append(items, SteamAppCandidate{AppID: fmt.Sprint(item.ID), Name: item.Name, Image: item.Image})
		if len(items) == 12 {
			break
		}
	}
	return items, nil
}
