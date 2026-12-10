package pluginapi

import (
	"context"
	"errors"
	"time"
)

// ErrMetadataNotFound indicates that the source found no game for the given name.
// The Core treats the error as missing data, not as a failure.
var ErrMetadataNotFound = errors.New("game not found in metadata provider")

// Metadata is the result of a metadata lookup. Empty or nil fields are ignored,
// so each source returns only what it knows how to fill in.
type Metadata struct {
	// Name is the provider's canonical game title when it confidently matched
	// the queried game. The Core can use it to clean up long ROM filenames.
	Name           string
	Description    string
	ReleaseDate    *time.Time
	Genres         []string
	Tags           []string
	Developers     []string
	Publishers     []string
	CriticScore    *int
	CommunityScore *int
	Features       []string
	Platforms      []string
	TrailerURL     string
	Cover          string
	Background     string
	Logo           string
	Icon           string
}

// MetadataPlugin provides information and/or artwork for games. The fields it
// fills are identified by the Core's fixed catalog (metadata.Fields), so the
// plugin only has to declare the IDs it uses.
type MetadataPlugin interface {
	Plugin
	// Fields lists the metadata catalog IDs the plugin fills in.
	Fields() []string
	// WithSettings returns a copy configured with the values resolved by the
	// Core. The plugin never reads the secret vault directly.
	WithSettings(settings map[string]string) MetadataPlugin
	// Configured reports whether there are enough credentials to query the source.
	Configured() bool
	// Lookup resolves the game metadata by name.
	Lookup(ctx context.Context, name string) (*Metadata, error)
}

// ArtworkPicker is the optional extension used by the visual artwork picker. An
// artwork plugin implements this interface in addition to the main contract.
type ArtworkPicker interface {
	// SearchImages returns artwork options for a field ("cover",
	// "background", "logo", or "icon").
	SearchImages(ctx context.Context, name, field string) ([]ArtworkImage, error)
	// LookupImage returns the best URL for the given field.
	LookupImage(ctx context.Context, name, field string) (string, error)
}

// ArtworkImage is an artwork option returned by an ArtworkPicker.
type ArtworkImage struct {
	URL       string `json:"url"`
	Thumbnail string `json:"thumbnail"`
	Width     int    `json:"width"`
	Height    int    `json:"height"`
}
