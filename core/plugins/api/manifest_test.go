package pluginapi

import (
	"errors"
	"strings"
	"testing"
)

func validManifest() Manifest {
	return Manifest{
		APIVersion: SupportedAPIVersion,
		ID:         "meta-protondb",
		Name:       "ProtonDB",
		Version:    "1.0.0",
		Kind:       KindCompatibility,
		Capabilities: []Capability{
			CapabilityCompatibility,
			CapabilityWebLogin,
		},
		Settings: []SettingField{
			{Key: "apiKey", Label: "API Key", Type: SettingPassword, Secret: true},
			{Key: "region", Label: "Region", Type: SettingSelect, Options: []SettingOption{{Value: "sa", Label: "South America"}}},
		},
		Slots: []Slot{
			{ID: "game.details.compatibility", Label: "Compatibility", Priority: 10},
		},
		DataFields: []PluginDataField{
			{Key: "rating", Entity: EntityGame, Label: "Score", Type: ValueScore, Slot: "game.details.compatibility"},
			{Key: "lastSync", Entity: EntityPlugin, Label: "Last sync", Type: ValueDate},
		},
	}
}

func TestManifestValidateAcceptsCompleteManifest(t *testing.T) {
	if err := validManifest().Validate(); err != nil {
		t.Fatalf("valid manifest rejected: %v", err)
	}
}

func TestManifestValidateAcceptsPluginScreensPropertiesAndMenus(t *testing.T) {
	manifest := validManifest()
	manifest.Settings = nil
	manifest.Screens = []PluginScreen{
		{ID: "settings", Title: "Settings", Tabs: []PluginTab{{
			ID: "general", Title: "General",
			Fields: []SettingField{{Key: "sources", Label: "Sources", Type: SettingMultiSelect,
				Options: []SettingOption{{Value: "one", Label: "One"}}}},
		}}},
		{ID: "achievements", Title: "Achievements", Page: "pages/achievements.html", GameScoped: true,
			Actions: []UIAction{{ID: "meta-protondb.refresh-achievements", Label: "Refresh", Type: "plugin"}}},
		{ID: "status", Title: "Status", Page: "pages/status.html"},
	}
	manifest.PropertyTabs = []GamePropertyTab{{ID: "protondb", Title: "ProtonDB"}}
	manifest.GameProperties = []GamePropertyField{{Key: "steam_app", Label: "Steam game", Type: "option", Tab: "protondb"}}
	manifest.MenuActions = []MenuAction{
		{ID: "plugin-status", Label: "Status", Location: "installed_plugin", ScreenID: "status"},
		{ID: "achievements-menu", Label: "Achievements", Location: "game_context", ScreenID: "achievements"},
		{ID: "refresh-menu", Label: "Refresh achievements", Location: "game_dropdown", ActionID: "meta-protondb.refresh-achievements"},
	}
	if err := manifest.Validate(); err != nil {
		t.Fatalf("valid plugin UI manifest rejected: %v", err)
	}
}

func TestManifestValidateAcceptsAndRejectsGamePropertySourceScope(t *testing.T) {
	manifest := validManifest()
	manifest.PropertyTabs = []GamePropertyTab{{ID: "compatibility", Title: "Compatibility", SourceID: "steam"}}
	if err := manifest.Validate(); err != nil {
		t.Fatalf("valid source scope rejected: %v", err)
	}
	manifest.PropertyTabs[0].SourceID = "Steam games"
	if err := manifest.Validate(); !errors.Is(err, ErrInvalidManifest) {
		t.Fatalf("invalid source scope accepted: %v", err)
	}
}

func TestManifestValidateRejectsUnnamespacedActions(t *testing.T) {
	manifest := validManifest()
	manifest.Screens = []PluginScreen{{ID: "settings", Title: "Settings", Page: "pages/settings.html",
		Actions: []UIAction{{ID: "refresh", Label: "Refresh", Type: "plugin"}}}}
	if err := manifest.Validate(); !errors.Is(err, ErrInvalidManifest) {
		t.Fatalf("unnamespaced action accepted: %v", err)
	}
	manifest.Screens[0].Actions[0].ID = "meta-protondb.refresh"
	if err := manifest.Validate(); err != nil {
		t.Fatalf("namespaced action rejected: %v", err)
	}
}

func TestManifestValidateRejectsInvalidPluginMenuTargets(t *testing.T) {
	manifest := validManifest()
	manifest.Screens = []PluginScreen{{ID: "settings", Title: "Settings", Page: "pages/settings.html"}}
	manifest.MenuActions = []MenuAction{{ID: "broken", Label: "Broken", Location: "game_context", ScreenID: "settings"}}
	if err := manifest.Validate(); !errors.Is(err, ErrInvalidManifest) || !strings.Contains(err.Error(), "game-scoped") {
		t.Fatalf("error = %v, expected game-scoped validation", err)
	}
}

func TestManifestValidateRejectsDeclarationErrors(t *testing.T) {
	tests := []struct {
		name   string
		mutate func(*Manifest)
		want   string
	}{
		{"id", func(m *Manifest) { m.ID = "Proton DB" }, "id"},
		{"name", func(m *Manifest) { m.Name = "  " }, "name"},
		{"version", func(m *Manifest) { m.Version = "" }, "version"},
		{"semver version", func(m *Manifest) { m.Version = "v1.0" }, "SemVer"},
		{"category", func(m *Manifest) { m.Kind = "shop" }, "category"},
		{"capability", func(m *Manifest) { m.Capabilities = []Capability{"steam"} }, "capability"},
		{"duplicate capability", func(m *Manifest) {
			m.Capabilities = []Capability{CapabilityArtwork, CapabilityArtwork}
		}, "twice"},
		{"setting without a label", func(m *Manifest) { m.Settings[0].Label = "" }, "without a label"},
		{"duplicate setting", func(m *Manifest) { m.Settings[1].Key = m.Settings[0].Key }, "twice"},
		{"setting type", func(m *Manifest) { m.Settings[0].Type = "color" }, "unknown type"},
		{"select without options", func(m *Manifest) { m.Settings[1].Options = nil }, "without options"},
		{"invalid slot", func(m *Manifest) { m.Slots[0].ID = "Game Details" }, "slot"},
		{"duplicate slot", func(m *Manifest) { m.Slots = append(m.Slots, m.Slots[0]) }, "twice"},
		{"slot without a label", func(m *Manifest) { m.Slots[0].Label = "" }, "without a label"},
		{"field without a label", func(m *Manifest) { m.DataFields[0].Label = "" }, "without a label"},
		{"entity", func(m *Manifest) { m.DataFields[0].Entity = "save" }, "unknown entity"},
		{"field type", func(m *Manifest) { m.DataFields[0].Type = "stars" }, "unknown type"},
		{"undeclared slot", func(m *Manifest) { m.DataFields[0].Slot = "game.details.anticheat" }, "undeclared"},
		{"duplicate field", func(m *Manifest) { m.DataFields[1].Entity = EntityGame; m.DataFields[1].Key = m.DataFields[0].Key }, "twice"},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			manifest := validManifest()
			test.mutate(&manifest)
			err := manifest.Validate()
			if !errors.Is(err, ErrInvalidManifest) {
				t.Fatalf("error = %v, expected ErrInvalidManifest", err)
			}
			if !strings.Contains(err.Error(), test.want) {
				t.Fatalf("error = %q, expected it to mention %q", err, test.want)
			}
		})
	}
}

func validTheme() Manifest {
	return Manifest{
		APIVersion:  SupportedAPIVersion,
		ID:          "theme-steam",
		Name:        "Steam",
		Version:     "1.0.0",
		Description: "Steam colors over the whole interface.",
		Kind:        KindTheme,
		Style:       "theme.css",
	}
}

func TestManifestValidateAcceptsTheme(t *testing.T) {
	for _, surface := range []Surface{"", SurfaceApp, SurfaceBigPicture, SurfaceBoth} {
		t.Run(string(surface), func(t *testing.T) {
			manifest := validTheme()
			manifest.Surface = surface
			if err := manifest.Validate(); err != nil {
				t.Fatalf("valid theme rejected: %v", err)
			}
		})
	}
}

func TestManifestValidateRejectsBrokenThemes(t *testing.T) {
	tests := []struct {
		name   string
		mutate func(*Manifest)
		want   string
	}{
		{"no style", func(m *Manifest) { m.Style = "" }, "style file"},
		{"surface", func(m *Manifest) { m.Surface = "console" }, "surface"},
		{"style path", func(m *Manifest) { m.Style = "../theme.css" }, "style file"},
		{"not css", func(m *Manifest) { m.Style = "theme.txt" }, "style file"},
		{"capabilities", func(m *Manifest) { m.Capabilities = []Capability{CapabilityFileSystem} }, "capabilities"},
		{"settings", func(m *Manifest) { m.Settings = validManifest().Settings }, "settings"},
		{"slots", func(m *Manifest) { m.Slots = validManifest().Slots }, "slots"},
		{"fields", func(m *Manifest) { m.DataFields = validManifest().DataFields }, "data fields"},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			manifest := validTheme()
			test.mutate(&manifest)
			err := manifest.Validate()
			if !errors.Is(err, ErrInvalidManifest) {
				t.Fatalf("error = %v, expected ErrInvalidManifest", err)
			}
			if !strings.Contains(err.Error(), test.want) {
				t.Fatalf("error = %q, expected it to mention %q", err, test.want)
			}
		})
	}
}

func TestManifestValidateRejectsStyleOnOtherKinds(t *testing.T) {
	for _, mutate := range []func(*Manifest){
		func(m *Manifest) { m.Style = "theme.css" },
		func(m *Manifest) { m.Surface = SurfaceBoth },
	} {
		manifest := validManifest()
		mutate(&manifest)
		if err := manifest.Validate(); !errors.Is(err, ErrInvalidManifest) || !strings.Contains(err.Error(), "not a theme") {
			t.Fatalf("error = %v, expected a not-a-theme error", err)
		}
	}
}

func TestManifestValidatePageAssetRules(t *testing.T) {
	manifest := validManifest()
	manifest.Screens = []PluginScreen{{ID: "status", Title: "Status", Page: "pages/status.html"}}
	if err := manifest.Validate(); err != nil {
		t.Fatalf("valid page screen rejected: %v", err)
	}
	for _, page := range []string{"../status.html", "/pages/status.html", "pages\\status.html", "pages/status.js", ".hidden.html", "pages//status.html"} {
		manifest.Screens[0].Page = page
		if err := manifest.Validate(); !errors.Is(err, ErrInvalidManifest) {
			t.Errorf("page path %q accepted: %v", page, err)
		}
	}
	manifest.Screens[0].Page = "pages/status.html"
	manifest.Screens[0].Tabs = []PluginTab{{ID: "general", Title: "General"}}
	if err := manifest.Validate(); !errors.Is(err, ErrInvalidManifest) {
		t.Fatalf("page screen with generated tabs accepted: %v", err)
	}
	manifest.Screens[0].Tabs = nil
	manifest.MenuActions = []MenuAction{{ID: "open", Label: "Open", Location: "installed_plugin", ScreenID: "status"}}
	if err := manifest.Validate(); err != nil {
		t.Fatalf("menu opening page screen rejected: %v", err)
	}
	manifest.Screens = []PluginScreen{{ID: "plain", Title: "Plain"}}
	manifest.MenuActions = []MenuAction{{ID: "open", Label: "Open", Location: "installed_plugin", ScreenID: "plain"}}
	if err := manifest.Validate(); !errors.Is(err, ErrInvalidManifest) {
		t.Fatalf("menu opening screen without page accepted: %v", err)
	}
}

func TestManifestValidateGamePropertyPageTab(t *testing.T) {
	manifest := validManifest()
	manifest.PropertyTabs = []GamePropertyTab{{ID: "achievements", Title: "Achievements", Page: "pages/achievements.html"}}
	if err := manifest.Validate(); err != nil {
		t.Fatalf("page property tab rejected: %v", err)
	}
	manifest.GameProperties = []GamePropertyField{{Key: "count", Label: "Count", Type: "text", Tab: "achievements"}}
	if err := manifest.Validate(); !errors.Is(err, ErrInvalidManifest) {
		t.Fatalf("game property targeting page tab accepted: %v", err)
	}
}
