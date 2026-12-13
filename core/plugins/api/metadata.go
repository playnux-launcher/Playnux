package pluginapi

import (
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
