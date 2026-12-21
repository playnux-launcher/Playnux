package app

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"strings"

	"github.com/playnux/core/api/system"
	"github.com/playnux/core/artwork"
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

func (api *artworkAPIClient) OptimizedArtwork(path string, pixels int, fitType string) (string, error) {
	return api.core.artwork.OptimizedArtwork(path, pixels, artwork.ArtworkFit(fitType))
}

// DownloadArtwork validates and stores an original image, returning its
// Core-local reference. AddGameData persists that reference in the game.
func (c *App) DownloadArtwork(ctx context.Context, sourceURL string) (string, error) {
	return c.artwork.DownloadArtwork(ctx, sourceURL)
}

// OptimizedArtwork returns the cache-backed URL for a local image path, fitted
// along the requested axis.
func (c *App) OptimizedArtwork(path string, pixels int, fitType string) (string, error) {
	return c.artwork.OptimizedArtwork(path, pixels, artwork.ArtworkFit(fitType))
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
	if err != nil && !errors.Is(err, pluginapi.ErrPickCancelled) && !errors.Is(err, pluginapi.ErrMetadataNotFound) &&
		!errors.Is(err, pluginapi.ErrArtworkRejected) {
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

// ImageSearchHandler presents an image search owned by the System UI and
// returns the selected candidates. Plugins reach it through the search_images
// action instead of receiving a host-specific method.
type ImageSearchHandler = system.ImageSearchHandler

// SetImageSearchHandler connects the Core image search action to the UI.
func (c *App) SetImageSearchHandler(handler ImageSearchHandler) {
	c.imageSearchMu.Lock()
	c.imageSearchHandler = handler
	c.imageSearchMu.Unlock()
}

func (c *App) searchImages(ctx context.Context, query string, transparent bool) ([]artwork.WebImage, error) {
	c.imageSearchMu.RLock()
	handler := c.imageSearchHandler
	c.imageSearchMu.RUnlock()
	if handler == nil {
		return nil, fmt.Errorf("the Playnux image search UI is unavailable")
	}
	return handler(ctx, query, transparent)
}
