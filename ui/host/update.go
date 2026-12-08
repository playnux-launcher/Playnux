package host

import (
	"fmt"
	"os"
	"os/exec"

	"github.com/playnux/ui/internal/release"
)

func (h *Host) GetVersion() string { return release.Version() }

func (h *Host) CheckForUpdates() (release.Update, error) { return release.Check(h.appContext()) }

func (h *Host) InstallUpdate(version string) error {
	binary, err := release.Install(h.appContext(), version)
	if err != nil {
		return err
	}
	h.mu.Lock()
	h.updateBinary = binary
	h.mu.Unlock()
	return nil
}

func (h *Host) RestartAfterUpdate() error {
	h.mu.Lock()
	if h.updateBinary == "" || h.app == nil {
		h.mu.Unlock()
		return fmt.Errorf("there is no installed update to restart into")
	}
	h.restartBinary = h.updateBinary
	app := h.app
	h.mu.Unlock()
	app.Quit()
	return nil
}

// Restart relaunches Playnux with the same binary after the app shuts down.
// Plugin installs only load on the next launch, so the settings screen offers
// this instead of asking the user to quit and reopen by hand.
func (h *Host) Restart() error {
	binary, err := os.Executable()
	if err != nil {
		return fmt.Errorf("locate the Playnux binary: %w", err)
	}
	h.mu.Lock()
	if h.app == nil {
		h.mu.Unlock()
		return fmt.Errorf("Playnux is not ready to restart")
	}
	h.restartBinary = binary
	app := h.app
	h.mu.Unlock()
	app.Quit()
	return nil
}

// RelaunchAfterShutdown runs only after the app has released the old library.
func RelaunchAfterShutdown(h *Host) error {
	h.mu.RLock()
	binary := h.restartBinary
	h.mu.RUnlock()
	if binary == "" {
		return nil
	}
	cmd := exec.Command(binary)
	if err := cmd.Start(); err != nil {
		return err
	}
	return cmd.Process.Release()
}
