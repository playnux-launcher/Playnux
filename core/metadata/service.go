package metadata

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strings"
	"sync"
	"time"

	gamemodel "github.com/playnux/core/game"
)

type updateModeKey struct{}
type nameChoiceKey struct{}

// Repository is the small persistence surface needed by metadata enrichment.
type Repository interface {
	GetGame(context.Context, string) (*gamemodel.Game, error)
	UpdateGameDataFields(context.Context, string, map[string]json.RawMessage) error
	StoreMetadata(context.Context, string, string) (*gamemodel.Game, error)
}

// ArtworkDownloader imports artwork supplied by a store's official metadata.
type ArtworkDownloader interface {
	DownloadArtwork(context.Context, string) (string, error)
}

// NameChoice tracks whether a higher-priority source already selected the
// normalized title. It is also shared with the GameDataAPI adapter so provider
// updates follow the same first-source-wins rule.
type NameChoice struct {
	Chosen bool
}

// WithMissingOnlyUpdate annotates provider calls made by the priority fill
// flow. GameDataAPI adapters use the marker to preserve higher-priority data.
func WithMissingOnlyUpdate(ctx context.Context, choice *NameChoice) context.Context {
	ctx = context.WithValue(ctx, updateModeKey{}, ModeMissing)
	return context.WithValue(ctx, nameChoiceKey{}, choice)
}

// IsMissingOnlyUpdate reports whether a provider write belongs to a fill-only
// metadata pass.
func IsMissingOnlyUpdate(ctx context.Context) bool {
	mode, _ := ctx.Value(updateModeKey{}).(string)
	return mode == ModeMissing
}

// NameChoiceFromContext returns the shared name-selection state for a refresh.
func NameChoiceFromContext(ctx context.Context) *NameChoice {
	choice, _ := ctx.Value(nameChoiceKey{}).(*NameChoice)
	return choice
}

// PluginRefresher asks the application/plugin boundary to refresh one source.
// The adapter returns nil when that source is unavailable or has no missing
// fields to provide.
type PluginRefresher func(context.Context, string, string, []string, *NameChoice) error

// Service fills missing metadata in configured source order. It owns the
// domain rules; the application supplies persistence and plugin adapters.
type Service struct {
	repository    Repository
	artwork       ArtworkDownloader
	refresh       PluginRefresher
	lock          sync.Locker
	isLocalSource func(string) bool
}

func NewService(repository Repository, artwork ArtworkDownloader, refresh PluginRefresher, lock sync.Locker) *Service {
	if lock == nil {
		lock = &sync.Mutex{}
	}
	return &Service{repository: repository, artwork: artwork, refresh: refresh, lock: lock}
}

// SetLocalSourcePredicate identifies local providers so historical sync
// snapshots cannot be mistaken for authoritative store metadata.
func (s *Service) SetLocalSourcePredicate(predicate func(string) bool) {
	s.isLocalSource = predicate
}

// EnrichGame applies policy source-by-source. Each lower-priority source sees
// only fields still empty after higher-priority sources have run.
func (s *Service) EnrichGame(ctx context.Context, id string, policy Policy) (result *gamemodel.Game, resultErr error) {
	if s == nil || s.repository == nil {
		return nil, errors.New("metadata service is not configured")
	}
	if policy.Mode != ModeMissing && policy.Mode != ModeReplace {
		return nil, fmt.Errorf("select a valid update rule")
	}

	s.lock.Lock()
	defer s.lock.Unlock()

	game, err := s.repository.GetGame(ctx, id)
	if err != nil {
		return nil, err
	}
	nameChoice := &NameChoice{}
	committed := false
	var restore func() error
	if policy.Mode == ModeReplace {
		encoded, err := encodeGame(game)
		if err != nil {
			return nil, err
		}
		originalFields := make(map[string]json.RawMessage, len(metadataFields))
		for _, key := range metadataFields {
			if value, exists := encoded[key]; exists {
				originalFields[key] = append(json.RawMessage(nil), value...)
			}
		}
		restore = func() error {
			return s.repository.UpdateGameDataFields(context.Background(), id, originalFields)
		}
		defer func() {
			if committed {
				return
			}
			if restoreErr := restore(); restoreErr != nil {
				if resultErr != nil {
					resultErr = errors.Join(resultErr, fmt.Errorf("restore metadata after failed replacement: %w", restoreErr))
				} else {
					resultErr = fmt.Errorf("restore metadata after empty replacement: %w", restoreErr)
				}
			}
		}()
		if err := s.clearMetadataFields(ctx, id); err != nil {
			return nil, err
		}
	}

	for _, source := range policy.Sources {
		game, err = s.repository.GetGame(ctx, id)
		if err != nil {
			return nil, err
		}
		missing, err := MissingFields(game)
		if err != nil {
			return nil, err
		}
		if len(missing) == 0 {
			break
		}
		needed := make(map[string]bool, len(missing))
		for _, key := range missing {
			needed[key] = true
		}

		if source == SourceStore {
			if err := s.fillFromStore(ctx, game, needed, nameChoice); err != nil {
				return nil, err
			}
			continue
		}
		if s.refresh == nil {
			continue
		}
		callCtx, cancel := context.WithTimeout(ctx, 30*time.Second)
		refreshErr := s.refresh(callCtx, source, id, missing, nameChoice)
		cancel()
		if refreshErr != nil {
			if ctx.Err() != nil {
				return nil, ctx.Err()
			}
			// A failed plugin is disabled by the application adapter. Continue
			// through the saved priority so another source can fill the fields.
			continue
		}
	}
	result, resultErr = s.repository.GetGame(ctx, id)
	if resultErr != nil {
		return nil, resultErr
	}
	if restore != nil {
		missing, err := MissingFields(result)
		if err != nil {
			return nil, err
		}
		if len(missing) == len(metadataFields) {
			committed = true
			if err := restore(); err != nil {
				return nil, fmt.Errorf("restore metadata after empty replacement: %w", err)
			}
			return s.repository.GetGame(ctx, id)
		}
	}
	committed = true
	return result, nil
}

var metadataFields = []string{
	"description", "release_date", "release_year", "genres", "tags",
	"developers", "publishers", "critic_score", "community_score", "features",
	"platforms", "trailer_url", "cover_image", "background_image", "logo_image", "icon",
}

func (s *Service) clearMetadataFields(ctx context.Context, id string) error {
	cleared := make(map[string]json.RawMessage, len(metadataFields))
	for _, key := range metadataFields {
		switch key {
		case "release_date", "release_year", "critic_score", "community_score":
			cleared[key] = json.RawMessage("null")
		case "genres", "tags", "developers", "publishers", "features", "platforms":
			cleared[key] = json.RawMessage("[]")
		default:
			cleared[key] = json.RawMessage(`""`)
		}
	}
	return s.repository.UpdateGameDataFields(ctx, id, cleared)
}

func (s *Service) fillFromStore(ctx context.Context, current *gamemodel.Game, missing map[string]bool, nameChoice *NameChoice) error {
	if s.isLocalSource != nil && s.isLocalSource(current.PluginID) {
		return nil
	}
	official, err := s.repository.StoreMetadata(ctx, current.PluginID, current.GameID)
	if err != nil || official == nil {
		return err
	}
	fields, err := OfficialMetadataFields(official)
	if err != nil {
		return err
	}
	for key := range fields {
		if key == "name" || key == "sorting_name" {
			if nameChoice.Chosen || strings.TrimSpace(official.Name) == "" {
				delete(fields, key)
			}
			continue
		}
		if !missing[key] {
			delete(fields, key)
		}
	}
	if err := s.importStoreArtwork(ctx, fields); err != nil {
		return err
	}
	if len(fields) == 0 {
		return nil
	}
	if err := s.repository.UpdateGameDataFields(ctx, current.ID, fields); err != nil {
		return err
	}
	if _, hasName := fields["name"]; hasName {
		nameChoice.Chosen = true
	}
	return nil
}

func (s *Service) importStoreArtwork(ctx context.Context, fields map[string]json.RawMessage) error {
	for _, key := range []string{"cover_image", "background_image", "logo_image", "icon"} {
		raw := fields[key]
		if !FieldPresent(raw) {
			continue
		}
		var source string
		if err := json.Unmarshal(raw, &source); err != nil {
			return fmt.Errorf("store artwork field %s: %w", key, err)
		}
		if strings.HasPrefix(source, "/artwork/") || strings.HasPrefix(source, "data:image/") {
			continue
		}
		if s.artwork == nil {
			return errors.New("artwork downloader is not configured")
		}
		path, err := s.artwork.DownloadArtwork(ctx, source)
		if err != nil {
			return fmt.Errorf("download store artwork field %s: %w", key, err)
		}
		fields[key], err = json.Marshal(path)
		if err != nil {
			return err
		}
	}
	return nil
}

// MissingFields returns metadata-owned fields which a source can still fill.
func MissingFields(game *gamemodel.Game) ([]string, error) {
	values, err := encodeGame(game)
	if err != nil {
		return nil, err
	}
	missing := make([]string, 0, len(metadataFields))
	for _, key := range metadataFields {
		if !ValuePresent(key, values[key]) {
			missing = append(missing, key)
		}
	}
	return missing, nil
}

// OfficialMetadataFields converts official store metadata into fields eligible
// for enrichment, including the store's normalized name.
func OfficialMetadataFields(game *gamemodel.Game) (map[string]json.RawMessage, error) {
	encoded, err := json.Marshal(game)
	if err != nil {
		return nil, err
	}
	var values map[string]json.RawMessage
	if err := json.Unmarshal(encoded, &values); err != nil {
		return nil, err
	}
	fields := make(map[string]json.RawMessage)
	for _, key := range append(slices.Clone(metadataFields), "name", "sorting_name") {
		if ValuePresent(key, values[key]) {
			fields[key] = values[key]
		}
	}
	if strings.TrimSpace(game.Name) != "" {
		fields["name"], _ = json.Marshal(game.Name)
		fields["sorting_name"], _ = json.Marshal(game.Name)
	}
	return fields, nil
}

func encodeGame(game *gamemodel.Game) (map[string]json.RawMessage, error) {
	encoded, err := json.Marshal(game)
	if err != nil {
		return nil, err
	}
	fields := make(map[string]json.RawMessage)
	if err := json.Unmarshal(encoded, &fields); err != nil {
		return nil, err
	}
	return fields, nil
}

// FieldPresent reports whether a raw JSON value contains meaningful data.
func FieldPresent(raw json.RawMessage) bool {
	if len(raw) == 0 || string(raw) == "null" {
		return false
	}
	var value any
	if json.Unmarshal(raw, &value) != nil {
		return false
	}
	switch item := value.(type) {
	case string:
		return strings.TrimSpace(item) != ""
	case []any:
		return len(item) > 0
	case map[string]any:
		return len(item) > 0
	default:
		return true
	}
}

// ValuePresent treats nonpositive release years as absent.
func ValuePresent(key string, raw json.RawMessage) bool {
	if !FieldPresent(raw) {
		return false
	}
	if key == "release_year" {
		var year int
		if json.Unmarshal(raw, &year) == nil && year <= 0 {
			return false
		}
	}
	return true
}
