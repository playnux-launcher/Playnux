package emulation

import (
	"context"
	"os/exec"
	"time"
)

// Detector can be replaced in tests to avoid depending on the host.
type EmulatorDetector struct {
	LookPath      func(string) (string, error)
	FlatpakInfo   func(string) bool
	checkFlatpaks bool
}

func defaultDetector() EmulatorDetector {
	return EmulatorDetector{
		LookPath: exec.LookPath,
		FlatpakInfo: func(id string) bool {
			ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
			defer cancel()
			return exec.CommandContext(ctx, "flatpak", "info", id).Run() == nil
		},
		checkFlatpaks: true,
	}
}

// Detect returns available emulators indexed by logical ID.
func (d EmulatorDetector) Detect() map[string]Emulator {
	available := make(map[string]Emulator)
	for _, def := range emulatorDefs {
		emulator := def.Emulator
		for _, binary := range def.Binaries {
			if path, err := d.LookPath(binary); err == nil && path != "" {
				emulator.Binary = path
				available[emulator.ID] = emulator
				break
			}
		}
		if emulator.Binary != "" || !d.checkFlatpaks || d.FlatpakInfo == nil {
			continue
		}
		for _, id := range def.FlatpakIDs {
			if d.FlatpakInfo(id) {
				emulator.FlatpakID = id
				available[emulator.ID] = emulator
				break
			}
		}
	}
	return available
}
