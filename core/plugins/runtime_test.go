package plugins

import (
	"context"
	"errors"
	"testing"

	"github.com/playnux/core/plugins/api"
)

type runtimeTestPlugin struct {
	manifest        pluginapi.Manifest
	configured      bool
	settings        map[string]string
	gameInjected    bool
	artworkInjected bool
}

func (p *runtimeTestPlugin) Manifest() pluginapi.Manifest { return p.manifest }
func (p *runtimeTestPlugin) WithSettings(values map[string]string) pluginapi.Plugin {
	copy := *p
	copy.settings = values
	return &copy
}
func (p *runtimeTestPlugin) Configured() bool                                          { return p.configured }
func (p *runtimeTestPlugin) RefreshGameData(context.Context, string) error             { return nil }
func (p *runtimeTestPlugin) PickArtwork(context.Context, string, string, string) error { return nil }
func (p *runtimeTestPlugin) SetGameDataAPI(pluginapi.GameDataAPI)                      { p.gameInjected = true }
func (p *runtimeTestPlugin) SetArtworkAPI(pluginapi.ArtworkAPI)                        { p.artworkInjected = true }

type runtimeTestRegistry []pluginapi.Plugin

func (r runtimeTestRegistry) All() []pluginapi.Plugin { return r }

func TestRuntimeLoadsSettingsInjectsAPIsAndReturnsCapabilities(t *testing.T) {
	manifest := pluginapi.Manifest{ID: "runtime", Name: "Runtime", Version: "1.0.0", Kind: pluginapi.KindMetadata, APIVersion: pluginapi.SupportedAPIVersion}
	plugin := &runtimeTestPlugin{manifest: manifest, configured: true}
	injectedGame, injectedArtwork := false, false
	runtime := Runtime{
		Registry: runtimeTestRegistry{plugin},
		Callbacks: RuntimeCallbacks{
			Disabled: func(string) bool { return false },
			LoadSettings: func(context.Context, pluginapi.Manifest) (map[string]string, error) {
				return map[string]string{"token": "saved"}, nil
			},
			WithSettings: func(_ string, _ string, configurable pluginapi.ConfigurablePlugin, values map[string]string) pluginapi.Plugin {
				return configurable.WithSettings(values)
			},
			IsConfigured: func(_ string, _ string, configurable pluginapi.ConfigurablePlugin) bool {
				return configurable.Configured()
			},
			InjectGameData: func(_, _ string, active pluginapi.Plugin) {
				active.(pluginapi.GameDataAPIConsumer).SetGameDataAPI(nil)
				injectedGame = true
			},
			InjectArtwork: func(_, _ string, active pluginapi.Plugin) {
				active.(pluginapi.ArtworkAPIConsumer).SetArtworkAPI(nil)
				injectedArtwork = true
			},
		},
	}
	state, err := runtime.Load(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if !state.Configured[manifest.ID] || state.Refreshers[manifest.ID] == nil || state.ArtworkActions[manifest.ID] == nil {
		t.Fatalf("runtime state = %+v", state)
	}
	if !injectedGame || !injectedArtwork {
		t.Fatalf("API injection: game=%t artwork=%t", injectedGame, injectedArtwork)
	}
	configured := state.Refreshers[manifest.ID].(*runtimeTestPlugin)
	if configured.settings["token"] != "saved" {
		t.Fatalf("settings were not applied: %#v", configured.settings)
	}
	_ = injectedGame
	_ = injectedArtwork
}

func TestRuntimeSkipsDisabledPluginAndReturnsLoadError(t *testing.T) {
	manifest := pluginapi.Manifest{ID: "disabled", Name: "Disabled", Version: "1.0.0", Kind: pluginapi.KindStore, APIVersion: pluginapi.SupportedAPIVersion}
	plugin := &runtimeTestPlugin{manifest: manifest, configured: true}
	runtime := Runtime{Registry: runtimeTestRegistry{plugin}, Callbacks: RuntimeCallbacks{
		Disabled: func(string) bool { return true },
		LoadSettings: func(context.Context, pluginapi.Manifest) (map[string]string, error) {
			return nil, errors.New("must not be called")
		},
	}}
	state, err := runtime.Load(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if state.Configured[manifest.ID] || len(state.Refreshers) != 0 || len(state.ArtworkActions) != 0 {
		t.Fatalf("disabled plugin was initialized: %+v", state)
	}

	runtime.Callbacks.Disabled = func(string) bool { return false }
	wantErr := errors.New("settings unavailable")
	runtime.Callbacks.LoadSettings = func(context.Context, pluginapi.Manifest) (map[string]string, error) { return nil, wantErr }
	if _, err := runtime.Load(context.Background()); !errors.Is(err, wantErr) {
		t.Fatalf("load error = %v, want %v", err, wantErr)
	}
}

func TestRuntimeLoadErrorDisablesOnlyFailingPlugin(t *testing.T) {
	broken := pluginapi.Manifest{ID: "broken", Name: "Broken", Version: "1.0.0", Kind: pluginapi.KindStore, APIVersion: pluginapi.SupportedAPIVersion}
	healthy := pluginapi.Manifest{ID: "healthy", Name: "Healthy", Version: "1.0.0", Kind: pluginapi.KindMetadata, APIVersion: pluginapi.SupportedAPIVersion}
	registry := runtimeTestRegistry{
		&runtimeTestPlugin{manifest: broken, configured: true},
		&runtimeTestPlugin{manifest: healthy, configured: true},
	}
	var failed []string
	runtime := Runtime{
		Registry: registry,
		Callbacks: RuntimeCallbacks{
			Disabled: func(string) bool { return false },
			LoadSettings: func(_ context.Context, manifest pluginapi.Manifest) (map[string]string, error) {
				if manifest.ID == broken.ID {
					return nil, errors.New("settings unavailable")
				}
				return map[string]string{}, nil
			},
			WithSettings: func(_ string, _ string, configurable pluginapi.ConfigurablePlugin, values map[string]string) pluginapi.Plugin {
				return configurable.WithSettings(values)
			},
			IsConfigured: func(_ string, _ string, configurable pluginapi.ConfigurablePlugin) bool {
				return configurable.Configured()
			},
			OnLoadError: func(id, _ string, _ error) { failed = append(failed, id) },
		},
	}
	state, err := runtime.Load(context.Background())
	if err != nil {
		t.Fatalf("Load returned error with OnLoadError set: %v", err)
	}
	if len(failed) != 1 || failed[0] != broken.ID {
		t.Fatalf("failed plugins = %v", failed)
	}
	if state.Configured[broken.ID] || !state.Configured[healthy.ID] {
		t.Fatalf("configured = %+v", state.Configured)
	}
}
