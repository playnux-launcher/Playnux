package app

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"strings"

	"github.com/playnux/core/game"
	"github.com/playnux/core/plugins/api"
)

const pluginGlobalEntityID = "global"

type pluginDataClient struct {
	core     *App
	callerID string
}

var _ pluginapi.PluginDataAPI = (*pluginDataClient)(nil)

func (c *App) pluginDataClient(callerID string) pluginapi.PluginDataAPI {
	return &pluginDataClient{core: c, callerID: callerID}
}

func (client *pluginDataClient) GetPluginData(ctx context.Context) (pluginapi.PluginData, error) {
	fields, err := client.core.db.PluginDataForPluginEntity(ctx, client.callerID, "plugin", pluginGlobalEntityID)
	if err != nil {
		return pluginapi.PluginData{}, fmt.Errorf("plugin %q GetPluginData: %w", client.callerID, err)
	}
	if fields == nil {
		fields = make(map[string]json.RawMessage)
	}
	return pluginapi.PluginData{Fields: fields}, nil
}

func (client *pluginDataClient) AddPluginData(ctx context.Context, update pluginapi.PluginDataUpdate) (pluginapi.PluginData, error) {
	const maxUpdateBytes = 1 << 20
	total := 0
	for key, value := range update.Fields {
		key = strings.TrimSpace(key)
		if key == "" {
			return pluginapi.PluginData{}, fmt.Errorf("plugin %q AddPluginData: field key is required", client.callerID)
		}
		if !json.Valid(value) {
			return pluginapi.PluginData{}, fmt.Errorf("plugin %q AddPluginData: field %q is not valid JSON", client.callerID, key)
		}
		total += len(key) + len(value)
	}
	if total > maxUpdateBytes {
		return pluginapi.PluginData{}, fmt.Errorf("plugin %q AddPluginData: update exceeds 1 MiB", client.callerID)
	}
	for key, value := range update.Fields {
		key = strings.TrimSpace(key)
		if bytes.Equal(bytes.TrimSpace(value), []byte("null")) {
			if err := client.core.db.DeletePluginData(ctx, client.callerID, "plugin", pluginGlobalEntityID, key); err != nil {
				return pluginapi.PluginData{}, fmt.Errorf("plugin %q AddPluginData: remove %q: %w", client.callerID, key, err)
			}
			continue
		}
		if err := client.core.db.PutPluginData(ctx, client.callerID, "plugin", pluginGlobalEntityID, key, value); err != nil {
			return pluginapi.PluginData{}, fmt.Errorf("plugin %q AddPluginData: save %q: %w", client.callerID, key, err)
		}
	}
	return client.GetPluginData(ctx)
}

type gameLibraryClient struct {
	core     *App
	callerID string
}

var _ pluginapi.GameLibraryAPI = (*gameLibraryClient)(nil)

func (c *App) gameLibraryClient(callerID string) pluginapi.GameLibraryAPI {
	return &gameLibraryClient{core: c, callerID: callerID}
}

func (client *gameLibraryClient) GetGames(ctx context.Context, query game.GameQuery) (game.GamePage, error) {
	return client.core.GetGames(ctx, query)
}

func (client *gameLibraryClient) SyncLibrary(ctx context.Context) (int, error) {
	games, err := client.core.SyncStore(ctx, client.callerID)
	if err != nil {
		return 0, fmt.Errorf("plugin %q SyncLibrary: %w", client.callerID, err)
	}
	return len(games), nil
}

func (client *gameLibraryClient) RemoveGames(ctx context.Context, gameIDs []string) (int, error) {
	count, err := client.core.db.DeleteGamesOwnedByPlugin(ctx, client.callerID, gameIDs)
	if err != nil {
		return 0, fmt.Errorf("plugin %q RemoveGames: %w", client.callerID, err)
	}
	return int(count), nil
}
