package app

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"testing"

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

func TestUISettingsRoundTrip(t *testing.T) {
	t.Setenv("XDG_DATA_HOME", t.TempDir())
	core, err := NewWithProviders(":memory:", nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer core.Close()
	ctx := context.Background()

	defaults, err := core.UISettings(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if defaults.Theme != ThemePlayniteDark || !defaults.Transitions || !defaults.GPUAcceleration {
		t.Fatalf("unexpected defaults: %+v", defaults)
	}

	want := UISettings{Theme: ThemePlayniteDark, ViewMode: "grid", FontScale: 137, GPUAcceleration: false, Transitions: false}
	if err := core.SaveUISettings(ctx, want); err != nil {
		t.Fatal(err)
	}
	got, err := core.UISettings(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if got != want {
		t.Fatalf("settings = %+v, want %+v", got, want)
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

func TestUISettingsSelectsInstalledTheme(t *testing.T) {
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

	settings := DefaultUISettings()
	settings.Theme = themes[1].ID
	if err := core.SaveUISettings(ctx, settings); err != nil {
		t.Fatal(err)
	}
	got, err := core.UISettings(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if got.Theme != settings.Theme {
		t.Fatalf("theme = %q, want %q", got.Theme, settings.Theme)
	}

	themesDir, err := ThemesDir()
	if err != nil {
		t.Fatal(err)
	}
	if err := os.RemoveAll(filepath.Join(themesDir, "steam")); err != nil {
		t.Fatal(err)
	}
	got, err = core.UISettings(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if got.Theme != ThemePlayniteDark {
		t.Fatalf("theme = %q, expected the builtin theme after removal", got.Theme)
	}
}

func TestUISettingsSeparatesBigPictureTheme(t *testing.T) {
	t.Setenv("XDG_DATA_HOME", t.TempDir())
	core, err := NewWithProviders(":memory:", nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer core.Close()
	ctx := context.Background()
	installThemeFixture(t, "steam", "Steam")
	installThemeFixtureWithSurface(t, "cinema", "Cinema", "big-picture")

	settings := DefaultUISettings()
	settings.Theme = ThemePluginPrefix + "steam"
	settings.BigPictureTheme = ThemePluginPrefix + "steam"
	if err := core.SaveUISettings(ctx, settings); err == nil {
		t.Fatal("a library-only theme must not restyle Big Picture")
	}

	settings.BigPictureTheme = ThemePluginPrefix + "cinema"
	if err := core.SaveUISettings(ctx, settings); err != nil {
		t.Fatal(err)
	}
	got, err := core.UISettings(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if got.Theme != settings.Theme || got.BigPictureTheme != settings.BigPictureTheme {
		t.Fatalf("settings = %+v", got)
	}

	themesDir, err := ThemesDir()
	if err != nil {
		t.Fatal(err)
	}
	if err := os.RemoveAll(filepath.Join(themesDir, "cinema")); err != nil {
		t.Fatal(err)
	}
	got, err = core.UISettings(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if got.BigPictureTheme != "" {
		t.Fatalf("big picture theme = %q, expected it to follow the library after removal", got.BigPictureTheme)
	}
	if got.Theme != settings.Theme {
		t.Fatalf("library theme = %q, expected it to stay", got.Theme)
	}
}

func TestSaveUISettingsRejectsMissingTheme(t *testing.T) {
	t.Setenv("XDG_DATA_HOME", t.TempDir())
	core, err := NewWithProviders(":memory:", nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer core.Close()
	settings := DefaultUISettings()
	settings.Theme = ThemePluginPrefix + "missing"
	if err := core.SaveUISettings(context.Background(), settings); err == nil {
		t.Fatal("expected a missing theme error")
	}
}

func TestUISettingsReadsLegacyFontSizes(t *testing.T) {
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
		got, err := core.UISettings(ctx)
		if err != nil || got.FontScale != expected {
			t.Fatalf("scale for %s = %d, error = %v", legacy, got.FontScale, err)
		}
	}
}

func TestLanguagePersists(t *testing.T) {
	core, err := NewWithProviders(":memory:", nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer core.Close()
	ctx := context.Background()

	initial, err := core.UISettings(ctx)
	if err != nil || initial.Language != "" {
		t.Fatalf("initial language = %q, error = %v", initial.Language, err)
	}
	if err := core.SetLanguage(ctx, "pt-BR"); err != nil {
		t.Fatal(err)
	}
	saved, err := core.UISettings(ctx)
	if err != nil || saved.Language != "pt-BR" {
		t.Fatalf("saved language = %q, error = %v", saved.Language, err)
	}
}

func TestOnboardingCompletionPersists(t *testing.T) {
	core, err := NewWithProviders(":memory:", nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer core.Close()
	ctx := context.Background()

	done, err := core.OnboardingCompleted(ctx)
	if err != nil || done {
		t.Fatalf("initial = %v, error = %v", done, err)
	}
	if err := core.CompleteOnboarding(ctx); err != nil {
		t.Fatal(err)
	}
	done, err = core.OnboardingCompleted(ctx)
	if err != nil || !done {
		t.Fatalf("after completing = %v, error = %v", done, err)
	}
}
