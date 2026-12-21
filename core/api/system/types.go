// Package system contains the request and response types exposed by the native
// System UI. It is independent of Wails and application composition.
package system

import (
	"context"
	"github.com/playnux/core/artwork"
	emutypes "github.com/playnux/core/emulation/types"
	"github.com/playnux/core/game"
	coreplugins "github.com/playnux/core/plugins"
	pluginapi "github.com/playnux/core/plugins/api"
)

// ImageSearchHandler presents the System image search and returns candidates.
type ImageSearchHandler func(ctx context.Context, query string, transparent bool) ([]artwork.WebImage, error)

type ApplicationStatus struct {
	Name      string `json:"name"`
	Installed bool   `json:"installed"`
}

type StoreInfo struct {
	ID                      string              `json:"id"`
	Name                    string              `json:"name"`
	Connected               bool                `json:"connected"`
	Local                   bool                `json:"local"`
	SupportsInstalledImport bool                `json:"supports_installed_import"`
	Clients                 []ApplicationStatus `json:"clients"`
	APIKeySaved             bool                `json:"api_key_saved"`
	AccountID               string              `json:"account_id,omitempty"`
	LoginUnavailableReason  string              `json:"login_unavailable_reason,omitempty"`
}

type LaunchMode string

const (
	LaunchModeAutomatic LaunchMode = "automatic"
	LaunchModeCustom    LaunchMode = "custom"
)

type ManualGameInput struct {
	Name             string     `json:"name"`
	Executable       string     `json:"executable"`
	LaunchMode       LaunchMode `json:"launch_mode"`
	Command          string     `json:"command"`
	Arguments        []string   `json:"arguments"`
	WorkingDirectory string     `json:"working_directory"`
}

type AddGameRequest struct {
	Manual *ManualGameInput `json:"manual"`
}

type MetadataPolicy struct {
	Automatic bool     `json:"automatic"`
	Sources   []string `json:"sources"`
	Mode      string   `json:"mode"`
}

// MetadataStatus reports which metadata sources are ready to run. The System
// UI consults it instead of receiving a bare configured flag.
type MetadataStatus struct {
	Configured bool     `json:"configured"`
	Sources    []string `json:"sources"`
}

// Preferences is the persisted user configuration grouped by concern.
type Preferences struct {
	General    GeneralPreferences    `json:"general"`
	Appearance AppearancePreferences `json:"appearance"`
	Library    LibraryPreferences    `json:"library"`
	Theme      *ThemePreferences     `json:"theme,omitempty"`
	Metadata   MetadataPolicy        `json:"metadata"`
	Onboarding OnboardingPreferences `json:"onboarding"`
}

type GeneralPreferences struct {
	Language string `json:"language"`
}

type AppearancePreferences struct {
	Theme             string `json:"theme"`
	BigPictureTheme   string `json:"big_picture_theme"`
	ViewMode          string `json:"view_mode"`
	FontScale         int    `json:"font_scale"`
	GPUAcceleration   bool   `json:"gpu_acceleration"`
	Transitions       bool   `json:"transitions"`
	BackgroundTrailer bool   `json:"background_trailer"`
	BigPictureTrailer bool   `json:"big_picture_trailer"`
}

type LibraryPreferences struct {
	Unify    bool     `json:"unify"`
	Priority []string `json:"priority"`
}

type ThemePreferences struct {
	ID     string         `json:"id"`
	Values map[string]any `json:"values"`
}

type OnboardingPreferences struct {
	Completed bool `json:"completed"`
}

// PreferencesPatch updates only the fields that are set. Theme values merge
// by key; a null value removes that key from the theme's stored values.
type PreferencesPatch struct {
	General    *GeneralPreferencesPatch    `json:"general,omitempty"`
	Appearance *AppearancePreferencesPatch `json:"appearance,omitempty"`
	Library    *LibraryPreferencesPatch    `json:"library,omitempty"`
	Theme      *ThemePreferencesPatch      `json:"theme,omitempty"`
	Metadata   *MetadataPreferencesPatch   `json:"metadata,omitempty"`
	Onboarding *OnboardingPreferencesPatch `json:"onboarding,omitempty"`
}

type GeneralPreferencesPatch struct {
	Language *string `json:"language,omitempty"`
}

type AppearancePreferencesPatch struct {
	Theme             *string `json:"theme,omitempty"`
	BigPictureTheme   *string `json:"big_picture_theme,omitempty"`
	ViewMode          *string `json:"view_mode,omitempty"`
	FontScale         *int    `json:"font_scale,omitempty"`
	GPUAcceleration   *bool   `json:"gpu_acceleration,omitempty"`
	Transitions       *bool   `json:"transitions,omitempty"`
	BackgroundTrailer *bool   `json:"background_trailer,omitempty"`
	BigPictureTrailer *bool   `json:"big_picture_trailer,omitempty"`
}

type LibraryPreferencesPatch struct {
	Unify    *bool     `json:"unify,omitempty"`
	Priority *[]string `json:"priority,omitempty"`
}

type ThemePreferencesPatch struct {
	ID     string         `json:"id"`
	Values map[string]any `json:"values"`
}

type MetadataPreferencesPatch struct {
	Automatic *bool     `json:"automatic,omitempty"`
	Sources   *[]string `json:"sources,omitempty"`
	Mode      *string   `json:"mode,omitempty"`
}

type OnboardingPreferencesPatch struct {
	Completed *bool `json:"completed,omitempty"`
}

type PluginSettings struct {
	Plugin     pluginapi.Manifest `json:"plugin"`
	Values     map[string]string  `json:"values,omitempty"`
	Saved      map[string]bool    `json:"saved,omitempty"`
	Configured bool               `json:"configured"`
}

// PluginSettingsUpdate changes stored settings. Keys in Remove are explicitly
// cleared; omitted fields keep their values. Secret values are never returned.
type PluginSettingsUpdate struct {
	Values map[string]string `json:"values,omitempty"`
	Remove []string          `json:"remove,omitempty"`
}

// PluginInfo unifies loaded manifests, source state and theme metadata. Store
// and theme details never include secrets.
type PluginInfo struct {
	pluginapi.Manifest
	Installed  bool       `json:"installed"`
	Loaded     bool       `json:"loaded"`
	Enabled    bool       `json:"enabled"`
	Configured bool       `json:"configured"`
	Builtin    bool       `json:"builtin,omitempty"`
	Store      *StoreInfo `json:"store,omitempty"`
	Theme      *Theme     `json:"theme,omitempty"`
}

// PluginStatus reports the installed, loaded, enabled state and current failure
// for one plugin.
type PluginStatus struct {
	ID         string         `json:"id"`
	Installed  bool           `json:"installed"`
	Loaded     bool           `json:"loaded"`
	Enabled    bool           `json:"enabled"`
	Configured bool           `json:"configured"`
	Failure    *PluginFailure `json:"failure,omitempty"`
}

const (
	PluginOriginCatalog = "catalog"
	PluginOriginPackage = "package"
)

// PluginInstallRequest makes the install origin explicit: a catalog entry ID or
// a local package path.
type PluginInstallRequest struct {
	Origin string `json:"origin"`
	ID     string `json:"id,omitempty"`
	Path   string `json:"path,omitempty"`
}

// Notification consolidates plugin failures and catalog warnings for the UI.
type Notification struct {
	ID        string `json:"id"`
	Kind      string `json:"kind"`
	PluginID  string `json:"plugin_id,omitempty"`
	Name      string `json:"name,omitempty"`
	Message   string `json:"message"`
	CanEnable bool   `json:"can_enable,omitempty"`
}

type CatalogItem struct {
	ID                       string `json:"id"`
	Name                     string `json:"name"`
	Category                 string `json:"category"`
	Description              string `json:"description,omitempty"`
	ReadmeURL                string `json:"readme_url,omitempty"`
	Author                   string `json:"author,omitempty"`
	Repository               string `json:"repository,omitempty"`
	Homepage                 string `json:"homepage,omitempty"`
	Icon                     string `json:"icon,omitempty"`
	Updated                  string `json:"updated,omitempty"`
	Version                  string `json:"version"`
	Installed                bool   `json:"installed"`
	InstalledVersion         string `json:"installed_version,omitempty"`
	InstalledAPIVersion      int    `json:"installed_api_version,omitempty"`
	InstalledAPIMinorVersion int    `json:"installed_api_minor_version,omitempty"`
	Incompatible             bool   `json:"incompatible,omitempty"`
	UpdateAvailable          bool   `json:"update_available"`
	ReviewStatus             string `json:"review_status,omitempty"`
	ReviewVersion            string `json:"review_version,omitempty"`
}

type PluginCatalog struct {
	Items   []CatalogItem `json:"items"`
	Warning string        `json:"warning,omitempty"`
}

type PluginReadme struct {
	Markdown string `json:"markdown"`
	BaseURL  string `json:"base_url"`
}

type PluginFailure = coreplugins.Failure

type Theme struct {
	ID          string `json:"id"`
	Name        string `json:"name"`
	Version     string `json:"version,omitempty"`
	Description string `json:"description,omitempty"`
	Surface     string `json:"surface"`
	Entry       string `json:"entry,omitempty"`
	Stylesheet  string `json:"stylesheet,omitempty"`
	Builtin     bool   `json:"builtin"`
}

type EmulatorDefinition = emutypes.EmulatorDefinition
type CustomEmulator = emutypes.CustomEmulator

type Game = game.Game

// PickOneHandler bridges plugin choices to the System UI.
type PickOneHandler func(context.Context, pluginapi.PickMode, []pluginapi.PickOption) (pluginapi.PickOption, error)
