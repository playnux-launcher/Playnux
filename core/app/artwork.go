package app

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"strings"

	"github.com/playnux/core/api/system"
	"github.com/playnux/core/plugins/api"
)

const maxPickOptions = 300

type PickOneHandler = system.PickOneHandler

type artworkAPIClient struct {
	core *App
}

func (api *artworkAPIClient) DownloadArtwork(ctx context.Context, sourceURL string) (string, error) {
	return api.core.artwork.DownloadArtwork(ctx, sourceURL)
}

func (api *artworkAPIClient) PickOne(ctx context.Context, mode pluginapi.PickMode, options []pluginapi.PickOption) (pluginapi.PickOption, error) {
	if mode != pluginapi.PickModeImage && mode != pluginapi.PickModeDetails {
		return pluginapi.PickOption{}, fmt.Errorf("unknown picker mode %q", mode)
	}
	if len(options) == 0 {
		return pluginapi.PickOption{}, pluginapi.ErrMetadataNotFound
	}
	if len(options) > maxPickOptions {
		return pluginapi.PickOption{}, fmt.Errorf("picker has more than %d options", maxPickOptions)
	}
	seen := make(map[string]struct{}, len(options))
	for _, option := range options {
		if strings.TrimSpace(option.ID) == "" {
			return pluginapi.PickOption{}, fmt.Errorf("picker option has no ID")
		}
		if _, exists := seen[option.ID]; exists {
			return pluginapi.PickOption{}, fmt.Errorf("picker option ID %q is duplicated", option.ID)
		}
		seen[option.ID] = struct{}{}
		if len(option.Value) > 0 && !json.Valid(option.Value) {
			return pluginapi.PickOption{}, fmt.Errorf("picker option %q has invalid value", option.ID)
		}
	}

	api.core.pickOneMu.RLock()
	handler := api.core.pickOneHandler
	api.core.pickOneMu.RUnlock()
	if handler == nil {
		return pluginapi.PickOption{}, fmt.Errorf("the Playnux picker UI is unavailable")
	}
	selected, err := handler(ctx, mode, options)
	if err != nil {
		return pluginapi.PickOption{}, err
	}
	for _, option := range options {
		if option.ID == selected.ID {
			return option, nil
		}
	}
	return pluginapi.PickOption{}, fmt.Errorf("picker returned an unknown option")
}

func (c *App) injectArtworkAPI(id, name string, plugin pluginapi.Plugin) {
	consumer, ok := plugin.(pluginapi.ArtworkAPIConsumer)
	if !ok {
		return
	}
	pluginValue(c, id, name, func() struct{} {
		consumer.SetArtworkAPI(&artworkAPIClient{core: c})
		return struct{}{}
	})
}

// SetPickOneHandler connects the Core's generic picker API to the UI.
func (c *App) SetPickOneHandler(handler PickOneHandler) {
	c.pickOneMu.Lock()
	c.pickOneHandler = handler
	c.pickOneMu.Unlock()
}

// PickPluginArtwork starts the selected plugin's generic manual artwork flow.
func (c *App) PickPluginArtwork(ctx context.Context, pluginID, gameID, field, query string) (err error) {
	if strings.TrimSpace(gameID) == "" || !validArtworkField(field) {
		return fmt.Errorf("invalid game artwork request")
	}
	if _, err := c.db.GetGame(ctx, gameID); err != nil {
		return err
	}
	registered, ok := c.plugins.Get(pluginID)
	if !ok {
		return fmt.Errorf("unknown artwork plugin %q", pluginID)
	}
	if !hasCapability(registered.Manifest(), pluginapi.CapabilityArtwork) {
		return fmt.Errorf("plugin %q does not provide artwork", pluginID)
	}
	if !c.configuredPlugin(pluginID) {
		return fmt.Errorf("plugin %q is not configured", pluginID)
	}
	provider, ok := c.artworkActionProvider(pluginID)
	if !ok {
		return fmt.Errorf("plugin %q does not support artwork selection", pluginID)
	}
	if failure, disabled := c.pluginDisabled(pluginID); disabled {
		return fmt.Errorf("plugin %q is disabled: %s", pluginID, failure.Message)
	}
	defer func() {
		if recovered := recover(); recovered != nil {
			err = fmt.Errorf("plugin panic: %v", recovered)
			c.disablePlugin(pluginID, registered.Manifest().Name, err)
		}
	}()
	err = provider.PickArtwork(ctx, gameID, field, query)
	if err != nil && !errors.Is(err, pluginapi.ErrPickCancelled) && !errors.Is(err, pluginapi.ErrMetadataNotFound) {
		c.disablePlugin(pluginID, registered.Manifest().Name, err)
	}
	return err
}

func (c *App) artworkActionProvider(id string) (pluginapi.ArtworkActionProvider, bool) {
	c.metadataMu.Lock()
	defer c.metadataMu.Unlock()
	provider, ok := c.artworkActions[id]
	return provider, ok
}

func validArtworkField(field string) bool {
	switch field {
	case "cover_image", "background_image", "logo_image", "icon":
		return true
	default:
		return false
	}
}

func hasCapability(manifest pluginapi.Manifest, want pluginapi.Capability) bool {
	for _, capability := range manifest.Capabilities {
		if capability == want {
			return true
		}
	}
	return false
}

// ServeArtwork exposes the local image cache validated by the Core.
func (c *App) ServeArtwork(next http.Handler) http.Handler {
	return c.artwork.ServeArtwork(next)
}

// ImportGameArtwork downloads a selected image through the Core and stores its
// local path in the game's artwork field.
func (c *App) ImportGameArtwork(ctx context.Context, gameID, field, sourceURL string) error {
	if strings.TrimSpace(gameID) == "" || !validArtworkField(field) {
		return fmt.Errorf("invalid game artwork request")
	}
	if _, err := c.db.GetGame(ctx, gameID); err != nil {
		return err
	}
	path, err := c.artwork.DownloadArtwork(ctx, sourceURL)
	if err != nil {
		return err
	}
	return c.db.SetGameArtwork(ctx, gameID, field, path)
}

// SaveGameArtwork writes an image uploaded by the UI into the Core cache.
func (c *App) SaveGameArtwork(ctx context.Context, id, field, encoded string) error {
	if strings.TrimSpace(id) == "" || !validArtworkField(field) {
		return fmt.Errorf("invalid game artwork request")
	}
	if len(encoded) > base64.StdEncoding.EncodedLen(3<<20) {
		return fmt.Errorf("the image must be at most 3 MB")
	}
	data, err := base64.StdEncoding.DecodeString(encoded)
	if err != nil || len(data) > 3<<20 {
		return fmt.Errorf("invalid image or larger than 3 MB")
	}
	if _, err := c.db.GetGame(ctx, id); err != nil {
		return err
	}
	path, err := c.artwork.StoreArtwork(data, "manual")
	if err != nil {
		return err
	}
	c.downloadMu.Lock()
	defer c.downloadMu.Unlock()
	return c.db.SetGameArtwork(ctx, id, field, path)
}
