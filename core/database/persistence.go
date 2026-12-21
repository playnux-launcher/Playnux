package database

import (
	"context"
	"encoding/json"
	"time"

	authsession "github.com/playnux/core/auth/session"
	gamemodel "github.com/playnux/core/game"
)

// Persistence is the subset of database operations consumed by application
// services. DB implements this contract; tests can supply an isolated store.
type Persistence interface {
	gameStore
	sessionStore
	settingStore
	emulatorStore
	pluginDataStore
	Close() error
}

type gameStore interface {
	UpsertGames(ctx context.Context, games []*gamemodel.Game) error
	UpsertStoreGames(ctx context.Context, games []*gamemodel.Game) error
	ListGames(ctx context.Context, filter string, limit int) ([]*gamemodel.Game, error)
	SearchGames(ctx context.Context, term string, limit int) ([]*gamemodel.Game, error)
	SearchGamesIn(ctx context.Context, term string, hidden bool, limit int) ([]*gamemodel.Game, error)
	GetGame(ctx context.Context, id string) (*gamemodel.Game, error)
	RecordGameSession(ctx context.Context, id string, seconds uint64, newSession bool) error
	UpdateGameMetadata(ctx context.Context, game *gamemodel.Game) error
	UpdateGameDataFields(ctx context.Context, gameID string, fields map[string]json.RawMessage) error
	SetGameArtwork(ctx context.Context, id, field, image string) error
	DeleteGamesByGameIDPrefix(ctx context.Context, source, prefix string) (int64, error)
	DeleteGamesOwnedByPlugin(ctx context.Context, pluginID string, ids []string) (int64, error)
	StoreMetadata(ctx context.Context, pluginID, gameID string) (*gamemodel.Game, error)
	StoreMetadataNamedIDs(ctx context.Context, pluginID string) (map[string]bool, error)
	ClearLibrary(ctx context.Context) error
	PluginDataForEntity(ctx context.Context, entity, entityID string) (map[string]map[string]json.RawMessage, error)
	PluginDataForPluginEntity(ctx context.Context, pluginID, entity, entityID string) (map[string]json.RawMessage, error)
	PluginGameData(ctx context.Context, pluginID, gameID string) (PluginGameDataRecord, error)
	PluginGameDataForGame(ctx context.Context, gameID string) (map[string]PluginGameDataRecord, error)
	SavePluginGameData(ctx context.Context, pluginID, gameID string, fields map[string]json.RawMessage, checkedAt time.Time, expiresAt *time.Time) error
	DeletePluginDataForPlugin(ctx context.Context, pluginID string) error
	MissingPluginGameIDs(ctx context.Context, pluginID string, limit int) ([]string, error)
	MissingPluginGameIDsAfter(ctx context.Context, pluginID, afterID string, limit int) ([]string, error)
}

type sessionStore interface {
	SaveSession(ctx context.Context, session *authsession.Session) error
	LoadSession(ctx context.Context, pluginID string) (*authsession.Session, error)
	DeleteSession(ctx context.Context, pluginID string) error
}

type settingStore interface {
	GetSetting(ctx context.Context, key string) (string, error)
	SetSetting(ctx context.Context, key, value string) error
}

type emulatorStore interface {
	ListCustomEmulators(ctx context.Context) ([]EmulatorRecord, error)
	SaveCustomEmulator(ctx context.Context, record EmulatorRecord) error
	DeleteCustomEmulator(ctx context.Context, id string) error
}

type pluginDataStore interface {
	GetPluginData(ctx context.Context, pluginID, entity, entityID, key string) ([]byte, error)
	PutPluginData(ctx context.Context, pluginID, entity, entityID, key string, value []byte) error
	DeletePluginData(ctx context.Context, pluginID, entity, entityID, key string) error
}
