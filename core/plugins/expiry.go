package plugins

import (
	"context"
	"errors"
	"fmt"
	"log"
	"sync"
	"time"

	"github.com/playnux/core/database"
	"github.com/playnux/core/plugins/api"
)

const (
	expiryLastRunKey = "game_data.expiry.last_run"
	expiryInterval   = 24 * time.Hour
	expiryBatch      = 1000
	jobInterval      = 750 * time.Millisecond
	attemptCooldown  = 24 * time.Hour
)

type GameDataJob struct{ PluginID, GameID string }

// QueueState is provided by the application composition root and retained for
// the lifetime of the worker. It contains only queue mechanics, not policy.
type QueueState struct {
	Jobs        chan GameDataJob
	Mu          *sync.Mutex
	Queued      *map[string]struct{}
	Attempted   *map[string]time.Time
	ScanRunning *bool
}

type ExpiryStore interface {
	GetSetting(context.Context, string) (string, error)
	SetSetting(context.Context, string, string) error
}
type expiredDataStore interface {
	ExpiredPluginGameData(context.Context, time.Time, int) ([]database.PluginGameDataRecord, error)
}

type ExpiryCallbacks struct {
	Disabled   func(string) bool
	Configured func(string) bool
	Refresher  func(string) (pluginapi.GameDataRefresher, bool)
	Refresh    func(context.Context, pluginapi.GameDataRefresher, string) error
}

type ExpiryWorker struct {
	Store     ExpiryStore
	State     QueueState
	Callbacks ExpiryCallbacks
}

func jobKey(pluginID, gameID string) string { return pluginID + "\x00" + gameID }

func (w ExpiryWorker) Queue(pluginID, gameID string) bool {
	state := w.State
	if state.Mu == nil || state.Queued == nil || state.Attempted == nil || state.Jobs == nil {
		return false
	}
	state.Mu.Lock()
	defer state.Mu.Unlock()
	key := jobKey(pluginID, gameID)
	if attempted := (*state.Attempted)[key]; !attempted.IsZero() && time.Since(attempted) < attemptCooldown {
		return true
	}
	if _, exists := (*state.Queued)[key]; exists {
		return true
	}
	(*state.Queued)[key] = struct{}{}
	select {
	case state.Jobs <- GameDataJob{PluginID: pluginID, GameID: gameID}:
		return true
	default:
		delete(*state.Queued, key)
		return false
	}
}

func (w ExpiryWorker) Finish(job GameDataJob) {
	if w.State.Mu == nil || w.State.Queued == nil {
		return
	}
	w.State.Mu.Lock()
	delete(*w.State.Queued, jobKey(job.PluginID, job.GameID))
	w.State.Mu.Unlock()
}

func (w ExpiryWorker) Scan(ctx context.Context) error {
	state := w.State
	if state.Mu == nil || state.ScanRunning == nil {
		return errors.New("game-data expiry state is not initialized")
	}
	state.Mu.Lock()
	if *state.ScanRunning {
		state.Mu.Unlock()
		return nil
	}
	*state.ScanRunning = true
	state.Mu.Unlock()
	defer func() { state.Mu.Lock(); *state.ScanRunning = false; state.Mu.Unlock() }()

	now := time.Now().UTC()
	lastRunRaw, err := w.Store.GetSetting(ctx, expiryLastRunKey)
	if err == nil {
		lastRun, parseErr := time.Parse(time.RFC3339Nano, lastRunRaw)
		if parseErr == nil && now.Sub(lastRun) < expiryInterval {
			return nil
		}
	} else if !errors.Is(err, database.ErrSettingNotFound) {
		return fmt.Errorf("read game-data expiry scan time: %w", err)
	}
	store, ok := w.Store.(expiredDataStore)
	if !ok {
		return errors.New("database does not support expired plugin game data queries")
	}
	expired, err := store.ExpiredPluginGameData(ctx, now, expiryBatch)
	if err != nil {
		return err
	}
	if err := w.Store.SetSetting(ctx, expiryLastRunKey, now.Format(time.RFC3339Nano)); err != nil {
		return fmt.Errorf("save game-data expiry scan time: %w", err)
	}
	for _, record := range expired {
		if w.Callbacks.Disabled(record.PluginID) || !w.Callbacks.Configured(record.PluginID) {
			continue
		}
		if _, ok := w.Callbacks.Refresher(record.PluginID); !ok {
			continue
		}
		w.Queue(record.PluginID, record.GameID)
	}
	return nil
}

func (w ExpiryWorker) Run(ctx context.Context) {
	if err := w.Scan(ctx); err != nil && ctx.Err() == nil {
		log.Printf("queue expired plugin game data: %v", err)
	}
	expiryTicker := time.NewTicker(time.Hour)
	jobTicker := time.NewTicker(jobInterval)
	defer expiryTicker.Stop()
	defer jobTicker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-expiryTicker.C:
			if err := w.Scan(ctx); err != nil && ctx.Err() == nil {
				log.Printf("queue expired plugin game data: %v", err)
			}
		case <-jobTicker.C:
			select {
			case job := <-w.State.Jobs:
				w.Process(ctx, job)
				w.Finish(job)
			default:
			}
		}
	}
}

func (w ExpiryWorker) Process(ctx context.Context, job GameDataJob) {
	key := jobKey(job.PluginID, job.GameID)
	if w.State.Mu != nil && w.State.Attempted != nil {
		w.State.Mu.Lock()
		(*w.State.Attempted)[key] = time.Now()
		w.State.Mu.Unlock()
	}
	if w.Callbacks.Disabled(job.PluginID) {
		return
	}
	refresher, ok := w.Callbacks.Refresher(job.PluginID)
	if !ok {
		return
	}
	callCtx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()
	if err := w.Callbacks.Refresh(callCtx, refresher, job.GameID); err != nil && ctx.Err() == nil {
		log.Printf("refresh %s data for game %s: %v", job.PluginID, job.GameID, err)
	}
}
