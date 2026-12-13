package pluginapi

import (
	"context"
	"encoding/json"
	"time"
)

// GameData is the complete data view for one game. Standard game properties
// live under Game; plugin-owned extension values are grouped by namespace in
// Plugins. Image values are URLs or filesystem paths, never image bytes.
type GameData struct {
	Game    map[string]json.RawMessage `json:"game,omitempty"`
	Plugins map[string]PluginGameData  `json:"plugins,omitempty"`
}

// GameDataUpdate is the input to AddGameData. Fields and ExpiresAt target the
// calling plugin's namespace automatically. Game and Plugins are explicit
// destinations for base-game or cross-plugin updates.
type GameDataUpdate struct {
	Fields    map[string]json.RawMessage `json:"fields,omitempty"`
	ExpiresAt *time.Time                 `json:"expiresAt,omitempty"`
	Game      map[string]json.RawMessage `json:"game,omitempty"`
	Plugins   map[string]PluginGameData  `json:"plugins,omitempty"`
}

// PluginGameData contains fields for one plugin namespace. ExpiresAt is
// optional: nil means the data does not expire automatically. CheckedAt is set
// by the Core after a successful update and is read-only in normal responses.
type PluginGameData struct {
	Name       string                     `json:"name,omitempty"`
	Definition []PluginDataField          `json:"definition,omitempty"`
	Fields     map[string]json.RawMessage `json:"fields,omitempty"`
	CheckedAt  *time.Time                 `json:"checkedAt,omitempty"`
	ExpiresAt  *time.Time                 `json:"expiresAt,omitempty"`
}

// GameDataAPI is the Core-owned persistence API injected into plugins that
// implement GameDataAPIConsumer. AddGameData applies a partial update: omitted
// fields are preserved. A plugin may write the standard game group or any
// plugin namespace; the namespace identifies storage, not write permission.
// GetGameData without a namespace returns the complete view. Supplying "game"
// returns only standard properties; any other namespace returns only that
// plugin's extension group. Reads consult Core persistence on every call, so
// a background write appears in the next read; an already-rendered screen is
// not pushed a separate refresh event.
type GameDataAPI interface {
	AddGameData(ctx context.Context, gameID string, update GameDataUpdate) error
	GetGameData(ctx context.Context, gameID string, namespace ...string) (GameData, error)
}

// GameDataAPIConsumer receives a scoped API client from the Core. The client
// records which plugin made a call for diagnostics, but does not restrict the
// namespaces the plugin can read or update.
type GameDataAPIConsumer interface {
	SetGameDataAPI(api GameDataAPI)
}

// ConfigurablePlugin is implemented by plugins that use saved settings. The
// Core applies settings before injecting other optional APIs.
type ConfigurablePlugin interface {
	Plugin
	WithSettings(settings map[string]string) Plugin
	Configured() bool
}

// GameDataRefresher is implemented by the plugin whose namespace has expired.
// The Core calls it with the internal game ID; the plugin can read existing
// values, fetch fresh data, and write the result through GameDataAPI.
type GameDataRefresher interface {
	RefreshGameData(ctx context.Context, gameID string) error
}
