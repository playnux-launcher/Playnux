package pluginapi

import "context"

// GameRef is the game as seen by a compatibility plugin. The plugin receives
// only the public library data; credentials stay in the Core.
type GameRef struct {
	ID           string
	PluginID     string
	GameID       string
	Name         string
	Platforms    []string
	SteamAppID   string
	SteamAppName string
}

// CompatibilityPlugin attaches external data to a game's details screen.
//
// The plugin does not build interface: it declares in Manifest.DataFields which
// values it produces (with type and slot) and returns only the values in Lookup.
// The frontend chooses where to render them: in the slot reserved by the theme
// or, when the theme does not know the slot, at the end of the description.
type CompatibilityPlugin interface {
	Plugin
	// WithSettings returns a copy configured with the values resolved by the
	// Core. Plugins that use no credentials return themselves.
	WithSettings(settings map[string]string) CompatibilityPlugin
	// Configured reports whether there are enough credentials to query the source.
	Configured() bool
	// Lookup returns one value per key declared in Manifest.DataFields. Returning
	// nil without an error means the plugin does not apply to this game.
	Lookup(ctx context.Context, game GameRef) (map[string]any, error)
}
