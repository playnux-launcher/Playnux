package app

import (
	"testing"

	"github.com/playnux/core/plugins/api"
	"github.com/playnux/core/sources/contracts"
)

// fakeStorePlugin reproduces a store loaded from a .so: the same object arrives
// at the Core through both the providers list and the plugins list.
type fakeStorePlugin struct {
	*fakeStoreProvider
	id         string
	manifestID string
}

func (f *fakeStorePlugin) ID() string { return f.id }

func (f *fakeStorePlugin) Manifest() pluginapi.Manifest {
	id := f.manifestID
	if id == "" {
		id = f.id
	}
	return pluginapi.Manifest{
		APIVersion: pluginapi.SupportedAPIVersion,
		ID:         id,
		Name:       "Steam fake",
		Version:    "1.0.0",
		Kind:       pluginapi.KindStore,
	}
}

func TestNewRegistersStorePluginInBothListsOnce(t *testing.T) {
	plugin := &fakeStorePlugin{fakeStoreProvider: &fakeStoreProvider{}, id: "steam"}

	core, err := New(":memory:", nil, nil, []store.StoreProvider{plugin}, []pluginapi.Plugin{plugin})
	if err != nil {
		t.Fatalf("New: %v", err)
	}
	defer core.Close()

	if got := len(core.plugins.All()); got != 1 {
		t.Fatalf("registered plugins = %d, expected 1", got)
	}
	if _, ok := core.providers["steam"]; !ok {
		t.Fatal("the store did not become available to the launcher")
	}
}

func TestNewRejectsStoreWhoseManifestIDDiffers(t *testing.T) {
	plugin := &fakeStorePlugin{fakeStoreProvider: &fakeStoreProvider{}, id: "steam", manifestID: "other"}

	if _, err := New(":memory:", nil, nil, []store.StoreProvider{plugin}, nil); err == nil {
		t.Fatal("New accepted a store whose manifest uses another id")
	}
}
