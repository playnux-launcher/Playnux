// Package metadata enriches games with information and artwork provided by
// plugins. The Core knows only the pluginapi.MetadataPlugin contract: no source
// is imported here, and disabled sources simply are not queried.
package metadata

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/playnux/core/models"
	"github.com/playnux/core/pluginapi"
)

// ErrNotFound indicates that the search found no matching game.
var ErrNotFound = errors.New("game not found in metadata provider")

// Info represents the rich metadata found by name. It is the format returned by
// the provider clients; the Core converts it to pluginapi.Metadata.
type Info struct {
	Description    string
	ReleaseDate    *time.Time
	Genres         []string
	Tags           []string
	Developers     []string
	Publishers     []string
	CriticScore    *int
	CommunityScore *int
	Features       []string
	Platforms      []string
	TrailerURL     string
}

// Artwork holds the vertical and horizontal images plus the transparent logo.
type Artwork struct {
	Cover      string
	Background string
	Logo       string
	Icon       string
}

type InfoProvider interface {
	Lookup(ctx context.Context, name string) (*Info, error)
}

type ArtworkProvider interface {
	Lookup(ctx context.Context, name string) (*Artwork, error)
}

// Service combines the registered sources. The order is the plugins' registration
// order and defines the interface's default priority.
type Service struct {
	Plugins          []pluginapi.MetadataPlugin
	OnPluginFailure  func(pluginID, pluginName string, err error)
	IsPluginDisabled func(pluginID string) bool
}

func (s *Service) pluginDisabled(plugin pluginapi.MetadataPlugin) bool {
	return s != nil && s.IsPluginDisabled != nil && plugin != nil && s.IsPluginDisabled(plugin.Manifest().ID)
}

func safeLookup(ctx context.Context, plugin pluginapi.MetadataPlugin, name string) (value *pluginapi.Metadata, err error) {
	defer func() {
		if recovered := recover(); recovered != nil {
			err = fmt.Errorf("plugin panic: %v", recovered)
		}
	}()
	return plugin.Lookup(ctx, name)
}

func (s *Service) pluginFailed(plugin pluginapi.MetadataPlugin, err error) {
	if s != nil && s.OnPluginFailure != nil && plugin != nil {
		s.OnPluginFailure(plugin.Manifest().ID, plugin.Manifest().Name, err)
	}
}

// Configured reports whether at least one source has enough credentials.
func (s *Service) Configured() bool {
	if s == nil {
		return false
	}
	for _, plugin := range s.Plugins {
		if plugin != nil && plugin.Configured() {
			return true
		}
	}
	return false
}

// ConfiguredCapability reports whether a configured source declares the
// capability, such as CapabilityInfo for text and CapabilityArtwork for images.
func (s *Service) ConfiguredCapability(capability pluginapi.Capability) bool {
	if s == nil {
		return false
	}
	for _, plugin := range s.Plugins {
		if plugin == nil || !plugin.Configured() {
			continue
		}
		for _, declared := range plugin.Manifest().Capabilities {
			if declared == capability {
				return true
			}
		}
	}
	return false
}

// Sources lists the accepted priority sources: the store and the registered
// metadata plugins, in registration order.
func (s *Service) Sources() []string {
	sources := []string{SourceStore}
	if s == nil {
		return sources
	}
	for _, plugin := range s.Plugins {
		if plugin != nil {
			sources = append(sources, plugin.Manifest().ID)
		}
	}
	return sources
}

// Enrich applies to the game everything that is still empty. If one provider
// fails but another answers, the partial result is kept and the error is ignored;
// an error is returned only when no source managed to contribute.
func (s *Service) Enrich(ctx context.Context, game *models.Game) error {
	return s.EnrichFields(ctx, game, nil)
}

// EnrichFields applies only the fields enabled by the policy. A nil policy keeps
// the previous behavior (fill in only what is empty).
func (s *Service) EnrichFields(ctx context.Context, game *models.Game, policy map[string]string) error {
	if s == nil || game == nil {
		return fmt.Errorf("metadata: invalid game")
	}
	pending := pendingFields(game, policy)
	if len(pending) == 0 {
		return nil
	}
	if !s.canServe(pending) {
		return fmt.Errorf("metadata: configure IGDB_CLIENT_ID/IGDB_CLIENT_SECRET and STEAMGRIDDB_API_KEY")
	}

	applied, failures := s.enrichPlugins(ctx, game, pending)
	if !applied {
		if len(failures) == 0 {
			return ErrNotFound
		}
		return errors.Join(failures...)
	}
	return nil
}

// EnrichPrioritized takes each value from the first selected source that has it.
func (s *Service) EnrichPrioritized(ctx context.Context, game, official *models.Game, sources []string, mode string) error {
	if s == nil || game == nil {
		return fmt.Errorf("metadata: invalid game")
	}
	pending := pendingFieldsForMode(game, mode)
	if len(pending) == 0 {
		return nil
	}

	var failures []error
	applied := false
	for _, source := range sources {
		if len(pending) == 0 {
			break
		}
		if source == SourceStore {
			if official == nil {
				continue
			}
			// The store snapshot can contain the same raw ROM filename as the
			// imported game. Give metadata providers a chance to resolve it first.
			namePending := pending["name"]
			delete(pending, "name")
			applied = applyFields(game, official, pending) || applied
			if namePending {
				pending["name"] = true
			}
			continue
		}
		plugin := s.pluginByID(source)
		if plugin == nil || s.pluginDisabled(plugin) || !plugin.Configured() || !hasPending(plugin.Fields(), pending) {
			continue
		}
		meta, err := safeLookup(ctx, plugin, game.Name)
		if err != nil {
			s.pluginFailed(plugin, err)
			failures = append(failures, err)
			continue
		}
		if meta != nil {
			applied = applyMetadata(game, meta, plugin.Fields(), pending) || applied
		}
	}
	// If no metadata source found a canonical title, retain the store's official
	// name as the last fallback when the store was selected.
	if pending["name"] && official != nil && strings.TrimSpace(official.Name) != "" &&
		containsSource(sources, SourceStore) {
		game.Name = official.Name
		game.SortingName = official.Name
		delete(pending, "name")
		applied = true
	}
	if !applied && len(failures) > 0 {
		return errors.Join(failures...)
	}
	return nil
}

// SearchArtwork searches for artwork in the first configured picker, limiting the
// list shown by the interface.
func (s *Service) SearchArtwork(ctx context.Context, query, field string) ([]WebImage, error) {
	plugin, picker := s.artworkProvider()
	if picker == nil {
		return nil, fmt.Errorf("add the key in Settings → SteamGridDB")
	}
	items, err := safeSearchImages(ctx, picker, query, field)
	if err != nil {
		s.pluginFailed(plugin, err)
		return nil, err
	}
	results := make([]WebImage, 0, 24)
	for _, item := range items {
		if len(results) == 24 {
			break
		}
		results = append(results, WebImage{URL: item.URL, Thumbnail: item.Thumbnail, Width: item.Width, Height: item.Height})
	}
	return results, nil
}

// LookupArtwork finds the best artwork for a field in the configured picker.
func (s *Service) LookupArtwork(ctx context.Context, name, field string) (string, error) {
	plugin, picker := s.artworkProvider()
	if picker == nil {
		return "", fmt.Errorf("add the key in Settings → SteamGridDB")
	}
	image, err := safeLookupImage(ctx, picker, name, field)
	if err != nil {
		s.pluginFailed(plugin, err)
	}
	return image, err
}

func (s *Service) artworkProvider() (pluginapi.MetadataPlugin, pluginapi.ArtworkPicker) {
	if s == nil {
		return nil, nil
	}
	for _, plugin := range s.Plugins {
		if plugin == nil || s.pluginDisabled(plugin) || !plugin.Configured() {
			continue
		}
		if picker, ok := plugin.(pluginapi.ArtworkPicker); ok {
			return plugin, picker
		}
	}
	return nil, nil
}

func safeSearchImages(ctx context.Context, picker pluginapi.ArtworkPicker, name, field string) (items []pluginapi.ArtworkImage, err error) {
	defer func() {
		if recovered := recover(); recovered != nil {
			err = fmt.Errorf("plugin panic: %v", recovered)
		}
	}()
	return picker.SearchImages(ctx, name, field)
}

func safeLookupImage(ctx context.Context, picker pluginapi.ArtworkPicker, name, field string) (image string, err error) {
	defer func() {
		if recovered := recover(); recovered != nil {
			err = fmt.Errorf("plugin panic: %v", recovered)
		}
	}()
	return picker.LookupImage(ctx, name, field)
}

func (s *Service) pluginByID(id string) pluginapi.MetadataPlugin {
	for _, plugin := range s.Plugins {
		if plugin != nil && plugin.Manifest().ID == id {
			return plugin
		}
	}
	return nil
}

func containsSource(sources []string, source string) bool {
	for _, candidate := range sources {
		if candidate == source {
			return true
		}
	}
	return false
}

func (s *Service) canServe(pending map[string]bool) bool {
	for _, plugin := range s.Plugins {
		if plugin != nil && plugin.Configured() && hasPending(plugin.Fields(), pending) {
			return true
		}
	}
	return false
}

func (s *Service) enrichPlugins(ctx context.Context, game *models.Game, pending map[string]bool) (bool, []error) {
	applied := false
	var failures []error
	for _, plugin := range s.Plugins {
		if plugin == nil || s.pluginDisabled(plugin) || !plugin.Configured() || !hasPending(plugin.Fields(), pending) {
			continue
		}
		meta, err := safeLookup(ctx, plugin, game.Name)
		if err != nil {
			s.pluginFailed(plugin, err)
			failures = append(failures, err)
			continue
		}
		if meta == nil {
			continue
		}
		applied = applyMetadata(game, meta, plugin.Fields(), pending) || applied
	}
	return applied, failures
}

// hasPending reports whether any of the fields declared by the plugin is still missing.
func hasPending(fields []string, pending map[string]bool) bool {
	for _, id := range fields {
		if pending[id] {
			return true
		}
	}
	return false
}

// pendingFields works out which fields the policy allows filling in.
func pendingFields(game *models.Game, policy map[string]string) map[string]bool {
	pending := make(map[string]bool, len(Fields))
	for _, field := range Fields {
		if field.ID == "name" {
			pending[field.ID] = true
			continue
		}
		if policy == nil {
			if !field.present(game) {
				pending[field.ID] = true
			}
			continue
		}
		switch policy[field.ID] {
		case ModeReplace:
			pending[field.ID] = true
		case ModeMissing:
			if !field.present(game) {
				pending[field.ID] = true
			}
		}
	}
	return pending
}

func pendingFieldsForMode(game *models.Game, mode string) map[string]bool {
	pending := make(map[string]bool, len(Fields))
	for _, field := range Fields {
		if field.ID == "name" || mode == ModeReplace || !field.present(game) {
			pending[field.ID] = true
		}
	}
	return pending
}

// applyFields copies the pending fields from src and reports whether anything changed.
func applyFields(game, src *models.Game, pending map[string]bool) bool {
	applied := false
	for _, field := range Fields {
		if pending[field.ID] && field.present(src) {
			field.restore(game, src)
			delete(pending, field.ID)
			applied = true
		}
	}
	return applied
}

// applyMetadata converts the plugin result and copies only the fields it
// declared and that are still pending.
func applyMetadata(game *models.Game, meta *pluginapi.Metadata, declared []string, pending map[string]bool) bool {
	update := gameFromMetadata(meta)
	applied := false
	for _, id := range declared {
		if !pending[id] {
			continue
		}
		field := fieldByID(id)
		if field == nil || !field.present(update) {
			continue
		}
		field.restore(game, update)
		delete(pending, id)
		applied = true
	}
	return applied
}

func gameFromMetadata(meta *pluginapi.Metadata) *models.Game {
	game := &models.Game{
		Name:            strings.TrimSpace(meta.Name),
		Description:     strings.TrimSpace(meta.Description),
		Genres:          meta.Genres,
		Tags:            meta.Tags,
		Developers:      meta.Developers,
		Publishers:      meta.Publishers,
		CriticScore:     meta.CriticScore,
		CommunityScore:  meta.CommunityScore,
		Features:        meta.Features,
		Platforms:       meta.Platforms,
		TrailerURL:      meta.TrailerURL,
		CoverImage:      meta.Cover,
		BackgroundImage: meta.Background,
		LogoImage:       meta.Logo,
		Icon:            meta.Icon,
	}
	if meta.ReleaseDate != nil {
		release := *meta.ReleaseDate
		game.ReleaseDate = &release
		game.ReleaseYear = release.Year()
	}
	return game
}
