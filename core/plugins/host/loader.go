package host

import (
	"os"
	"path/filepath"
	"strings"

	"github.com/playnux/core/plugins/api"
	"github.com/playnux/core/sources/contracts"
)

// LoadedPlugin is an external plugin opened by Playnux. Provider is only set
// when the plugin implements the store contract.
type LoadedPlugin struct {
	Path     string
	Plugin   pluginapi.Plugin
	Provider store.StoreProvider
}

// LoadFailure describes a file that could not be loaded. The application keeps
// starting with the plugins that worked.
type LoadFailure struct {
	Path     string
	PluginID string
	Name     string
	Err      error
}

// DefaultDir returns where Playnux looks for downloaded plugins.
// PLAYNUX_PLUGIN_DIR points to another folder during development or tests.
func DefaultDir() (string, error) {
	if dir := strings.TrimSpace(os.Getenv("PLAYNUX_PLUGIN_DIR")); dir != "" {
		return dir, nil
	}
	if data := strings.TrimSpace(os.Getenv("XDG_DATA_HOME")); data != "" {
		return filepath.Join(data, "playnux", "plugins"), nil
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(home, ".local", "share", "playnux", "plugins"), nil
}
