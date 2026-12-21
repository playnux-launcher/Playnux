package pluginapi

import (
	"context"
	"encoding/json"

	"github.com/playnux/core/game"
)

// PluginData is the plugin's own global, persistent JSON state. It is separate
// from Settings (which describe user-editable manifest fields) and GameData
// (which belongs to one game). The Core scopes every read/write to the plugin
// that received this API.
type PluginData struct {
	Fields map[string]json.RawMessage `json:"fields,omitempty"`
}

// PluginDataUpdate merges fields into the plugin's global data. Omitted keys
// are preserved; a JSON null removes a key. Values remain opaque to the Core.
type PluginDataUpdate struct {
	Fields map[string]json.RawMessage `json:"fields,omitempty"`
}

// PluginDataAPI stores plugin-owned global state without exposing the database
// or another plugin's namespace.
type PluginDataAPI interface {
	GetPluginData(ctx context.Context) (PluginData, error)
	AddPluginData(ctx context.Context, update PluginDataUpdate) (PluginData, error)
}

type PluginDataAPIConsumer interface {
	SetPluginDataAPI(api PluginDataAPI)
}

// GameLibraryAPI is the generic library capability for plugins that provide a
// game source. SyncLibrary refreshes only the source owned by the caller.
type GameLibraryAPI interface {
	GetGames(ctx context.Context, query game.GameQuery) (game.GamePage, error)
	SyncLibrary(ctx context.Context) (int, error)
	RemoveGames(ctx context.Context, gameIDs []string) (int, error)
}

// GameCandidate is a lightweight source entry the plugin can show before it
// has been imported into the shared library.
type GameCandidate struct {
	ID         string `json:"id"`
	Name       string `json:"name"`
	Executable string `json:"executable,omitempty"`
	Source     string `json:"source,omitempty"`
	Icon       string `json:"icon,omitempty"`
	Added      bool   `json:"added,omitempty"`
	Running    bool   `json:"running,omitempty"`
}

type GameLibraryAPIConsumer interface {
	SetGameLibraryAPI(api GameLibraryAPI)
}
