package app

import (
	"context"
	"log"
	"sync"
	"time"

	gamemodel "github.com/playnux/core/game"
)

// sessionCheckpointInterval controls how often an active session saves partial
// playtime. Tests may shorten it.
var sessionCheckpointInterval = 30 * time.Second

// GameplaySink receives gameplay state transitions so the UI can show or log
// them. The Core tracks sessions without depending on Wails.
type GameplaySink interface {
	GameplaySessionStarted(game *gamemodel.Game)
	GameplaySessionUpdated(game *gamemodel.Game)
	GameplaySessionStopped(game *gamemodel.Game)
	GameplayLaunchFailed(game *gamemodel.Game, message string)
}

type playSession struct {
	game      *gamemodel.Game
	startedAt time.Time
	stop      chan struct{}
	stopOnce  sync.Once
	done      chan struct{}
}

func (s *playSession) requestStop() {
	s.stopOnce.Do(func() { close(s.stop) })
}

func (c *App) SetGameplaySink(sink GameplaySink) {
	c.gameplayMu.Lock()
	c.gameplaySink = sink
	c.gameplayMu.Unlock()
}

func (c *App) emitGameplay(notify func(GameplaySink)) {
	c.gameplayMu.RLock()
	sink := c.gameplaySink
	c.gameplayMu.RUnlock()
	if sink != nil {
		notify(sink)
	}
}

// GameSessionStarted begins local playtime tracking after the launcher sees
// the game's process. Duplicate starts for the same game are ignored.
func (c *App) GameSessionStarted(game *gamemodel.Game) {
	if game == nil || c.closing.Load() {
		return
	}
	c.sessionsMu.Lock()
	if c.closing.Load() {
		c.sessionsMu.Unlock()
		return
	}
	if _, exists := c.sessions[game.ID]; exists {
		c.sessionsMu.Unlock()
		return
	}
	session := &playSession{
		game:      game,
		startedAt: time.Now(),
		stop:      make(chan struct{}),
		done:      make(chan struct{}),
	}
	c.sessions[game.ID] = session
	c.sessionsWG.Add(1)
	c.sessionsMu.Unlock()

	c.emitGameplay(func(sink GameplaySink) { sink.GameplaySessionStarted(game) })
	go c.trackPlaySession(session)
}

func (c *App) trackPlaySession(session *playSession) {
	defer c.sessionsWG.Done()
	defer close(session.done)
	ticker := time.NewTicker(sessionCheckpointInterval)
	defer ticker.Stop()
	last := session.startedAt
	newSession := true
	flush := func() {
		now := time.Now()
		seconds := uint64(now.Sub(last) / time.Second)
		if seconds == 0 && !newSession {
			return
		}
		if err := c.libraryService.RecordSession(context.Background(), session.game.ID, seconds, newSession); err != nil {
			log.Printf("playtime: save session for %s: %v", session.game.Name, err)
			return
		}
		newSession = false
		last = now
		if updated, err := c.libraryService.GetGame(context.Background(), session.game.ID); err == nil && updated != nil {
			session.game = updated
		}
		c.emitGameplay(func(sink GameplaySink) { sink.GameplaySessionUpdated(session.game) })
	}
	for {
		select {
		case <-ticker.C:
			flush()
		case <-session.stop:
			flush()
			return
		}
	}
}

// GameSessionStopped flushes the final partial interval and ends tracking.
func (c *App) GameSessionStopped(game *gamemodel.Game) {
	if game == nil {
		return
	}
	c.sessionsMu.Lock()
	session := c.sessions[game.ID]
	if session != nil {
		delete(c.sessions, game.ID)
	}
	c.sessionsMu.Unlock()
	if session == nil {
		return
	}
	session.requestStop()
	<-session.done
	if !c.closing.Load() {
		c.emitGameplay(func(sink GameplaySink) { sink.GameplaySessionStopped(session.game) })
	}
}

// stopSessions flushes every active session before the database closes.
func (c *App) stopSessions() {
	c.sessionsMu.Lock()
	active := make([]*playSession, 0, len(c.sessions))
	for id, session := range c.sessions {
		active = append(active, session)
		delete(c.sessions, id)
	}
	c.sessionsMu.Unlock()
	for _, session := range active {
		session.requestStop()
		<-session.done
	}
	c.sessionsWG.Wait()
}

func (c *App) launchFailed(game *gamemodel.Game, message string) {
	if game == nil || c.closing.Load() {
		return
	}
	log.Printf("launch: %s failed: %s", game.Name, message)
	c.emitGameplay(func(sink GameplaySink) { sink.GameplayLaunchFailed(game, message) })
}
