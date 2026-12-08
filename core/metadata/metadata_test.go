package metadata

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/playnux/core/models"
	"github.com/playnux/core/pluginapi"
)

type fakePlugin struct {
	id     string
	fields []string
	meta   *pluginapi.Metadata
	err    error
}

func (f *fakePlugin) Manifest() pluginapi.Manifest {
	return pluginapi.Manifest{APIVersion: pluginapi.SupportedAPIVersion, ID: f.id, Name: f.id, Version: "1.0.0", Kind: pluginapi.KindMetadata}
}

func (f *fakePlugin) Fields() []string { return f.fields }

func (f *fakePlugin) WithSettings(map[string]string) pluginapi.MetadataPlugin { return f }

func (f *fakePlugin) Configured() bool { return true }

func (f *fakePlugin) Lookup(context.Context, string) (*pluginapi.Metadata, error) {
	return f.meta, f.err
}

func TestServiceAppliesPartialMetadata(t *testing.T) {
	release := time.Date(2020, 9, 17, 0, 0, 0, 0, time.UTC)
	score := 92
	service := &Service{Plugins: []pluginapi.MetadataPlugin{
		&fakePlugin{id: "info", fields: []string{"description", "release_date", "genres", "critic_score", "trailer"}, meta: &pluginapi.Metadata{
			Description: "Synopsis",
			ReleaseDate: &release,
			Genres:      []string{"RPG"},
			CriticScore: &score,
			TrailerURL:  "https://youtube/watch",
		}},
		&fakePlugin{id: "art", fields: []string{"cover"}, err: errors.New("no artwork")},
	}}

	game := &models.Game{Name: "Hades"}
	if err := service.Enrich(context.Background(), game); err != nil {
		t.Fatalf("partial error should not fail: %v", err)
	}
	if game.Description != "Synopsis" || game.ReleaseYear != 2020 || game.TrailerURL == "" {
		t.Fatalf("game = %+v", game)
	}
	if game.CoverImage != "" {
		t.Fatalf("cover should not change: %q", game.CoverImage)
	}
}

func TestServiceRequiresProvider(t *testing.T) {
	service := &Service{}
	if service.Configured() {
		t.Fatal("empty service should not be configured")
	}
	if err := service.Enrich(context.Background(), &models.Game{Name: "X"}); err == nil {
		t.Fatal("expected an error without providers")
	}
}

func TestEnrichFieldsFollowsPolicy(t *testing.T) {
	service := &Service{Plugins: []pluginapi.MetadataPlugin{
		&fakePlugin{id: "info", fields: []string{"description", "genres", "publishers", "cover", "background"}, meta: &pluginapi.Metadata{
			Description: "from provider",
			Genres:      []string{"Action"},
			Publishers:  []string{"Publisher"},
			Cover:       "new cover",
			Background:  "new background",
		}},
	}}
	game := &models.Game{Name: "Example", Description: "existing description", CoverImage: "old cover"}
	err := service.EnrichFields(context.Background(), game, map[string]string{
		"description": "missing", "genres": "missing", "publishers": "off",
		"cover": "replace", "background": "off",
	})
	if err != nil {
		t.Fatal(err)
	}
	if game.Description != "existing description" || len(game.Genres) != 1 ||
		len(game.Publishers) != 0 || game.CoverImage != "new cover" || game.BackgroundImage != "" {
		t.Fatalf("unexpected metadata: %+v", game)
	}
}

func TestPrioritizedSourcesUseFirstAvailableValue(t *testing.T) {
	service := &Service{Plugins: []pluginapi.MetadataPlugin{
		&fakePlugin{id: "igdb", fields: []string{"description", "tags"}, meta: &pluginapi.Metadata{
			Description: "IGDB summary",
			Tags:        []string{"Fantasy"},
		}},
		&fakePlugin{id: "grid", fields: []string{"cover", "icon"}, meta: &pluginapi.Metadata{
			Cover: "community cover",
			Icon:  "community icon",
		}},
	}}
	official := &models.Game{Description: "Official description", CoverImage: "official cover"}

	game := &models.Game{Name: "Game", Description: "Existing description"}
	if err := service.EnrichPrioritized(context.Background(), game, official, service.Sources(), ModeMissing); err != nil {
		t.Fatal(err)
	}
	if game.Description != "Existing description" || game.CoverImage != "official cover" ||
		game.Icon != "community icon" || len(game.Tags) != 1 {
		t.Fatalf("fill mode: %+v", game)
	}

	order := []string{"grid", SourceStore, "igdb"}
	if err := service.EnrichPrioritized(context.Background(), game, official, order, ModeReplace); err != nil {
		t.Fatal(err)
	}
	if game.CoverImage != "community cover" || game.Description != "Official description" || game.Icon != "community icon" {
		t.Fatalf("replace mode: %+v", game)
	}
}

func TestConfiguredCapabilityFollowsManifests(t *testing.T) {
	service := &Service{Plugins: []pluginapi.MetadataPlugin{
		&capabilityPlugin{fakePlugin: fakePlugin{id: "art", fields: []string{"cover"}}, capabilities: []pluginapi.Capability{pluginapi.CapabilityArtwork}},
	}}
	if service.ConfiguredCapability(pluginapi.CapabilityInfo) {
		t.Fatal("no plugin declared information")
	}
	if !service.ConfiguredCapability(pluginapi.CapabilityArtwork) {
		t.Fatal("expected the artwork capability to be configured")
	}
}

type capabilityPlugin struct {
	fakePlugin
	capabilities []pluginapi.Capability
}

func (p *capabilityPlugin) Manifest() pluginapi.Manifest {
	manifest := p.fakePlugin.Manifest()
	manifest.Capabilities = p.capabilities
	return manifest
}
