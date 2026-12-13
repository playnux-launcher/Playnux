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
const SupportedAPIVersion = 2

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

// SettingType is the type of a settings field rendered by the frontend.
type SettingType string

const (
	SettingText     SettingType = "text"
	SettingTextarea SettingType = "textarea"
	SettingPassword SettingType = "password"
	SettingNumber   SettingType = "number"
	SettingRange    SettingType = "range"
	SettingBoolean  SettingType = "boolean"
	SettingSelect   SettingType = "select"
	SettingPath     SettingType = "path"
)

// Valid reports whether the Core knows the settings type.
func (s SettingType) Valid() bool {
	switch s {
	case SettingText, SettingTextarea, SettingPassword, SettingNumber,
		SettingRange, SettingBoolean, SettingSelect, SettingPath:
		return true
	}
	return false
}

// SettingOption is one choice of a SettingSelect field.
type SettingOption struct {
	Value string `json:"value"`
	Label string `json:"label"`
}

// SettingField describes one field of the plugin settings screen. The frontend
// builds the form from this data without importing plugin code.
//
// Secret fields never return to the UI once saved: the Core stores the encrypted
// value and reveals it only to the plugin, when the plugin really needs it.
type SettingField struct {
	Key         string          `json:"key"`
	Label       string          `json:"label"`
	Type        SettingType     `json:"type"`
	Required    bool            `json:"required,omitempty"`
	Secret      bool            `json:"secret,omitempty"`
	Placeholder string          `json:"placeholder,omitempty"`
	Help        string          `json:"help,omitempty"`
	HelpURL     string          `json:"help_url,omitempty"`
	Default     string          `json:"default,omitempty"`
	Options     []SettingOption `json:"options,omitempty"`
	Min         int             `json:"min,omitempty"`
	Max         int             `json:"max,omitempty"`
	Step        int             `json:"step,omitempty"`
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

// GamePropertyField declares a plugin-owned editable control shown in a game's
// Properties window. "steam_game" renders a searchable Steam title picker.
type GamePropertyField struct {
	Key         string `json:"key"`
	Label       string `json:"label"`
	Type        string `json:"type"`
	Tab         string `json:"tab,omitempty"`
	Description string `json:"description,omitempty"`
}

// Manifest describes the plugin and everything the UI must render. It is the
// only data the Core reads before deciding whether to load the plugin.
type Manifest struct {
	APIVersion     int                 `json:"apiVersion"`
	ID             string              `json:"id"`
	Name           string              `json:"name"`
	Version        string              `json:"version"`
	Description    string              `json:"description,omitempty"`
	Kind           Kind                `json:"kind"`
	Entry          string              `json:"entry,omitempty"`
	Style          string              `json:"style,omitempty"`
	Surface        Surface             `json:"surface,omitempty"`
	Capabilities   []Capability        `json:"capabilities,omitempty"`
	Settings       []SettingField      `json:"settings,omitempty"`
	Slots          []Slot              `json:"slots,omitempty"`
	DataFields     []PluginDataField   `json:"fields,omitempty"`
	GameProperties []GamePropertyField `json:"gameProperties,omitempty"`
}

// Plugin is the minimum identity the Core must know. Domain contracts (store,
// metadata, compatibility) extend this interface.
type Plugin interface {
	Manifest() Manifest
}

var (
	idPattern  = regexp.MustCompile(`^[a-z0-9][a-z0-9._-]*$`)
	keyPattern = regexp.MustCompile(`^[A-Za-z][A-Za-z0-9._-]*$`)

	slotPattern    = regexp.MustCompile(`^[a-z0-9][a-z0-9._-]*$`)
	versionPattern = regexp.MustCompile(`^(0|[1-9][0-9]*)\.(0|[1-9][0-9]*)\.(0|[1-9][0-9]*)(?:-[0-9A-Za-z.-]+)?(?:\+[0-9A-Za-z.-]+)?$`)
	entryPattern   = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._-]*\.html$`)
	stylePattern   = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._-]*\.css$`)
)

// Validate checks the manifest before the plugin joins the Core registry.
// Invalid plugins are refused so a declaration error never reaches the UI as a
// broken screen.
func (m Manifest) Validate() error {
	if m.APIVersion <= 0 {
		return fmt.Errorf("%w: apiVersion is missing; rebuild the plugin with the current SDK", ErrInvalidManifest)
	}
	if m.APIVersion > SupportedAPIVersion {
		return fmt.Errorf("%w: plugin requires apiVersion %d, but this Playnux supports up to %d", ErrInvalidManifest, m.APIVersion, SupportedAPIVersion)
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
		if strings.TrimSpace(field.Label) == "" {
			return fmt.Errorf("%w: %s has setting %q without a label", ErrInvalidManifest, m.ID, field.Key)
		}
		if !field.Type.Valid() {
			return fmt.Errorf("%w: %s has setting %q with unknown type %q", ErrInvalidManifest, m.ID, field.Key, field.Type)
		}
		if field.Type == SettingSelect && len(field.Options) == 0 {
			return fmt.Errorf("%w: %s has select setting %q without options", ErrInvalidManifest, m.ID, field.Key)
		}
		if field.Type == SettingRange {
			if field.Min >= field.Max {
				return fmt.Errorf("%w: %s has setting %q with invalid range (%d..%d)", ErrInvalidManifest, m.ID, field.Key, field.Min, field.Max)
			}
			if field.Step < 0 {
				return fmt.Errorf("%w: %s has setting %q with a negative step", ErrInvalidManifest, m.ID, field.Key)
			}
		}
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
	case len(m.Slots) > 0:
		return fmt.Errorf("%w: %s is a theme and cannot declare slots", ErrInvalidManifest, m.ID)
	case len(m.DataFields) > 0:
		return fmt.Errorf("%w: %s is a theme and cannot declare data fields", ErrInvalidManifest, m.ID)
	}
	return nil
}
