package pluginapi

// GameRef is a small game identity DTO used by internal provider helpers.
type GameRef struct {
	ID           string
	PluginID     string
	GameID       string
	Name         string
	Platforms    []string
	SteamAppID   string
	SteamAppName string
}
