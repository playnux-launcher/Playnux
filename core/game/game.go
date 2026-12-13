package game

import "time"

// Game represents a game entity in Playnux, mirroring every rich field from
// Playnite (Game.cs and the GameField enum) adapted for Go and SQLite.
type Game struct {
	ID          string `json:"id"`           // UUID
	GameID      string `json:"game_id"`      // Unique ID in the store (e.g. AppID on Steam, slug on GOG)
	PluginID    string `json:"plugin_id"`    // ID of the store plugin/provider
	Source      string `json:"source"`       // Steam, GOG, Epic, Ubisoft, EA, etc.
	Name        string `json:"name"`         // Official game name
	SortingName string `json:"sorting_name"` // Name used for alphabetical sorting

	// Images and Media
	Icon            string `json:"icon"`             // URL or local path to the icon
	CoverImage      string `json:"cover_image"`      // URL or path to the vertical cover (WebP)
	BackgroundImage string `json:"background_image"` // URL or path to the horizontal background
	LogoImage       string `json:"logo_image"`       // Transparent logo (SteamGridDB)
	TrailerURL      string `json:"trailer_url"`      // URL to the official trailer (YouTube)

	// Installation and Execution State
	IsInstalled      bool     `json:"is_installed"`      // true when on disk, false when only in the digital account
	InstallDirectory string   `json:"install_directory"` // Path on disk (when installed)
	WorkingDirectory string   `json:"working_directory"` // Directory used when launching the executable
	InstallSize      uint64   `json:"install_size"`      // Size in bytes
	Executable       string   `json:"executable"`        // Local binary/command (Linux, Flatpak, and emulators)
	Arguments        []string `json:"arguments"`         // Arguments used together with Executable

	// Gameplay Statistics
	Playtime     uint64     `json:"playtime"`      // Time played in seconds
	PlayCount    int        `json:"play_count"`    // Number of times launched
	LastActivity *time.Time `json:"last_activity"` // Last time it was played

	// Rich Metadata
	Description string     `json:"description"`  // Full description (HTML or Markdown)
	ReleaseDate *time.Time `json:"release_date"` // Official release date
	ReleaseYear int        `json:"release_year"` // Release year
	Version     string     `json:"version"`      // Game version

	// Ratings
	UserScore      *int `json:"user_score"`      // User rating (0 to 100)
	CriticScore    *int `json:"critic_score"`    // Critic rating (Metacritic/OpenCritic)
	CommunityScore *int `json:"community_score"` // Store community rating

	// Organization Flags
	Hidden       bool `json:"hidden"`         // Hide from the default view
	Favorite     bool `json:"favorite"`       // Marked as favorite
	IsCustomGame bool `json:"is_custom_game"` // Game added manually

	// N:N Relationships (stored as JSON or join tables)
	Genres     []string `json:"genres"`     // Action, RPG, Adventure, etc.
	Developers []string `json:"developers"` // Development companies
	Publishers []string `json:"publishers"` // Publishers
	Tags       []string `json:"tags"`       // Community tags
	Categories []string `json:"categories"` // User categories
	Features   []string `json:"features"`   // Single-player, Co-op, Controller support, etc.
	Platforms  []string `json:"platforms"`  // PC (Linux), PC (Windows), etc.

	// Database Timestamps
	Added    time.Time `json:"added"`    // Date it entered the library
	Modified time.Time `json:"modified"` // Last metadata change

	// Variants lists the other copies of the same game when the unify titles
	// option is enabled. It is not persisted: the Core builds it when listing.
	Variants []GameVariant `json:"variants,omitempty"`
}

// GameVariant describes a copy of the game in another store/source. The UI uses
// the IDs to choose which origin the featured images come from.
type GameVariant struct {
	ID              string `json:"id"`
	Name            string `json:"name"`
	Source          string `json:"source"`
	PluginID        string `json:"plugin_id"`
	Icon            string `json:"icon"`
	CoverImage      string `json:"cover_image"`
	BackgroundImage string `json:"background_image"`
	LogoImage       string `json:"logo_image"`
	TrailerURL      string `json:"trailer_url"`
	IsInstalled     bool   `json:"is_installed"`
}
