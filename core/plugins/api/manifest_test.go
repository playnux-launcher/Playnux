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
			{Key: "apiKey", Secret: true},
			{Key: "region", Default: "sa"},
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
	manifest := validManifest()
	manifest.Icon = "assets/icon.png"
	if err := manifest.Validate(); err != nil {
		t.Fatalf("valid manifest rejected: %v", err)
	}
	for _, icon := range []string{"../icon.png", "/assets/icon.png", "assets\\icon.png", "assets/icon.js", "assets//icon.png"} {
		manifest.Icon = icon
		if err := manifest.Validate(); !errors.Is(err, ErrInvalidManifest) {
			t.Errorf("icon path %q accepted: %v", icon, err)
		}
	}
}

func TestManifestAPIVersionCompatibility(t *testing.T) {
	tests := []struct {
		name         string
		major, minor int
		compatible   bool
	}{
		{"3.0", 3, 0, true},
		{"3.1", 3, 1, true},
		{"3.2", 3, 2, false},
		{"4.0", 4, 0, false},
		{"negative minor", 3, -1, false},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			manifest := validManifest()
			manifest.APIVersion = test.major
			manifest.APIMinorVersion = test.minor
			if got := manifest.Compatible(); got != test.compatible {
				t.Fatalf("Compatible() = %v, want %v", got, test.compatible)
			}
			err := manifest.Validate()
			if test.compatible && err != nil {
				t.Fatalf("compatible API rejected: %v", err)
			}
			if !test.compatible && !errors.Is(err, ErrInvalidManifest) {
				t.Fatalf("incompatible API error = %v", err)
			}
		})
	}
}

func TestManifestValidateAcceptsPluginScreensPropertiesAndMenus(t *testing.T) {
	manifest := validManifest()
	manifest.Settings = nil
	manifest.Actions = []UIAction{
		{ID: "meta-protondb.refresh-achievements", Type: "plugin"},
		{ID: "meta-protondb.find", Type: "search"},
		{ID: "meta-protondb.sign-in", Type: "login"},
		{ID: "meta-protondb.detect", Type: "detect_account"},
	}
	manifest.Screens = []PluginScreen{
		{ID: "achievements", Title: "Achievements", Page: "pages/achievements.html", GameScoped: true},
		{ID: "status", Title: "Status", Page: "pages/status.html"},
	}
	manifest.PropertyTabs = []GamePropertyTab{{ID: "protondb", Title: "ProtonDB", Page: "pages/protondb.html"}}
	manifest.MenuActions = []MenuAction{
		{ID: "plugin-status", Label: "Status", Location: "app", ScreenID: "status"},
		{ID: "achievements-menu", Label: "Achievements", Location: "game", ScreenID: "achievements"},
		{ID: "refresh-menu", Label: "Refresh achievements", Location: "game", ActionID: "meta-protondb.refresh-achievements"},
	}
	if err := manifest.Validate(); err != nil {
		t.Fatalf("valid plugin UI manifest rejected: %v", err)
	}
}

func TestManifestValidateAcceptsAndRejectsGamePropertySourceScope(t *testing.T) {
	manifest := validManifest()
	manifest.PropertyTabs = []GamePropertyTab{{ID: "compatibility", Title: "Compatibility", SourceID: "steam", Page: "pages/compatibility.html"}}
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
	manifest.Actions = []UIAction{{ID: "refresh", Type: "plugin"}}
	if err := manifest.Validate(); !errors.Is(err, ErrInvalidManifest) {
		t.Fatalf("unnamespaced action accepted: %v", err)
	}
	manifest.Actions[0].ID = "meta-protondb.refresh"
	if err := manifest.Validate(); err != nil {
		t.Fatalf("namespaced action rejected: %v", err)
	}
	manifest.Actions = append(manifest.Actions, UIAction{ID: "other.refresh", Type: "plugin"})
	if err := manifest.Validate(); !errors.Is(err, ErrInvalidManifest) {
		t.Fatalf("foreign action accepted: %v", err)
	}
	manifest.Actions = []UIAction{{ID: "meta-protondb.refresh", Type: "made_up"}}
	if err := manifest.Validate(); !errors.Is(err, ErrInvalidManifest) {
		t.Fatalf("unknown action type accepted: %v", err)
	}
}

func TestManifestValidateRejectsInvalidPluginMenuTargets(t *testing.T) {
	manifest := validManifest()
	manifest.Screens = []PluginScreen{{ID: "settings", Title: "Settings", Page: "pages/settings.html"}}
	manifest.MenuActions = []MenuAction{{ID: "broken", Label: "Broken", Location: "game", ScreenID: "settings"}}
	if err := manifest.Validate(); !errors.Is(err, ErrInvalidManifest) || !strings.Contains(err.Error(), "game-scoped") {
		t.Fatalf("error = %v, expected game-scoped validation", err)
	}
	manifest.Screens = []PluginScreen{{ID: "game-status", Title: "Status", Page: "pages/status.html", GameScoped: true}}
	manifest.MenuActions = []MenuAction{{ID: "broken", Label: "Broken", Location: "app", ScreenID: "game-status"}}
	if err := manifest.Validate(); !errors.Is(err, ErrInvalidManifest) {
		t.Fatalf("app menu pointing to game screen accepted: %v", err)
	}
	manifest.MenuActions = []MenuAction{{ID: "broken", Label: "Broken", Location: "installed_plugin", ScreenID: "game-status"}}
	if err := manifest.Validate(); !errors.Is(err, ErrInvalidManifest) {
		t.Fatalf("legacy menu location accepted: %v", err)
	}
	manifest.MenuActions = []MenuAction{{ID: "run", Label: "Run", Location: "app", ActionID: "meta-protondb.missing"}}
	if err := manifest.Validate(); !errors.Is(err, ErrInvalidManifest) {
		t.Fatalf("menu action with undeclared action accepted: %v", err)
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
		{"invalid setting key", func(m *Manifest) { m.Settings[0].Key = "bad key" }, "invalid key"},
		{"duplicate setting", func(m *Manifest) { m.Settings[1].Key = m.Settings[0].Key }, "twice"},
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
		{"actions", func(m *Manifest) { m.Actions = []UIAction{{ID: "theme-steam.refresh", Type: "plugin"}} }, "actions"},
		{"screens", func(m *Manifest) {
			m.Screens = []PluginScreen{{ID: "status", Title: "Status", Page: "pages/status.html"}}
		}, "screens"},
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
	for _, page := range []string{"", "../status.html", "/pages/status.html", "pages\\status.html", "pages/status.js", ".hidden.html", "pages//status.html"} {
		manifest.Screens[0].Page = page
		if err := manifest.Validate(); !errors.Is(err, ErrInvalidManifest) {
			t.Errorf("page path %q accepted: %v", page, err)
		}
	}
	manifest.Screens = []PluginScreen{{ID: "plain", Title: "Plain"}}
	if err := manifest.Validate(); !errors.Is(err, ErrInvalidManifest) {
		t.Fatalf("screen without page accepted: %v", err)
	}
	manifest.Screens = []PluginScreen{{ID: "status", Title: "Status", Page: "pages/status.html"}}
	manifest.MenuActions = []MenuAction{{ID: "open", Label: "Open", Location: "app", ScreenID: "status"}}
	if err := manifest.Validate(); err != nil {
		t.Fatalf("menu opening page screen rejected: %v", err)
	}
}

func TestManifestValidateGamePropertyPageTab(t *testing.T) {
	manifest := validManifest()
	manifest.PropertyTabs = []GamePropertyTab{{ID: "achievements", Title: "Achievements", Page: "pages/achievements.html"}}
	if err := manifest.Validate(); err != nil {
		t.Fatalf("page property tab rejected: %v", err)
	}
	manifest.PropertyTabs[0].Page = ""
	if err := manifest.Validate(); !errors.Is(err, ErrInvalidManifest) {
		t.Fatalf("property tab without page accepted: %v", err)
	}
}
