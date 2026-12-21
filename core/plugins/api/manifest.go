// Package pluginapi defines the public contracts every Playnux plugin
// implements. The package is intentionally independent from the Core: it imports
// no database, stores, metadata, or Wails, so a plugin compiled outside this
// repository depends only on this package.
package pluginapi

import (
	"errors"
	"fmt"
	"regexp"
	"strings"
)

// ErrInvalidManifest means a plugin manifest does not follow the contract.
var ErrInvalidManifest = errors.New("invalid plugin manifest")

// SupportedAPIVersion is the plugin contract version this Core understands.
// Every plugin must declare the same version in plugin.json and Manifest().
const SupportedAPIVersion = 3
const SupportedAPIMinorVersion = 1

// Kind is the plugin category. The UI groups settings by it.
type Kind string

const (
	// KindStore provides a game library (Steam, Epic, emulators, and so on).
	KindStore Kind = "store"
	// KindMetadata enriches games with information and artwork.
	KindMetadata Kind = "metadata"
	// KindCompatibility attaches external data to games (ProtonDB, AntiCheat).
	KindCompatibility Kind = "compatibility"
	// KindUtility offers auxiliary features without providing games.
	KindUtility Kind = "utility"
	// KindTheme restyles the interface. A theme is a package with plugin.json
	// and a stylesheet or a browser frontend. It never ships native code.
	KindTheme Kind = "theme"
)

// Valid reports whether the Core knows the category.
func (k Kind) Valid() bool {
	switch k {
	case KindStore, KindMetadata, KindCompatibility, KindUtility, KindTheme:
		return true
	}
	return false
}

// Surface says which screen a theme restyles. A theme that leaves it empty
// restyles the normal interface.
type Surface string

const (
	// SurfaceApp restyles the library and the other normal screens.
	SurfaceApp Surface = "app"
	// SurfaceBigPicture restyles only the Big Picture screen.
	SurfaceBigPicture Surface = "big-picture"
	// SurfaceBoth restyles the normal screens and Big Picture.
	SurfaceBoth Surface = "both"
)

// Valid reports whether the Core knows the surface.
func (s Surface) Valid() bool {
	switch s {
	case SurfaceApp, SurfaceBigPicture, SurfaceBoth:
		return true
	}
	return false
}

// Capability declares what the plugin does. The Core only grants the requested
// capabilities (login, filesystem, external commands) to plugins that declare them.
type Capability string

const (
	CapabilityLibrary       Capability = "library"
	CapabilityLaunch        Capability = "launch"
	CapabilityInstall       Capability = "install"
	CapabilityUninstall     Capability = "uninstall"
	CapabilityLocalLibrary  Capability = "local_library"
	CapabilityEmulators     Capability = "emulators"
	CapabilityInfo          Capability = "info"
	CapabilityArtwork       Capability = "artwork"
	CapabilityCompatibility Capability = "compatibility"
	CapabilityAntiCheat     Capability = "anti_cheat"
	CapabilityWebLogin      Capability = "web_login"
	CapabilityFileSystem    Capability = "filesystem"
)

// Valid reports whether the Core knows the capability.
func (c Capability) Valid() bool {
	switch c {
	case CapabilityLibrary, CapabilityLaunch, CapabilityInstall, CapabilityUninstall,
		CapabilityLocalLibrary, CapabilityEmulators, CapabilityInfo, CapabilityArtwork,
		CapabilityCompatibility, CapabilityAntiCheat, CapabilityWebLogin,
		CapabilityFileSystem:
		return true
	}
	return false
}

// SettingField declares one stored plugin setting. The Core owns the storage
// (including secret fields); the plugin page reads and writes values through
// the Playnux bridge instead of a generated System form.
type SettingField struct {
	Key      string `json:"key"`
	Secret   bool   `json:"secret,omitempty"`
	Required bool   `json:"required,omitempty"`
	Default  string `json:"default,omitempty"`
}

// Slot is a UI area where the plugin wants to render content. The theme reports
// which slots it reserves; when the theme does not know the requested slot, the
// Core appends the content to the end of the description, ordered by priority.
type Slot struct {
	ID       string `json:"id"`
	Label    string `json:"label"`
	Priority int    `json:"priority,omitempty"`
}

// Entity identifies who owns a PluginDataField.
type Entity string

const (
	EntityGame    Entity = "game"    // details of one game
	EntityLibrary Entity = "library" // state of the whole library
	EntityPlugin  Entity = "plugin"  // global values of the plugin itself
)

// Valid reports whether the Core knows the entity.
func (e Entity) Valid() bool {
	switch e {
	case EntityGame, EntityLibrary, EntityPlugin:
		return true
	}
	return false
}

// ValueType is the type of a value persisted in a PluginDataField.
type ValueType string

const (
	ValueText     ValueType = "text"
	ValueLongText ValueType = "long_text"
	ValueNumber   ValueType = "number"
	ValueScore    ValueType = "score"
	ValueBoolean  ValueType = "boolean"
	ValueDate     ValueType = "date"
	ValueURL      ValueType = "url"
	ValueList     ValueType = "list"
	ValueJSON     ValueType = "json"
)

// Valid reports whether the Core knows the value type.
func (v ValueType) Valid() bool {
	switch v {
	case ValueText, ValueLongText, ValueNumber, ValueScore, ValueBoolean,
		ValueDate, ValueURL, ValueList, ValueJSON:
		return true
	}
	return false
}

// PluginDataField declares an extra value the plugin persists for an entity.
// Values live in the plugin_data table, under the plugin namespace, and never
// change the fixed game columns.
type PluginDataField struct {
	Key      string    `json:"key"`
	Entity   Entity    `json:"entity"`
	Label    string    `json:"label"`
	Type     ValueType `json:"type"`
	Slot     string    `json:"slot,omitempty"`
	Priority int       `json:"priority,omitempty"`
}

// GamePropertyTab adds a plugin-owned tab to a game's Properties dialog. The
// tab hosts the plugin's own HTML page in an isolated System frame. System-owned
// tabs such as General, Artwork and Launch remain reserved.
type GamePropertyTab struct {
	ID          string `json:"id"`
	Title       string `json:"title"`
	SourceID    string `json:"sourceId,omitempty"`
	Description string `json:"description,omitempty"`
	Page        string `json:"page"`
}

// PluginScreen declares a System screen. Every screen is hosted from an HTML
// asset declared in Page; plugins never send HTML/JS strings through the Go API.
type PluginScreen struct {
	ID          string `json:"id"`
	Title       string `json:"title"`
	Description string `json:"description,omitempty"`
	Page        string `json:"page"`
	GameScoped  bool   `json:"gameScoped,omitempty"`
}

// UIAction declares one namespaced action a plugin page can call through
// Playnux.run. Type "plugin" and "search" run the plugin's ActionHandler.
// "login" and "detect_account" run the Core-owned generic account operations.
type UIAction struct {
	ID   string `json:"id"`
	Type string `json:"type"`
}

// MenuAction exposes an existing screen or declared action in a System menu.
// Location "app" is the app logo dropdown; "game" is the game context menu.
type MenuAction struct {
	ID       string `json:"id"`
	Label    string `json:"label"`
	Location string `json:"location"`
	ScreenID string `json:"screenId,omitempty"`
	ActionID string `json:"actionId,omitempty"`
}

// Manifest describes the plugin and everything the UI must expose. It is the
// only data the Core reads before deciding whether to load the plugin.
type Manifest struct {
	APIVersion      int                          `json:"apiVersion"`
	APIMinorVersion int                          `json:"apiMinorVersion,omitempty"`
	ID              string                       `json:"id"`
	Name            string                       `json:"name"`
	Version         string                       `json:"version"`
	Description     string                       `json:"description,omitempty"`
	Icon            string                       `json:"icon,omitempty"`
	Kind            Kind                         `json:"kind"`
	Entry           string                       `json:"entry,omitempty"`
	Style           string                       `json:"style,omitempty"`
	Surface         Surface                      `json:"surface,omitempty"`
	Capabilities    []Capability                 `json:"capabilities,omitempty"`
	Settings        []SettingField               `json:"settings,omitempty"`
	Actions         []UIAction                   `json:"actions,omitempty"`
	Screens         []PluginScreen               `json:"screens,omitempty"`
	PropertyTabs    []GamePropertyTab            `json:"propertyTabs,omitempty"`
	MenuActions     []MenuAction                 `json:"menuActions,omitempty"`
	Translations    map[string]map[string]string `json:"translations,omitempty"`
	Slots           []Slot                       `json:"slots,omitempty"`
	DataFields      []PluginDataField            `json:"fields,omitempty"`
}

// Plugin is the minimum identity the Core must know. Domain contracts (store,
// metadata, compatibility) extend this interface.
type Plugin interface {
	Manifest() Manifest
}

var (
	idPattern    = regexp.MustCompile(`^[a-z0-9][a-z0-9._-]*$`)
	keyPattern   = regexp.MustCompile(`^[A-Za-z][A-Za-z0-9._-]*$`)
	pagePattern  = regexp.MustCompile(`^[A-Za-z0-9_][A-Za-z0-9._-]*(?:/[A-Za-z0-9_][A-Za-z0-9._-]*)*\.html$`)
	assetPattern = regexp.MustCompile(`^[A-Za-z0-9_][A-Za-z0-9._-]*(?:/[A-Za-z0-9_][A-Za-z0-9._-]*)*\.(?:png|jpe?g|webp|svg|avif|gif|ico)$`)

	slotPattern    = regexp.MustCompile(`^[a-z0-9][a-z0-9._-]*$`)
	versionPattern = regexp.MustCompile(`^(0|[1-9][0-9]*)\.(0|[1-9][0-9]*)\.(0|[1-9][0-9]*)(?:-[0-9A-Za-z.-]+)?(?:\+[0-9A-Za-z.-]+)?$`)
	entryPattern   = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._-]*\.html$`)
	stylePattern   = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._-]*\.css$`)
)

// qualifiedAction reports whether actionID is "<pluginID>.<action>". Action
// IDs are always namespaced so Core can route them to the owning plugin.
func qualifiedAction(actionID, pluginID string) bool {
	prefix := pluginID + "."
	if !strings.HasPrefix(actionID, prefix) {
		return false
	}
	return keyPattern.MatchString(strings.TrimPrefix(actionID, prefix))
}

// Validate checks the manifest before the plugin joins the Core registry.
// Invalid plugins are refused so a declaration error never reaches the UI as a
// broken screen.
func (m Manifest) Validate() error {
	if !m.Compatible() {
		return fmt.Errorf("%w: plugin requires API %d.%d, but this Playnux supports up to %d.%d", ErrInvalidManifest, m.APIVersion, m.APIMinorVersion, SupportedAPIVersion, SupportedAPIMinorVersion)
	}
	return m.ValidateStructure()
}

// Compatible reports whether this Playnux can load a plugin with this API
// version. An installed plugin can still be read when it is not compatible, so
// the store can show the installed version and ask the user to update Playnux.
func (m Manifest) Compatible() bool {
	return m.APIVersion > 0 && (m.APIVersion < SupportedAPIVersion || (m.APIVersion == SupportedAPIVersion && m.APIMinorVersion <= SupportedAPIMinorVersion)) && m.APIMinorVersion >= 0
}

// ValidateStructure checks every manifest field except the apiVersion upper
// bound. It lets the store read the identity and version of an installed
// plugin that requires a newer Playnux.
func (m Manifest) ValidateStructure() error {
	if m.APIVersion <= 0 {
		return fmt.Errorf("%w: apiVersion is missing; rebuild the plugin with the current SDK", ErrInvalidManifest)
	}
	if m.APIMinorVersion < 0 {
		return fmt.Errorf("%w: %s has a negative apiMinorVersion", ErrInvalidManifest, m.ID)
	}
	if !idPattern.MatchString(m.ID) {
		return fmt.Errorf("%w: id %q must use only lowercase letters, numbers, dot, hyphen, or underscore", ErrInvalidManifest, m.ID)
	}
	if strings.TrimSpace(m.Name) == "" {
		return fmt.Errorf("%w: %s has no name", ErrInvalidManifest, m.ID)
	}
	if strings.TrimSpace(m.Version) == "" {
		return fmt.Errorf("%w: %s has no version", ErrInvalidManifest, m.ID)
	}
	if !versionPattern.MatchString(m.Version) {
		return fmt.Errorf("%w: %s has version %q outside exact SemVer", ErrInvalidManifest, m.ID, m.Version)
	}
	if m.Icon != "" && !assetPattern.MatchString(m.Icon) {
		return fmt.Errorf("%w: %s has invalid icon asset path %q", ErrInvalidManifest, m.ID, m.Icon)
	}
	if !m.Kind.Valid() {
		return fmt.Errorf("%w: %s has unknown category %q", ErrInvalidManifest, m.ID, m.Kind)
	}
	if m.Kind == KindTheme {
		if err := m.validateTheme(); err != nil {
			return err
		}
	} else if m.Entry != "" || m.Style != "" || m.Surface != "" {
		return fmt.Errorf("%w: %s declares frontend assets but is not a theme", ErrInvalidManifest, m.ID)
	}

	capabilities := make(map[Capability]bool, len(m.Capabilities))
	for _, capability := range m.Capabilities {
		if !capability.Valid() {
			return fmt.Errorf("%w: %s declared unknown capability %q", ErrInvalidManifest, m.ID, capability)
		}
		if capabilities[capability] {
			return fmt.Errorf("%w: %s declared capability %q twice", ErrInvalidManifest, m.ID, capability)
		}
		capabilities[capability] = true
	}

	settings := make(map[string]bool, len(m.Settings))
	for _, field := range m.Settings {
		if !keyPattern.MatchString(field.Key) {
			return fmt.Errorf("%w: %s has a setting with invalid key %q", ErrInvalidManifest, m.ID, field.Key)
		}
		if settings[field.Key] {
			return fmt.Errorf("%w: %s declared setting %q twice", ErrInvalidManifest, m.ID, field.Key)
		}
		settings[field.Key] = true
	}

	actions := make(map[string]bool, len(m.Actions))
	for _, action := range m.Actions {
		if !qualifiedAction(action.ID, m.ID) {
			return fmt.Errorf("%w: %s has an action %q (use %s.<action>)", ErrInvalidManifest, m.ID, action.ID, m.ID)
		}
		if actions[action.ID] {
			return fmt.Errorf("%w: %s declared action %q twice", ErrInvalidManifest, m.ID, action.ID)
		}
		switch action.Type {
		case "plugin", "search", "login", "detect_account",
			"import_installed", "connect_account", "configure_account", "metadata_credentials",
			"pick_artwork", "search_images":
		default:
			return fmt.Errorf("%w: %s has an unknown action type %q", ErrInvalidManifest, m.ID, action.Type)
		}
		actions[action.ID] = true
	}

	screens := make(map[string]bool, len(m.Screens))
	for _, screen := range m.Screens {
		if !keyPattern.MatchString(screen.ID) || strings.TrimSpace(screen.Title) == "" || screens[screen.ID] {
			return fmt.Errorf("%w: %s has an invalid or duplicate screen %q", ErrInvalidManifest, m.ID, screen.ID)
		}
		if screen.Page == "" || !pagePattern.MatchString(screen.Page) {
			return fmt.Errorf("%w: %s screen %q needs a valid HTML page path", ErrInvalidManifest, m.ID, screen.ID)
		}
		screens[screen.ID] = true
	}

	menuIDs := make(map[string]bool)
	for _, item := range m.MenuActions {
		if !keyPattern.MatchString(item.ID) || strings.TrimSpace(item.Label) == "" || menuIDs[item.ID] {
			return fmt.Errorf("%w: %s has an invalid or duplicate menu action %q", ErrInvalidManifest, m.ID, item.ID)
		}
		menuIDs[item.ID] = true
		switch item.Location {
		case "app", "game":
		default:
			return fmt.Errorf("%w: %s menu action %q has unknown location %q", ErrInvalidManifest, m.ID, item.ID, item.Location)
		}
		if (item.ScreenID == "") == (item.ActionID == "") {
			return fmt.Errorf("%w: %s menu action %q must reference exactly one screen or action", ErrInvalidManifest, m.ID, item.ID)
		}
		if item.ScreenID != "" {
			if !screens[item.ScreenID] {
				return fmt.Errorf("%w: %s menu action %q references missing screen %q", ErrInvalidManifest, m.ID, item.ID, item.ScreenID)
			}
			for _, screen := range m.Screens {
				if screen.ID != item.ScreenID {
					continue
				}
				if item.Location == "game" && !screen.GameScoped {
					return fmt.Errorf("%w: %s game menu action %q points to a screen that is not game-scoped", ErrInvalidManifest, m.ID, item.ID)
				}
				if item.Location == "app" && screen.GameScoped {
					return fmt.Errorf("%w: %s app menu action %q points to a game-scoped screen", ErrInvalidManifest, m.ID, item.ID)
				}
			}
		}
		if item.ActionID != "" && !actions[item.ActionID] {
			return fmt.Errorf("%w: %s menu action %q references missing action %q", ErrInvalidManifest, m.ID, item.ID, item.ActionID)
		}
	}

	propertyTabs := map[string]bool{"general": true, "details": true, "artwork": true, "launch": true}
	for _, tab := range m.PropertyTabs {
		if !keyPattern.MatchString(tab.ID) || (tab.SourceID != "" && !keyPattern.MatchString(tab.SourceID)) || strings.TrimSpace(tab.Title) == "" || propertyTabs[tab.ID] {
			return fmt.Errorf("%w: %s has an invalid or duplicate game Properties tab %q", ErrInvalidManifest, m.ID, tab.ID)
		}
		if tab.Page == "" || !pagePattern.MatchString(tab.Page) {
			return fmt.Errorf("%w: %s game Properties tab %q needs a valid HTML page path", ErrInvalidManifest, m.ID, tab.ID)
		}
		propertyTabs[tab.ID] = true
	}

	slots := make(map[string]bool, len(m.Slots))
	for _, slot := range m.Slots {
		if !slotPattern.MatchString(slot.ID) {
			return fmt.Errorf("%w: %s has a slot with invalid id %q", ErrInvalidManifest, m.ID, slot.ID)
		}
		if slots[slot.ID] {
			return fmt.Errorf("%w: %s declared slot %q twice", ErrInvalidManifest, m.ID, slot.ID)
		}
		slots[slot.ID] = true
		if strings.TrimSpace(slot.Label) == "" {
			return fmt.Errorf("%w: %s has slot %q without a label", ErrInvalidManifest, m.ID, slot.ID)
		}
	}

	fields := make(map[Entity]map[string]bool, len(m.DataFields))
	for _, field := range m.DataFields {
		if !keyPattern.MatchString(field.Key) {
			return fmt.Errorf("%w: %s has a field with invalid key %q", ErrInvalidManifest, m.ID, field.Key)
		}
		if strings.TrimSpace(field.Label) == "" {
			return fmt.Errorf("%w: %s has field %q without a label", ErrInvalidManifest, m.ID, field.Key)
		}
		if !field.Entity.Valid() {
			return fmt.Errorf("%w: %s has field %q with unknown entity %q", ErrInvalidManifest, m.ID, field.Key, field.Entity)
		}
		if !field.Type.Valid() {
			return fmt.Errorf("%w: %s has field %q with unknown type %q", ErrInvalidManifest, m.ID, field.Key, field.Type)
		}
		if field.Slot != "" && !slots[field.Slot] {
			return fmt.Errorf("%w: %s has field %q pointing to the undeclared slot %q", ErrInvalidManifest, m.ID, field.Key, field.Slot)
		}
		if fields[field.Entity] == nil {
			fields[field.Entity] = make(map[string]bool, len(m.DataFields))
		}
		if fields[field.Entity][field.Key] {
			return fmt.Errorf("%w: %s declared field %q twice for %s", ErrInvalidManifest, m.ID, field.Key, field.Entity)
		}
		fields[field.Entity][field.Key] = true
	}
	return nil
}

// SettingFields returns the declared plugin settings storage schema.
func (m Manifest) SettingFields() []SettingField {
	return append([]SettingField(nil), m.Settings...)
}

// validateTheme validates the frontend entry and optional palette. A
// package that wants capabilities, settings, slots, or data fields is a plugin,
// not a theme.
func (m Manifest) validateTheme() error {
	if m.Entry != "" && !entryPattern.MatchString(m.Entry) {
		return fmt.Errorf("%w: %s must declare a root HTML entry file such as \"index.html\"", ErrInvalidManifest, m.ID)
	}
	if (m.Entry == "" || m.Style != "") && !stylePattern.MatchString(m.Style) {
		return fmt.Errorf("%w: %s must declare a style file such as \"theme.css\"", ErrInvalidManifest, m.ID)
	}
	if m.Surface != "" && !m.Surface.Valid() {
		return fmt.Errorf("%w: %s has unknown surface %q", ErrInvalidManifest, m.ID, m.Surface)
	}
	switch {
	case len(m.Capabilities) > 0:
		return fmt.Errorf("%w: %s is a theme and cannot request capabilities", ErrInvalidManifest, m.ID)
	case len(m.Settings) > 0:
		return fmt.Errorf("%w: %s is a theme and cannot declare settings", ErrInvalidManifest, m.ID)
	case len(m.Actions) > 0:
		return fmt.Errorf("%w: %s is a theme and cannot declare System UI actions", ErrInvalidManifest, m.ID)
	case len(m.Screens) > 0:
		return fmt.Errorf("%w: %s is a theme and cannot declare System UI screens", ErrInvalidManifest, m.ID)
	case len(m.MenuActions) > 0:
		return fmt.Errorf("%w: %s is a theme and cannot declare System menu actions", ErrInvalidManifest, m.ID)
	case len(m.PropertyTabs) > 0:
		return fmt.Errorf("%w: %s is a theme and cannot declare game Properties", ErrInvalidManifest, m.ID)
	case len(m.Slots) > 0:
		return fmt.Errorf("%w: %s is a theme and cannot declare slots", ErrInvalidManifest, m.ID)
	case len(m.DataFields) > 0:
		return fmt.Errorf("%w: %s is a theme and cannot declare data fields", ErrInvalidManifest, m.ID)
	}
	return nil
}
