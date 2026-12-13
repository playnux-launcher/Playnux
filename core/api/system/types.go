// Package system contains the request and response types exposed by the native
// System UI. It is independent of Wails and application composition.
package system

import (
	"context"
	emutypes "github.com/playnux/core/emulation/types"
	"github.com/playnux/core/game"
	coreplugins "github.com/playnux/core/plugins"
	pluginapi "github.com/playnux/core/plugins/api"
	coreSettings "github.com/playnux/core/settings"
)

type ApplicationStatus struct {
	Name      string `json:"name"`
	Installed bool   `json:"installed"`
}

type StoreInfo struct {
	ID                     string              `json:"id"`
	Name                   string              `json:"name"`
	Connected              bool                `json:"connected"`
	Clients                []ApplicationStatus `json:"clients"`
	APIKeySaved            bool                `json:"api_key_saved"`
	AccountID              string              `json:"account_id,omitempty"`
	LoginUnavailableReason string              `json:"login_unavailable_reason,omitempty"`
}

type LibrarySettings struct {
	Unify    bool     `json:"unify"`
	Priority []string `json:"priority"`
}

type LocalApp struct {
	ID         string `json:"id"`
	Executable string `json:"executable"`
	Name       string `json:"name"`
	Source     string `json:"source"`
	Icon       string `json:"icon"`
	Added      bool   `json:"added"`
	Running    bool   `json:"running"`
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
	CandidateIDs []string         `json:"candidate_ids,omitempty"`
	Manual       *ManualGameInput `json:"manual,omitempty"`
}

type GameEdit struct {
	Name            string   `json:"name"`
	Description     string   `json:"description"`
	ReleaseDate     string   `json:"release_date"`
	PlaytimeSeconds *uint64  `json:"playtime_seconds"`
	LastActivity    *string  `json:"last_activity"`
	Version         string   `json:"version"`
	Genres          []string `json:"genres"`
	Developers      []string `json:"developers"`
	Publishers      []string `json:"publishers"`
	Platforms       []string `json:"platforms"`
	Tags            []string `json:"tags"`
	Categories      []string `json:"categories"`
	Features        []string `json:"features"`
	CriticScore     *int     `json:"critic_score"`
	CommunityScore  *int     `json:"community_score"`
	UserScore       *int     `json:"user_score"`
	TrailerURL      string   `json:"trailer_url"`
}

type MetadataPolicy struct {
	Automatic bool     `json:"automatic"`
	Sources   []string `json:"sources"`
	Mode      string   `json:"mode"`
}

type MetadataSettings struct {
	Policy      MetadataPolicy  `json:"policy"`
	IGDB        bool            `json:"igdb"`
	SteamGridDB bool            `json:"steamgriddb"`
	SavedKeys   map[string]bool `json:"saved_keys"`
}

type PluginSettings struct {
	Plugin     pluginapi.Manifest `json:"plugin"`
	Values     map[string]string  `json:"values,omitempty"`
	Saved      map[string]bool    `json:"saved,omitempty"`
	Configured bool               `json:"configured"`
}

type CatalogItem struct {
	ID               string `json:"id"`
	Name             string `json:"name"`
	Category         string `json:"category"`
	Description      string `json:"description,omitempty"`
	Author           string `json:"author,omitempty"`
	Repository       string `json:"repository,omitempty"`
	Homepage         string `json:"homepage,omitempty"`
	Icon             string `json:"icon,omitempty"`
	Updated          string `json:"updated,omitempty"`
	Version          string `json:"version"`
	Installed        bool   `json:"installed"`
	InstalledVersion string `json:"installed_version,omitempty"`
	UpdateAvailable  bool   `json:"update_available"`
	ReviewStatus     string `json:"review_status,omitempty"`
	ReviewVersion    string `json:"review_version,omitempty"`
}

type PluginCatalog struct {
	Items   []CatalogItem `json:"items"`
	Warning string        `json:"warning,omitempty"`
}

type PluginFailure = coreplugins.Failure

type SteamAppCandidate struct {
	AppID string `json:"app_id"`
	Name  string `json:"name"`
	Image string `json:"image"`
}

type GamePluginProperty struct {
	PluginID    string `json:"plugin_id"`
	PluginName  string `json:"plugin_name"`
	Key         string `json:"key"`
	Label       string `json:"label"`
	Type        string `json:"type"`
	Tab         string `json:"tab"`
	Description string `json:"description,omitempty"`
	Value       any    `json:"value,omitempty"`
}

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

type GameRuntime struct {
	Configured string `json:"configured"`
	Automatic  string `json:"automatic"`
	Running    string `json:"running"`
	LastUsed   string `json:"last_used,omitempty"`
}

type UISettings = coreSettings.UI
type EmulatorDefinition = emutypes.EmulatorDefinition
type CustomEmulator = emutypes.CustomEmulator

type Game = game.Game

// PickOneHandler bridges plugin choices to the System UI.
type PickOneHandler func(context.Context, pluginapi.PickMode, []pluginapi.PickOption) (pluginapi.PickOption, error)
