// Package pluginhost keeps the Core's registry of active plugins. It does not
// load third-party code: it receives constructed implementations and ensures
// each one has a valid manifest and a unique id.
package pluginhost

import (
	"errors"
	"fmt"
	"sync"

	"github.com/playnux/core/pluginapi"
)

var (
	// ErrNilPlugin means a nil implementation was registered.
	ErrNilPlugin = errors.New("nil plugin")
	// ErrDuplicatePlugin means the id already belongs to another plugin.
	ErrDuplicatePlugin = errors.New("plugin already registered")
)

// Registry is safe for concurrent use: the UI may list plugins while another
// one is registered during startup.
type Registry struct {
	mu      sync.RWMutex
	plugins map[string]pluginapi.Plugin
	order   []string
}

// NewRegistry creates an empty registry.
func NewRegistry() *Registry {
	return &Registry{plugins: make(map[string]pluginapi.Plugin)}
}

// Register validates the manifest and adds the plugin. Registration order is
// preserved so the UI stays stable between runs.
func (r *Registry) Register(plugin pluginapi.Plugin) error {
	if plugin == nil {
		return ErrNilPlugin
	}
	manifest := plugin.Manifest()
	if err := manifest.Validate(); err != nil {
		return err
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	if _, exists := r.plugins[manifest.ID]; exists {
		return fmt.Errorf("%w: %s", ErrDuplicatePlugin, manifest.ID)
	}
	r.plugins[manifest.ID] = plugin
	r.order = append(r.order, manifest.ID)
	return nil
}

// Get returns the plugin with the given id.
func (r *Registry) Get(id string) (pluginapi.Plugin, bool) {
	r.mu.RLock()
	defer r.mu.RUnlock()
	plugin, ok := r.plugins[id]
	return plugin, ok
}

// All returns every plugin in registration order.
func (r *Registry) All() []pluginapi.Plugin {
	r.mu.RLock()
	defer r.mu.RUnlock()
	plugins := make([]pluginapi.Plugin, 0, len(r.order))
	for _, id := range r.order {
		plugins = append(plugins, r.plugins[id])
	}
	return plugins
}

// ByKind returns the plugins of one category, in registration order.
func (r *Registry) ByKind(kind pluginapi.Kind) []pluginapi.Plugin {
	return r.filter(func(plugin pluginapi.Plugin) bool {
		return plugin.Manifest().Kind == kind
	})
}

// WithCapability returns the plugins that declared a capability.
func (r *Registry) WithCapability(capability pluginapi.Capability) []pluginapi.Plugin {
	return r.filter(func(plugin pluginapi.Plugin) bool {
		for _, declared := range plugin.Manifest().Capabilities {
			if declared == capability {
				return true
			}
		}
		return false
	})
}

// Manifests returns the manifests in registration order, ready for the UI.
func (r *Registry) Manifests() []pluginapi.Manifest {
	r.mu.RLock()
	defer r.mu.RUnlock()
	manifests := make([]pluginapi.Manifest, 0, len(r.order))
	for _, id := range r.order {
		manifests = append(manifests, r.plugins[id].Manifest())
	}
	return manifests
}

func (r *Registry) filter(match func(pluginapi.Plugin) bool) []pluginapi.Plugin {
	r.mu.RLock()
	defer r.mu.RUnlock()
	plugins := make([]pluginapi.Plugin, 0, len(r.order))
	for _, id := range r.order {
		if plugin := r.plugins[id]; match(plugin) {
			plugins = append(plugins, plugin)
		}
	}
	return plugins
}
