package app

import (
	"context"

	"github.com/playnux/core/database"
	"github.com/playnux/core/models"
)

// dataStore describes only what the App consumes from persistence. *database.DB
// satisfies the interface, but the App depends on the contract rather than on
// the concrete package.
type dataStore interface {
	gameStore
	sessionStore
	settingStore
	emulatorStore
	compatibilityCacheStore
	Close() error
}

type gameStore interface {
	UpsertGames(ctx context.Context, games []*models.Game) error
	UpsertStoreGames(ctx context.Context, games []*models.Game) error
	ListGames(ctx context.Context, filter string, limit int) ([]*models.Game, error)
	SearchGames(ctx context.Context, term string, limit int) ([]*models.Game, error)
	GetGame(ctx context.Context, id string) (*models.Game, error)
	RecordGameSession(ctx context.Context, id string, seconds uint64, newSession bool) error
	UpdateGameMetadata(ctx context.Context, game *models.Game) error
	UpdateGameDetails(ctx context.Context, game *models.Game) error
	SetGameFavorite(ctx context.Context, id string, favorite bool) error
	SetGameHidden(ctx context.Context, id string, hidden bool) error
	SetGameArtwork(ctx context.Context, id, field, image string) error
	DeleteGamesByGameIDPrefix(ctx context.Context, source, prefix string) (int64, error)
	StoreMetadata(ctx context.Context, pluginID, gameID string) (*models.Game, error)
	ClearLibrary(ctx context.Context) error
}

type sessionStore interface {
	SaveSession(ctx context.Context, session *models.Session) error
	LoadSession(ctx context.Context, pluginID string) (*models.Session, error)
	DeleteSession(ctx context.Context, pluginID string) error
}

type settingStore interface {
	GetSetting(ctx context.Context, key string) (string, error)
	SetSetting(ctx context.Context, key, value string) error
}

type emulatorStore interface {
	ListCustomEmulators(ctx context.Context) ([]database.EmulatorRecord, error)
	SaveCustomEmulator(ctx context.Context, record database.EmulatorRecord) error
	DeleteCustomEmulator(ctx context.Context, id string) error
}

type compatibilityCacheStore interface {
	GetPluginData(ctx context.Context, pluginID, entity, entityID, key string) ([]byte, error)
	PutPluginData(ctx context.Context, pluginID, entity, entityID, key string, value []byte) error
}
