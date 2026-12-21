package plugins

import (
	"context"
	"fmt"

	"github.com/playnux/core/plugins/api"
)

type RuntimeRegistry interface{ All() []pluginapi.Plugin }

type RuntimeState struct {
	Configured     map[string]bool
	Refreshers     map[string]pluginapi.GameDataRefresher
	ArtworkActions map[string]pluginapi.ArtworkActionProvider
}

// RuntimeCallbacks keep app-owned policies at the composition boundary while
// this service owns the plugin initialization sequence and capability snapshot.
type RuntimeCallbacks struct {
	Disabled       func(string) bool
	LoadSettings   func(context.Context, pluginapi.Manifest) (map[string]string, error)
	WithSettings   func(id, name string, plugin pluginapi.ConfigurablePlugin, settings map[string]string) pluginapi.Plugin
	IsConfigured   func(id, name string, plugin pluginapi.ConfigurablePlugin) bool
	InjectGameData func(id, name string, plugin pluginapi.Plugin)
	InjectArtwork  func(id, name string, plugin pluginapi.Plugin)
	// OnLoadError, when set, disables only the plugin that failed to load
	// instead of aborting the whole load. When nil, Load returns the error.
	OnLoadError func(id, name string, err error)
}

type Runtime struct {
	Registry  RuntimeRegistry
	Callbacks RuntimeCallbacks
}

// Load applies saved settings, initializes each active plugin, injects the
// Core APIs and returns the capability instances the App will publish atomically.
func (r Runtime) Load(ctx context.Context) (RuntimeState, error) {
	state := RuntimeState{
		Configured:     make(map[string]bool),
		Refreshers:     make(map[string]pluginapi.GameDataRefresher),
		ArtworkActions: make(map[string]pluginapi.ArtworkActionProvider),
	}
	if r.Registry == nil {
		return state, fmt.Errorf("plugin registry is not configured")
	}
	for _, registered := range r.Registry.All() {
		manifest := registered.Manifest()
		if r.Callbacks.Disabled(manifest.ID) {
			state.Configured[manifest.ID] = false
			continue
		}
		settings, err := r.Callbacks.LoadSettings(ctx, manifest)
		if err != nil {
			if r.Callbacks.OnLoadError != nil {
				r.Callbacks.OnLoadError(manifest.ID, manifest.Name, err)
				state.Configured[manifest.ID] = false
				continue
			}
			return RuntimeState{}, err
		}
		configuredPlugin := pluginapi.Plugin(registered)
		if configurable, ok := registered.(pluginapi.ConfigurablePlugin); ok {
			configuredPlugin = r.Callbacks.WithSettings(manifest.ID, manifest.Name, configurable, settings)
			if configuredPlugin == nil {
				state.Configured[manifest.ID] = false
				continue
			}
			if active, ok := configuredPlugin.(pluginapi.ConfigurablePlugin); ok {
				state.Configured[manifest.ID] = r.Callbacks.IsConfigured(manifest.ID, manifest.Name, active)
			}
		} else {
			state.Configured[manifest.ID] = true
		}
		if r.Callbacks.InjectGameData != nil {
			r.Callbacks.InjectGameData(manifest.ID, manifest.Name, configuredPlugin)
		}
		if r.Callbacks.InjectArtwork != nil {
			r.Callbacks.InjectArtwork(manifest.ID, manifest.Name, configuredPlugin)
		}
		if refresher, ok := configuredPlugin.(pluginapi.GameDataRefresher); ok && state.Configured[manifest.ID] && !r.Callbacks.Disabled(manifest.ID) {
			state.Refreshers[manifest.ID] = refresher
		}
		if action, ok := configuredPlugin.(pluginapi.ArtworkActionProvider); ok && state.Configured[manifest.ID] {
			state.ArtworkActions[manifest.ID] = action
		}
	}
	return state, nil
}
