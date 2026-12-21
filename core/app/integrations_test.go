package app

import (
	"context"
	"testing"

	"github.com/playnux/core/api/system"
	"github.com/playnux/core/metadata"
	"github.com/playnux/core/plugins/api"
)

type fakeMetadataPlugin struct {
	apiKey string
}

func (f *fakeMetadataPlugin) Manifest() pluginapi.Manifest {
	return pluginapi.Manifest{
		APIVersion:   pluginapi.SupportedAPIVersion,
		ID:           "fake-metadata",
		Name:         "Fake metadata",
		Version:      "1.0.0",
		Kind:         pluginapi.KindMetadata,
		Capabilities: []pluginapi.Capability{pluginapi.CapabilityInfo},
		Settings: []pluginapi.SettingField{
			{Key: "api_key", Required: true, Secret: true},
		},
	}
}

func (f *fakeMetadataPlugin) WithSettings(settings map[string]string) pluginapi.Plugin {
	return &fakeMetadataPlugin{apiKey: settings["api_key"]}
}

func (f *fakeMetadataPlugin) Configured() bool { return f.apiKey != "" }

func TestMetadataCredentialsFlowIsPluginDriven(t *testing.T) {
	core, err := newApp(":memory:", nil, nil, nil, []pluginapi.Plugin{&fakeMetadataPlugin{}})
	if err != nil {
		t.Fatal(err)
	}
	defer core.Close()
	ctx := context.Background()

	preferences, err := core.GetPreferences(ctx, "")
	if err != nil {
		t.Fatal(err)
	}
	if sources := preferences.Metadata.Sources; len(sources) != 2 || sources[0] != "store" || sources[1] != "fake-metadata" {
		t.Fatalf("default sources = %v", sources)
	}
	if !preferences.Metadata.Automatic {
		t.Fatal("automatic metadata import should be enabled by default")
	}
	if core.MetadataConfigured() {
		t.Fatal("plugin without credentials appeared configured")
	}

	if _, err := core.AddPreferences(ctx, system.PreferencesPatch{
		Metadata: &system.MetadataPreferencesPatch{
			Sources: preferencePtr([]string{"store", "fake-metadata"}),
			Mode:    preferencePtr(metadata.ModeMissing),
		},
	}); err != nil {
		t.Fatalf("policy with a registered plugin was refused: %v", err)
	}
	if _, err := core.AddPreferences(ctx, system.PreferencesPatch{
		Metadata: &system.MetadataPreferencesPatch{Sources: preferencePtr([]string{"unknown"})},
	}); err == nil {
		t.Fatal("a policy with an unknown source should fail")
	}

	// A patch that changes only Automatic preserves the stored sources.
	preferences, err = core.AddPreferences(ctx, system.PreferencesPatch{
		Metadata: &system.MetadataPreferencesPatch{Automatic: preferencePtr(false)},
	})
	if err != nil {
		t.Fatal(err)
	}
	if preferences.Metadata.Automatic || len(preferences.Metadata.Sources) != 2 || preferences.Metadata.Mode != metadata.ModeMissing {
		t.Fatalf("partial metadata patch = %+v", preferences.Metadata)
	}

	if err := core.SetMetadataCredentials(ctx, "fake-metadata", "", "secret"); err != nil {
		t.Fatal(err)
	}
	if !core.MetadataConfigured() {
		t.Fatal("saved credential did not configure the metadata plugin")
	}

	if err := core.SetMetadataCredentials(ctx, "fake-metadata", "client", ""); err == nil {
		t.Fatal("expected an error for the missing secret key")
	}
	if err := core.SetMetadataCredentials(ctx, "missing", "", "secret"); err == nil {
		t.Fatal("expected an error for a provider that is not registered")
	}

	if err := core.SetMetadataCredentials(ctx, "fake-metadata", "", ""); err != nil {
		t.Fatal(err)
	}
	if core.MetadataConfigured() {
		t.Fatal("removed credential still appeared configured")
	}
}
