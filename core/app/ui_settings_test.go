package app

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"sync"
	"testing"

	"github.com/playnux/core/api/system"
	"github.com/playnux/core/plugins/api"
)

// installThemeFixture writes a minimal theme package where the Core looks for
// installed themes.
func installThemeFixture(t *testing.T, id, name string) {
	t.Helper()
	installThemeFixtureWithSurface(t, id, name, "")
}

func installThemeFixtureWithSurface(t *testing.T, id, name, surface string) {
	t.Helper()
	themesDir, err := ThemesDir()
	if err != nil {
		t.Fatal(err)
	}
	dir := filepath.Join(themesDir, id)
	if err := os.MkdirAll(dir, 0o700); err != nil {
		t.Fatal(err)
	}
	manifest := fmt.Sprintf(`{"apiVersion":1,"id":%q,"name":%q,"version":"1.0.0","kind":"theme","style":"theme.css","surface":%q}`, id, name, surface)
	if err := os.WriteFile(filepath.Join(dir, "plugin.json"), []byte(manifest), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "theme.css"), []byte("body{--accent:#f00}"), 0o600); err != nil {
		t.Fatal(err)
	}
}

func preferencePtr[T any](value T) *T { return &value }

func TestPreferencesRoundTripAndPartialUpdate(t *testing.T) {
	t.Setenv("XDG_DATA_HOME", t.TempDir())
	core, err := NewWithProviders(":memory:", nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer core.Close()
	ctx := context.Background()

	defaults, err := core.GetPreferences(ctx, "")
	if err != nil {
		t.Fatal(err)
	}
	if defaults.Appearance.Theme != ThemePlayniteDark || !defaults.Appearance.Transitions || !defaults.Appearance.GPUAcceleration {
		t.Fatalf("unexpected defaults: %+v", defaults)
	}
	if defaults.Theme != nil {
		t.Fatalf("theme preferences should be omitted without a theme id: %+v", defaults.Theme)
	}
	if defaults.General.Language != "" || defaults.Onboarding.Completed {
		t.Fatalf("unexpected initial general/onboarding: %+v", defaults)
	}

	updated, err := core.AddPreferences(ctx, system.PreferencesPatch{
		General: &system.GeneralPreferencesPatch{Language: preferencePtr("pt-BR")},
		Appearance: &system.AppearancePreferencesPatch{
			Theme:           preferencePtr(ThemePlayniteDark),
			ViewMode:        preferencePtr("grid"),
			FontScale:       preferencePtr(137),
			GPUAcceleration: preferencePtr(false),
			Transitions:     preferencePtr(false),
		},
		Library:    &system.LibraryPreferencesPatch{Unify: preferencePtr(true), Priority: preferencePtr([]string{"steam", "gog"})},
		Metadata:   &system.MetadataPreferencesPatch{Automatic: preferencePtr(false), Sources: preferencePtr([]string{"store"}), Mode: preferencePtr("missing")},
		Onboarding: &system.OnboardingPreferencesPatch{Completed: preferencePtr(true)},
	})
	if err != nil {
		t.Fatal(err)
	}
	if updated.General.Language != "pt-BR" || updated.Appearance.ViewMode != "grid" || updated.Appearance.FontScale != 137 ||
		updated.Appearance.GPUAcceleration || updated.Appearance.Transitions ||
		!updated.Library.Unify || len(updated.Library.Priority) < 2 || updated.Library.Priority[0] != "steam" || updated.Library.Priority[1] != "gog" ||
		updated.Metadata.Automatic || updated.Metadata.Mode != "missing" || !updated.Onboarding.Completed {
		t.Fatalf("updated preferences = %+v", updated)
	}

	partial, err := core.AddPreferences(ctx, system.PreferencesPatch{
		Appearance: &system.AppearancePreferencesPatch{FontScale: preferencePtr(111)},
	})
	if err != nil {
		t.Fatal(err)
	}
	if partial.Appearance.FontScale != 111 || partial.Appearance.ViewMode != "grid" ||
		partial.Appearance.Theme != ThemePlayniteDark || partial.Appearance.GPUAcceleration || partial.Appearance.Transitions {
		t.Fatalf("appearance was not preserved: %+v", partial.Appearance)
	}
	if partial.General.Language != "pt-BR" || !partial.Library.Unify || len(partial.Library.Priority) < 2 ||
		partial.Library.Priority[0] != "steam" || partial.Library.Priority[1] != "gog" ||
		partial.Metadata.Automatic || !partial.Onboarding.Completed {
		t.Fatalf("omitted groups were not preserved: %+v", partial)
	}
}

func TestUISettingsClampsUnknownValues(t *testing.T) {
	got := NormalizeUISettings(UISettings{Theme: "neon", ViewMode: "list", FontScale: 210})
	if got.Theme != ThemePlayniteDark || got.ViewMode != "details" || got.FontScale != 160 {
		t.Fatalf("normalized = %+v", got)
	}
	if err := ValidateTheme("neon"); err == nil {
		t.Fatal("expected an unknown theme error")
	}
}

func TestPreferencesSelectsInstalledTheme(t *testing.T) {
	t.Setenv("XDG_DATA_HOME", t.TempDir())
	core, err := NewWithProviders(":memory:", nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer core.Close()
	ctx := context.Background()
	installThemeFixture(t, "steam", "Steam")

	themes, err := core.Themes(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if len(themes) != 2 || !themes[0].Builtin || themes[1].ID != ThemePluginPrefix+"steam" {
		t.Fatalf("themes = %+v", themes)
	}
	if themes[1].Surface != string(pluginapi.SurfaceApp) {
		t.Fatalf("surface = %q, want app", themes[1].Surface)
	}
	if themes[1].Stylesheet == "" {
		t.Fatal("installed theme has no stylesheet URL")
	}

	selected := themes[1].ID
	if _, err := core.AddPreferences(ctx, system.PreferencesPatch{
		Appearance: &system.AppearancePreferencesPatch{Theme: preferencePtr(selected)},
	}); err != nil {
		t.Fatal(err)
	}
	got, err := core.GetPreferences(ctx, "")
	if err != nil {
		t.Fatal(err)
	}
	if got.Appearance.Theme != selected {
		t.Fatalf("theme = %q, want %q", got.Appearance.Theme, selected)
	}

	themesDir, err := ThemesDir()
	if err != nil {
		t.Fatal(err)
	}
	if err := os.RemoveAll(filepath.Join(themesDir, "steam")); err != nil {
		t.Fatal(err)
	}
	got, err = core.GetPreferences(ctx, "")
	if err != nil {
		t.Fatal(err)
	}
	if got.Appearance.Theme != ThemePlayniteDark {
		t.Fatalf("theme = %q, expected the builtin theme after removal", got.Appearance.Theme)
	}
}

func TestPreferencesValidatesBigPictureTheme(t *testing.T) {
	t.Setenv("XDG_DATA_HOME", t.TempDir())
	core, err := NewWithProviders(":memory:", nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer core.Close()
	ctx := context.Background()
	installThemeFixture(t, "steam", "Steam")
	installThemeFixtureWithSurface(t, "cinema", "Cinema", "big-picture")

	libraryTheme := ThemePluginPrefix + "steam"
	if _, err := core.AddPreferences(ctx, system.PreferencesPatch{
		Appearance: &system.AppearancePreferencesPatch{
			Theme:           preferencePtr(libraryTheme),
			BigPictureTheme: preferencePtr(libraryTheme),
		},
	}); err == nil {
		t.Fatal("a library-only theme must not restyle Big Picture")
	}

	bigPictureTheme := ThemePluginPrefix + "cinema"
	updated, err := core.AddPreferences(ctx, system.PreferencesPatch{
		Appearance: &system.AppearancePreferencesPatch{
			Theme:           preferencePtr(libraryTheme),
			BigPictureTheme: preferencePtr(bigPictureTheme),
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	if updated.Appearance.Theme != libraryTheme || updated.Appearance.BigPictureTheme != bigPictureTheme {
		t.Fatalf("appearance = %+v", updated.Appearance)
	}

	themesDir, err := ThemesDir()
	if err != nil {
		t.Fatal(err)
	}
	if err := os.RemoveAll(filepath.Join(themesDir, "cinema")); err != nil {
		t.Fatal(err)
	}
	got, err := core.GetPreferences(ctx, "")
	if err != nil {
		t.Fatal(err)
	}
	if got.Appearance.BigPictureTheme != "" {
		t.Fatalf("big picture theme = %q, expected it to follow the library after removal", got.Appearance.BigPictureTheme)
	}
	if got.Appearance.Theme != libraryTheme {
		t.Fatalf("library theme = %q, expected it to stay", got.Appearance.Theme)
	}
}

func TestPreferencesValidatesGroupsBeforeWriting(t *testing.T) {
	t.Setenv("XDG_DATA_HOME", t.TempDir())
	core, err := NewWithProviders(":memory:", nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer core.Close()
	ctx := context.Background()

	missing := ThemePluginPrefix + "missing"
	if _, err := core.AddPreferences(ctx, system.PreferencesPatch{
		General:    &system.GeneralPreferencesPatch{Language: preferencePtr("pt-BR")},
		Appearance: &system.AppearancePreferencesPatch{Theme: preferencePtr(missing)},
	}); err == nil {
		t.Fatal("expected a missing theme error")
	}
	got, err := core.GetPreferences(ctx, "")
	if err != nil {
		t.Fatal(err)
	}
	if got.General.Language != "" {
		t.Fatalf("a failed patch changed the language to %q", got.General.Language)
	}
}

func TestPreferencesReadsLegacyFontSizes(t *testing.T) {
	core, err := NewWithProviders(":memory:", nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer core.Close()
	ctx := context.Background()

	for legacy, expected := range map[string]int{"small": 88, "medium": 100, "large": 112} {
		if err := core.db.SetSetting(ctx, settingUIFontSize, legacy); err != nil {
			t.Fatal(err)
		}
		got, err := core.GetPreferences(ctx, "")
		if err != nil || got.Appearance.FontScale != expected {
			t.Fatalf("scale for %s = %d, error = %v", legacy, got.Appearance.FontScale, err)
		}
	}
}

func TestLanguageAndOnboardingPersist(t *testing.T) {
	core, err := NewWithProviders(":memory:", nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer core.Close()
	ctx := context.Background()

	initial, err := core.GetPreferences(ctx, "")
	if err != nil || initial.General.Language != "" || initial.Onboarding.Completed {
		t.Fatalf("initial = %+v, error = %v", initial, err)
	}
	updated, err := core.AddPreferences(ctx, system.PreferencesPatch{
		General:    &system.GeneralPreferencesPatch{Language: preferencePtr("pt-BR")},
		Onboarding: &system.OnboardingPreferencesPatch{Completed: preferencePtr(true)},
	})
	if err != nil {
		t.Fatal(err)
	}
	if updated.General.Language != "pt-BR" || !updated.Onboarding.Completed {
		t.Fatalf("updated = %+v", updated)
	}
	if _, err := core.AddPreferences(ctx, system.PreferencesPatch{
		General: &system.GeneralPreferencesPatch{Language: preferencePtr("unknown")},
	}); err != nil {
		t.Fatal(err)
	}
	cleared, err := core.GetPreferences(ctx, "")
	if err != nil || cleared.General.Language != "" || !cleared.Onboarding.Completed {
		t.Fatalf("cleared = %+v, error = %v", cleared, err)
	}
}

func TestConcurrentPreferencePatchesPreserveDifferentKeys(t *testing.T) {
	t.Setenv("XDG_DATA_HOME", t.TempDir())
	core, err := NewWithProviders(":memory:", nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer core.Close()
	ctx := context.Background()
	start := make(chan struct{})
	var wg sync.WaitGroup
	errs := make(chan error, 8)
	run := func(patch system.PreferencesPatch) {
		defer wg.Done()
		<-start
		if _, err := core.AddPreferences(ctx, patch); err != nil {
			errs <- err
		}
	}
	wg.Add(6)
	go run(system.PreferencesPatch{Appearance: &system.AppearancePreferencesPatch{FontScale: preferencePtr(120)}})
	go run(system.PreferencesPatch{Appearance: &system.AppearancePreferencesPatch{Transitions: preferencePtr(false)}})
	go run(system.PreferencesPatch{Appearance: &system.AppearancePreferencesPatch{ViewMode: preferencePtr("grid")}})
	go run(system.PreferencesPatch{Library: &system.LibraryPreferencesPatch{Unify: preferencePtr(true)}})
	go run(system.PreferencesPatch{Library: &system.LibraryPreferencesPatch{Priority: preferencePtr([]string{"steam", "gog"})}})
	go run(system.PreferencesPatch{Metadata: &system.MetadataPreferencesPatch{Mode: preferencePtr("missing")}})
	close(start)
	wg.Wait()
	close(errs)
	for err := range errs {
		t.Fatal(err)
	}
	preferences, err := core.GetPreferences(ctx, "")
	if err != nil {
		t.Fatal(err)
	}
	if preferences.Appearance.FontScale != 120 || preferences.Appearance.Transitions || preferences.Appearance.ViewMode != "grid" {
		t.Fatalf("concurrent appearance patches lost a key: %+v", preferences.Appearance)
	}
	if !preferences.Library.Unify || len(preferences.Library.Priority) < 2 || preferences.Library.Priority[0] != "steam" || preferences.Library.Priority[1] != "gog" {
		t.Fatalf("concurrent library patches lost a key: %+v", preferences.Library)
	}
	if preferences.Metadata.Mode != "missing" {
		t.Fatalf("concurrent metadata patch lost: %+v", preferences.Metadata)
	}
}
