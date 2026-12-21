package pluginapi

import (
	"context"
	"encoding/json"
	"errors"
)

// PickMode controls how candidate options are presented by Playnux.
type PickMode string

const (
	PickModeImage   PickMode = "img"
	PickModeDetails PickMode = "details"
)

// PickOption is one item in a generic Core-owned selection UI. Value is opaque
// to the Core and returned unchanged for the selected item.
type PickOption struct {
	ID           string          `json:"id"`
	Title        string          `json:"title"`
	Subtitle     string          `json:"subtitle,omitempty"`
	ThumbnailURL string          `json:"thumbnailUrl,omitempty"`
	Value        json.RawMessage `json:"value,omitempty"`
}

// ArtworkAPI gives plugins shared artwork download, optimization, and selection
// behavior. DownloadArtwork validates, downloads, and stores an original image,
// returning its Core-local path. OptimizedArtwork returns the cache-backed URL
// for a local path and display size. PickOne presents candidates in the
// requested UI mode and returns the chosen candidate; cancellation returns
// ErrPickCancelled.
type ArtworkAPI interface {
	DownloadArtwork(ctx context.Context, sourceURL string) (string, error)
	OptimizedArtwork(path string, pixels int, fitType string) (string, error)
	PickOne(ctx context.Context, mode PickMode, options []PickOption) (PickOption, error)
}

// ArtworkAPIConsumer receives the Core-owned artwork API after plugin settings
// have been applied.
type ArtworkAPIConsumer interface {
	SetArtworkAPI(api ArtworkAPI)
}

// ArtworkActionProvider starts a plugin's manual artwork search. The plugin
// may call ArtworkAPI.PickOne, then DownloadArtwork and AddGameData for the
// selected result.
type ArtworkActionProvider interface {
	PickArtwork(ctx context.Context, gameID, field, query string) error
}

// ErrPickCancelled is returned when the user closes a generic selection UI.
var ErrPickCancelled = errPickCancelled{}

type errPickCancelled struct{}

func (errPickCancelled) Error() string { return "selection cancelled" }

// ErrArtworkRejected means that a candidate image could not be accepted by
// the Core (for example, it is unreadable, malformed, or exceeds the size
// limit). This is a per-candidate result, not evidence that the plugin failed.
var ErrArtworkRejected = errors.New("artwork candidate rejected")
