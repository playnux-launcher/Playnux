package app

import (
	"context"
	"encoding/json"
	"errors"
	"testing"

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

func TestSaveGameArtworkRejectsInvalidTargetBeforeDecoding(t *testing.T) {
	core := &App{}
	if err := core.SaveGameArtwork(context.Background(), "", "icon", "not-base64"); err == nil {
		t.Fatal("accepted an empty game ID")
	}
	if err := core.SaveGameArtwork(context.Background(), "game-1", "unknown", "not-base64"); err == nil {
		t.Fatal("accepted an unsupported artwork field")
	}
}
