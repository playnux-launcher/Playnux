package main

import (
	"log"
	"os"
	"time"
)

// startupTimer reports how long each startup stage takes when
// PLAYNUX_STARTUP_TIMING is set. It only observes: no stage waits on it and the
// startup order does not change. Each line shows the time since the previous
// mark and since this package initialized.
var startupTimer = struct {
	enabled bool
	start   time.Time
	last    time.Time
}{
	enabled: os.Getenv("PLAYNUX_STARTUP_TIMING") != "",
	start:   time.Now(),
	last:    time.Now(),
}

func markStartup(stage string) {
	if !startupTimer.enabled {
		return
	}
	now := time.Now()
	log.Printf("startup: %-22s %8.1fms  total %8.1fms",
		stage,
		float64(now.Sub(startupTimer.last))/float64(time.Millisecond),
		float64(now.Sub(startupTimer.start))/float64(time.Millisecond),
	)
	startupTimer.last = now
}
