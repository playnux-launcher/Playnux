package pluginapi

import (
	"context"
	"encoding/json"
)

// UIOption is a safe, serializable choice used by search/picker actions.
// Search actions normally return a JSON array of UIOption values.
type UIOption struct {
	ID        string `json:"id"`
	Title     string `json:"title"`
	Thumbnail string `json:"thumbnail,omitempty"`
	Value     any    `json:"value,omitempty"`
}

// ActionHandler runs actions declared in the plugin manifest through the
// Core's single `run` dispatcher. actionID is fully qualified as
// "<pluginID>.<action>". args and the result are JSON values; return a JSON
// array of UIOption for search/picker actions and an object (or array) for
// other actions. The Core validates that the action is declared and belongs to
// the plugin named by the prefix.
type ActionHandler interface {
	RunAction(ctx context.Context, actionID string, args json.RawMessage) (json.RawMessage, error)
}
