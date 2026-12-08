package pluginhost

import (
	"errors"
	"testing"

	"github.com/playnux/core/pluginapi"
)

type fakePlugin struct {
	manifest pluginapi.Manifest
}

func (p fakePlugin) Manifest() pluginapi.Manifest { return p.manifest }

func manifest(id string, kind pluginapi.Kind, capabilities ...pluginapi.Capability) pluginapi.Manifest {
	return pluginapi.Manifest{
		APIVersion:   pluginapi.SupportedAPIVersion,
		ID:           id,
		Name:         id,
		Version:      "1.0.0",
		Kind:         kind,
		Capabilities: capabilities,
	}
}

func TestRegistryRegistersAndFiltersPlugins(t *testing.T) {
	registry := NewRegistry()
	protondb := fakePlugin{manifest: manifest("meta-protondb", pluginapi.KindCompatibility, pluginapi.CapabilityCompatibility)}
	igdb := fakePlugin{manifest: manifest("meta-igdb", pluginapi.KindMetadata, pluginapi.CapabilityInfo)}
	steam := fakePlugin{manifest: manifest("store-steam", pluginapi.KindStore, pluginapi.CapabilityLibrary)}
	for _, plugin := range []fakePlugin{protondb, igdb, steam} {
		if err := registry.Register(plugin); err != nil {
			t.Fatal(err)
		}
	}

	if _, ok := registry.Get("meta-igdb"); !ok {
		t.Fatal("registered plugin was not found")
	}
	if _, ok := registry.Get("meta-unknown"); ok {
		t.Fatal("a nonexistent plugin was found")
	}
	if got := len(registry.All()); got != 3 {
		t.Fatalf("All() = %d plugins, expected 3", got)
	}
	if got := registry.ByKind(pluginapi.KindMetadata); len(got) != 1 || got[0].Manifest().ID != "meta-igdb" {
		t.Fatalf("ByKind(metadata) = %v", got)
	}
	if got := registry.WithCapability(pluginapi.CapabilityLibrary); len(got) != 1 || got[0].Manifest().ID != "store-steam" {
		t.Fatalf("WithCapability(library) = %v", got)
	}
	if got := registry.Manifests(); len(got) != 3 || got[0].ID != "meta-protondb" || got[2].ID != "store-steam" {
		t.Fatalf("Manifests() lost the registration order: %v", got)
	}
}

func TestRegistryRejectsInvalidAndDuplicatePlugins(t *testing.T) {
	registry := NewRegistry()
	if err := registry.Register(nil); !errors.Is(err, ErrNilPlugin) {
		t.Fatalf("registering nil = %v", err)
	}
	if err := registry.Register(fakePlugin{manifest: manifest("Invalid Plugin", pluginapi.KindStore)}); !errors.Is(err, pluginapi.ErrInvalidManifest) {
		t.Fatalf("invalid manifest = %v", err)
	}
	plugin := fakePlugin{manifest: manifest("store-steam", pluginapi.KindStore, pluginapi.CapabilityLibrary)}
	if err := registry.Register(plugin); err != nil {
		t.Fatal(err)
	}
	if err := registry.Register(plugin); !errors.Is(err, ErrDuplicatePlugin) {
		t.Fatalf("registering duplicate = %v", err)
	}
	if got := len(registry.All()); got != 1 {
		t.Fatalf("All() = %d plugins, expected 1", got)
	}
}
