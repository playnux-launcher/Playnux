package app

import (
	"context"
	"path/filepath"
	"strings"
	"testing"
)

// A theme frontend persists a small object through the host. These tests pin the
// contract the runtime depends on: one object per theme, an empty answer before
// the first save, and hard limits so a theme cannot grow the database.
func TestThemePreferencesRoundTrip(t *testing.T) {
	pluginDir := filepath.Join(t.TempDir(), "plugins")
	archive := themeArchive(t, testThemeManifest(), map[string]string{"theme.css": ":root{--accent:#66c0f4}"})
	t.Setenv("PLAYNUX_PLUGIN_DIR", pluginDir)
	core := newCatalogApp(t, pluginDir)
	if err := installThemePackage(t, core, archive); err != nil {
		t.Fatalf("install theme: %v", err)
	}
	ctx := context.Background()

	// A theme that never saved anything starts empty instead of failing.
	values, err := core.ThemePreferences(ctx, "steam-theme")
	if err != nil {
		t.Fatalf("ThemePreferences: %v", err)
	}
	if len(values) != 0 {
		t.Fatalf("values = %+v, want empty", values)
	}

	saved := map[string]any{"controller": "playstation", "hints": true, "columns": float64(4)}
	if err := core.SaveThemePreferences(ctx, ThemePluginPrefix+"steam-theme", saved); err != nil {
		t.Fatalf("SaveThemePreferences: %v", err)
	}
	values, err = core.ThemePreferences(ctx, "steam-theme")
	if err != nil {
		t.Fatalf("ThemePreferences after save: %v", err)
	}
	if values["controller"] != "playstation" || values["hints"] != true || values["columns"] != float64(4) {
		t.Fatalf("values = %+v", values)
	}

	// Preferences are scoped to the theme that wrote them.
	if err := core.SaveThemePreferences(ctx, "other-theme", map[string]any{"a": 1}); err == nil {
		t.Fatal("expected an error for a theme that is not installed")
	}
	if err := core.SaveThemePreferences(ctx, "../etc", map[string]any{"a": 1}); err == nil {
		t.Fatal("expected an error for an invalid theme id")
	}

	oversized := map[string]any{"blob": strings.Repeat("x", maxThemePreferencesBytes)}
	if err := core.SaveThemePreferences(ctx, "steam-theme", oversized); err == nil {
		t.Fatal("expected an error for an oversized value")
	}

	tooMany := map[string]any{}
	for index := 0; index <= maxThemePreferencesKeys; index++ {
		tooMany[string(rune('a'+index%26))+strings.Repeat("k", index/26)] = index
	}
	if err := core.SaveThemePreferences(ctx, "steam-theme", tooMany); err == nil {
		t.Fatal("expected an error for too many keys")
	}

	// The stored value is the last successful save.
	values, err = core.ThemePreferences(ctx, "steam-theme")
	if err != nil {
		t.Fatalf("ThemePreferences: %v", err)
	}
	if values["controller"] != "playstation" {
		t.Fatalf("values = %+v, want the last saved object", values)
	}
}
