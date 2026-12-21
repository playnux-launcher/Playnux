package app

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"testing"

	"github.com/playnux/core/artwork"
	"github.com/playnux/core/plugins/api"
)

func TestPickOneReturnsOnlyAnOriginalOption(t *testing.T) {
	want := pluginapi.PickOption{ID: "game-1", Title: "Game One", Value: json.RawMessage(`{"appID":"1"}`)}
	core := &App{pickOneHandler: func(_ context.Context, mode pluginapi.PickMode, options []pluginapi.PickOption) (pluginapi.PickOption, error) {
		if mode != pluginapi.PickModeDetails || len(options) != 1 {
			t.Fatalf("picker request: mode=%q options=%+v", mode, options)
		}
		selected := options[0]
		selected.Title = "UI must not replace the candidate data"
		return selected, nil
	}}
	selected, err := (&artworkAPIClient{core: core}).PickOne(context.Background(), pluginapi.PickModeDetails, []pluginapi.PickOption{want})
	if err != nil {
		t.Fatal(err)
	}
	if selected.Title != want.Title || string(selected.Value) != string(want.Value) {
		t.Fatalf("returned option differs from the plugin candidate: %+v", selected)
	}
}

func TestPickOneRejectsUnknownSelectionAndPropagatesCancellation(t *testing.T) {
	options := []pluginapi.PickOption{{ID: "image-1", Title: "Image"}}
	core := &App{pickOneHandler: func(context.Context, pluginapi.PickMode, []pluginapi.PickOption) (pluginapi.PickOption, error) {
		return pluginapi.PickOption{ID: "not-in-list"}, nil
	}}
	if _, err := (&artworkAPIClient{core: core}).PickOne(context.Background(), pluginapi.PickModeImage, options); err == nil {
		t.Fatal("accepted an option not provided by the plugin")
	}

	core.pickOneHandler = func(context.Context, pluginapi.PickMode, []pluginapi.PickOption) (pluginapi.PickOption, error) {
		return pluginapi.PickOption{}, pluginapi.ErrPickCancelled
	}
	if _, err := (&artworkAPIClient{core: core}).PickOne(context.Background(), pluginapi.PickModeImage, options); !errors.Is(err, pluginapi.ErrPickCancelled) {
		t.Fatalf("cancellation error = %v", err)
	}
}

func TestDownloadArtworkStoresUploadAndBuildsOptimizedReference(t *testing.T) {
	core := &App{artwork: &artwork.Manager{Dir: t.TempDir()}}
	ctx := context.Background()
	if _, err := core.DownloadArtwork(ctx, "data:image/png;base64,not-base64"); err == nil {
		t.Fatal("accepted invalid base64 image data")
	}
	const pixel = "iVBORw0KGgoAAAANSUhEUgAAAAEAAAABCAQAAAC1HAwCAAAAC0lEQVR42mP8/x8AAusB9Wl2ZQAAAABJRU5ErkJggg=="
	path, err := core.DownloadArtwork(ctx, "data:image/png;base64,"+pixel)
	if err != nil {
		t.Fatalf("DownloadArtwork: %v", err)
	}
	if !strings.HasPrefix(path, "/artwork/manual-") {
		t.Fatalf("stored path = %q", path)
	}
	optimized, err := core.OptimizedArtwork(path, 32, "width")
	if err != nil || !strings.HasPrefix(optimized, "/artwork/optimized/width/32?src=") {
		t.Fatalf("OptimizedArtwork = %q, %v", optimized, err)
	}
	if _, err := core.OptimizedArtwork(path, 32, "contain"); err == nil {
		t.Fatal("accepted an unsupported fit type")
	}
}
