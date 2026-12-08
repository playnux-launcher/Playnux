package app

import (
	"context"
	"testing"

	"github.com/playnux/core/metadata"
	"github.com/playnux/core/pluginapi"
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
			{Key: "api_key", Label: "API key", Type: pluginapi.SettingPassword, Required: true, Secret: true},
		},
	}
}

func (f *fakeMetadataPlugin) Fields() []string { return []string{"description"} }

func (f *fakeMetadataPlugin) WithSettings(settings map[string]string) pluginapi.MetadataPlugin {
	return &fakeMetadataPlugin{apiKey: settings["api_key"]}
}

func (f *fakeMetadataPlugin) Configured() bool { return f.apiKey != "" }

func (f *fakeMetadataPlugin) Lookup(context.Context, string) (*pluginapi.Metadata, error) {
	return nil, pluginapi.ErrMetadataNotFound
}

func TestMetadataCredentialsFlowIsPluginDriven(t *testing.T) {
	core, err := newApp(":memory:", nil, nil, nil, []pluginapi.Plugin{&fakeMetadataPlugin{}})
	if err != nil {
		t.Fatal(err)
	}
	defer core.Close()
	ctx := context.Background()

	settings, err := core.MetadataSettings(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if sources := settings.Policy.Sources; len(sources) != 2 || sources[0] != "store" || sources[1] != "fake-metadata" {
		t.Fatalf("default sources = %v", sources)
	}
	if settings.SavedKeys["fake-metadata"] || settings.IGDB || settings.SteamGridDB {
		t.Fatalf("plugin without credentials appeared configured: %+v", settings)
	}

	if err := core.SaveMetadataPolicy(ctx, MetadataPolicy{Sources: []string{"store", "fake-metadata"}, Mode: metadata.ModeMissing}); err != nil {
		t.Fatalf("policy with a registered plugin was refused: %v", err)
	}
	if err := core.SaveMetadataPolicy(ctx, MetadataPolicy{Sources: []string{"unknown"}, Mode: metadata.ModeMissing}); err == nil {
		t.Fatal("a policy with an unknown source should fail")
	}

	if err := core.SetMetadataCredentials(ctx, "fake-metadata", "", "secret"); err != nil {
		t.Fatal(err)
	}
	settings, err = core.MetadataSettings(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if !settings.SavedKeys["fake-metadata"] || !settings.IGDB {
		t.Fatalf("saved credential did not show up in the settings: %+v", settings)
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
	settings, err = core.MetadataSettings(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if settings.SavedKeys["fake-metadata"] || settings.IGDB {
		t.Fatalf("removed credential still appeared configured: %+v", settings)
	}
}
