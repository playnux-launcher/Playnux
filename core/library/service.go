// Package library owns the processing of game records shared by every source.
// Application entry points in app call this service and return its results.
package library

import (
	"context"
	"fmt"
	"strings"
	"sync"

	gamemodel "github.com/playnux/core/game"
	"github.com/playnux/core/sources/contracts"
)

// Store is the persistence surface required by the library service.
type Store interface {
	UpsertGames(context.Context, []*gamemodel.Game) error
	ListGames(context.Context, string, int) ([]*gamemodel.Game, error)
	GetGame(context.Context, string) (*gamemodel.Game, error)
	RecordGameSession(context.Context, string, uint64, bool) error
	UpdateGameDetails(context.Context, *gamemodel.Game) error
	SetGameFavorite(context.Context, string, bool) error
	SetGameHidden(context.Context, string, bool) error
	SearchGames(context.Context, string, int) ([]*gamemodel.Game, error)
	StoreMetadata(context.Context, string, string) (*gamemodel.Game, error)
	SetGameArtwork(context.Context, string, string, string) error
	ClearLibrary(context.Context) error
	DeleteGamesByGameIDPrefix(context.Context, string, string) (int64, error)
	GetSetting(context.Context, string) (string, error)
	SetSetting(context.Context, string, string) error
}

type Preferences struct {
	Unify    bool
	Priority []string
}

type Service struct {
	db        Store
	providers map[string]store.StoreProvider
	mu        sync.RWMutex
	prefs     Preferences
}

func (s *Service) Load(ctx context.Context) error {
	if err := s.loadSelection(ctx); err != nil {
		return err
	}
	return s.loadSettings(ctx)
}

func New(db Store, providers map[string]store.StoreProvider) *Service {
	return &Service{db: db, providers: providers}
}

func (s *Service) GetGame(ctx context.Context, id string) (*gamemodel.Game, error) {
	if strings.TrimSpace(id) == "" {
		return nil, fmt.Errorf("empty game id")
	}
	return s.db.GetGame(ctx, id)
}

// AddGame persists a prepared game record and returns the stored version.
// Source-specific discovery and validation belong to the source domain.
func (s *Service) AddGame(ctx context.Context, prepared *gamemodel.Game) (*gamemodel.Game, error) {
	if prepared == nil {
		return nil, fmt.Errorf("game is required")
	}
	if strings.TrimSpace(prepared.Name) == "" || strings.TrimSpace(prepared.GameID) == "" {
		return nil, fmt.Errorf("game name and source id are required")
	}
	if err := s.db.UpsertGames(ctx, []*gamemodel.Game{prepared}); err != nil {
		return nil, err
	}
	return s.db.GetGame(ctx, prepared.ID)
}

func (s *Service) RecordSession(ctx context.Context, id string, seconds uint64, newSession bool) error {
	return s.db.RecordGameSession(ctx, id, seconds, newSession)
}

func (s *Service) SetFavorite(ctx context.Context, id string, favorite bool) (*gamemodel.Game, error) {
	id = strings.TrimSpace(id)
	if err := s.db.SetGameFavorite(ctx, id, favorite); err != nil {
		return nil, err
	}
	return s.db.GetGame(ctx, id)
}

func (s *Service) SetHidden(ctx context.Context, id string, hidden bool) (*gamemodel.Game, error) {
	id = strings.TrimSpace(id)
	if err := s.db.SetGameHidden(ctx, id, hidden); err != nil {
		return nil, err
	}
	return s.db.GetGame(ctx, id)
}

func (s *Service) HiddenGames(ctx context.Context) ([]*gamemodel.Game, error) {
	return s.db.ListGames(ctx, "hidden", 5000)
}
