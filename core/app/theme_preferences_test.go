package app

import (
	"context"
	"path/filepath"
	"strings"
	"testing"

	"github.com/playnux/core/api/system"
)

// A theme frontend persists a small object through the preferences API. These
// tests pin the contract the runtime depends on: one object per theme, an empty
// answer before the first save, key-level patches and hard limits so a theme
// cannot grow the database.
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
	preferences, err := core.GetPreferences(ctx, "steam-theme")
	if err != nil {
		t.Fatalf("GetPreferences: %v", err)
	}
	if preferences.Theme == nil || len(preferences.Theme.Values) != 0 {
		t.Fatalf("theme preferences = %+v, want empty", preferences.Theme)
	}

	saved := map[string]any{"controller": "playstation", "hints": true, "columns": float64(4)}
	updated, err := core.AddPreferences(ctx, system.PreferencesPatch{
		Theme: &system.ThemePreferencesPatch{ID: ThemePluginPrefix + "steam-theme", Values: saved},
	})
	if err != nil {
		t.Fatalf("AddPreferences: %v", err)
	}
	if updated.Theme == nil || updated.Theme.Values["controller"] != "playstation" || updated.Theme.Values["hints"] != true || updated.Theme.Values["columns"] != float64(4) {
		t.Fatalf("response theme = %+v", updated.Theme)
	}

	values, err := core.GetPreferences(ctx, "steam-theme")
	if err != nil {
		t.Fatalf("GetPreferences after save: %v", err)
	}
	if values.Theme.Values["controller"] != "playstation" || values.Theme.Values["hints"] != true || values.Theme.Values["columns"] != float64(4) {
		t.Fatalf("values = %+v", values.Theme.Values)
	}

	// A patch merges by key and null removes a key.
	if _, err := core.AddPreferences(ctx, system.PreferencesPatch{
		Theme: &system.ThemePreferencesPatch{ID: "steam-theme", Values: map[string]any{"hints": nil, "columns": float64(5)}},
	}); err != nil {
		t.Fatalf("merge patch: %v", err)
	}
	merged, err := core.GetPreferences(ctx, "steam-theme")
	if err != nil {
		t.Fatalf("GetPreferences after merge: %v", err)
	}
	if _, exists := merged.Theme.Values["hints"]; exists || merged.Theme.Values["columns"] != float64(5) || merged.Theme.Values["controller"] != "playstation" {
		t.Fatalf("merged values = %+v", merged.Theme.Values)
	}

	// Preferences are scoped to the theme that wrote them.
	if _, err := core.AddPreferences(ctx, system.PreferencesPatch{
		Theme: &system.ThemePreferencesPatch{ID: "other-theme", Values: map[string]any{"a": 1}},
	}); err == nil {
		t.Fatal("expected an error for a theme that is not installed")
	}
	if _, err := core.AddPreferences(ctx, system.PreferencesPatch{
		Theme: &system.ThemePreferencesPatch{ID: "../etc", Values: map[string]any{"a": 1}},
	}); err == nil {
		t.Fatal("expected an error for an invalid theme id")
	}

	oversized := map[string]any{"blob": strings.Repeat("x", maxThemePreferencesBytes)}
	if _, err := core.AddPreferences(ctx, system.PreferencesPatch{
		Theme: &system.ThemePreferencesPatch{ID: "steam-theme", Values: oversized},
	}); err == nil {
		t.Fatal("expected an error for an oversized value")
	}

	tooMany := map[string]any{}
	for index := 0; index <= maxThemePreferencesKeys; index++ {
		tooMany[string(rune('a'+index%26))+strings.Repeat("k", index/26)] = index
	}
	if _, err := core.AddPreferences(ctx, system.PreferencesPatch{
		Theme: &system.ThemePreferencesPatch{ID: "steam-theme", Values: tooMany},
	}); err == nil {
		t.Fatal("expected an error for too many keys")
	}

	// The stored value is the last successful save.
	values, err = core.GetPreferences(ctx, "steam-theme")
	if err != nil {
		t.Fatalf("GetPreferences: %v", err)
	}
	if values.Theme.Values["controller"] != "playstation" || values.Theme.Values["columns"] != float64(5) {
		t.Fatalf("values = %+v, want the last saved object", values.Theme.Values)
	}
	if _, exists := values.Theme.Values["hints"]; exists {
		t.Fatalf("removed key came back: %+v", values.Theme.Values)
	}
}
