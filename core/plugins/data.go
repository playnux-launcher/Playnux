package plugins

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/playnux/core/database"
	gamemodel "github.com/playnux/core/game"
	"github.com/playnux/core/plugins/api"
)

var ErrInvalidGameData = errors.New("invalid game data")

type GameDataStore interface {
	GetGame(context.Context, string) (*gamemodel.Game, error)
	GetPluginData(context.Context, string, string, string, string) ([]byte, error)
	PluginGameData(context.Context, string, string) (database.PluginGameDataRecord, error)
	PluginGameDataForGame(context.Context, string) (map[string]database.PluginGameDataRecord, error)
	SavePluginGameData(context.Context, string, string, map[string]json.RawMessage, time.Time, *time.Time) error
}

type Data struct {
	Store    GameDataStore
	Registry GameDataRegistry
}

// GameDataRegistry exposes the manifests needed to merge only explicitly
// declared game properties into the plugin game-data view.
type GameDataRegistry interface {
	Registry
	All() []pluginapi.Plugin
}

// Get returns the persisted game fields and plugin namespaces. A namespace of
// "game" returns only core game fields; another namespace returns that plugin's
// fields. No namespace returns the complete snapshot.
func (d Data) Get(ctx context.Context, gameID string, namespace ...string) (pluginapi.GameData, error) {
	if len(namespace) > 1 {
		return pluginapi.GameData{}, fmt.Errorf("%w: pass at most one namespace", ErrInvalidGameData)
	}
	game, err := d.Store.GetGame(ctx, gameID)
	if err != nil {
		return pluginapi.GameData{}, err
	}
	view := pluginapi.GameData{Plugins: make(map[string]pluginapi.PluginGameData)}
	if len(namespace) == 1 && namespace[0] == "game" {
		view.Game, err = EncodeGame(game)
		return view, err
	}
	if len(namespace) == 1 {
		ns := strings.TrimSpace(namespace[0])
		if ns == "" {
			return pluginapi.GameData{}, fmt.Errorf("%w: namespace is empty", ErrInvalidGameData)
		}
		stored, err := d.Store.PluginGameData(ctx, ns, gameID)
		if err != nil && !errors.Is(err, database.ErrPluginDataNotFound) {
			return pluginapi.GameData{}, err
		}
		if err == nil {
			view.Plugins[ns] = d.publicData(ns, stored)
		}
		if err := d.mergeGameProperties(ctx, gameID, ns, view.Plugins); err != nil {
			return pluginapi.GameData{}, err
		}
		return view, nil
	}
	view.Game, err = EncodeGame(game)
	if err != nil {
		return pluginapi.GameData{}, err
	}
	stored, err := d.Store.PluginGameDataForGame(ctx, gameID)
	if err != nil {
		return pluginapi.GameData{}, err
	}
	for id, record := range stored {
		view.Plugins[id] = d.publicData(id, record)
	}
	if err := d.mergeGameProperties(ctx, gameID, "", view.Plugins); err != nil {
		return pluginapi.GameData{}, err
	}
	return view, nil
}

// mergeGameProperties adds only fields declared in each plugin's manifest.
// Plugin settings, credentials, and undeclared key/value data stay private to
// their owning APIs and never enter the shared game snapshot.
func (d Data) mergeGameProperties(ctx context.Context, gameID, namespace string, groups map[string]pluginapi.PluginGameData) error {
	if d.Registry == nil {
		return nil
	}
	for _, plugin := range d.Registry.All() {
		manifest := plugin.Manifest()
		if namespace != "" && namespace != manifest.ID {
			continue
		}
		for _, property := range manifest.GameProperties {
			value, err := d.Store.GetPluginData(ctx, manifest.ID, "game", gameID, property.Key)
			if errors.Is(err, database.ErrPluginDataNotFound) {
				continue
			}
			if err != nil {
				return fmt.Errorf("read game property %s.%s: %w", manifest.ID, property.Key, err)
			}
			group, ok := groups[manifest.ID]
			if !ok {
				group = d.emptyPublicData(manifest)
			}
			if _, exists := group.Fields[property.Key]; exists {
				// Values written through AddGameData are canonical. A legacy
				// value in plugin_data is only a fallback during migration.
				continue
			}
			if group.Fields == nil {
				group.Fields = make(map[string]json.RawMessage)
			}
			group.Fields[property.Key] = append(json.RawMessage(nil), value...)
			groups[manifest.ID] = group
		}
	}
	return nil
}

func (d Data) emptyPublicData(manifest pluginapi.Manifest) pluginapi.PluginGameData {
	group := pluginapi.PluginGameData{Name: manifest.Name}
	group.Definition = append(group.Definition, manifest.DataFields...)
	for _, property := range manifest.GameProperties {
		group.Definition = append(group.Definition, pluginapi.PluginDataField{
			Key: property.Key, Entity: pluginapi.EntityGame, Label: property.Label,
			Type: pluginapi.ValueType(property.Type),
		})
	}
	return group
}

func (d Data) publicData(id string, record database.PluginGameDataRecord) pluginapi.PluginGameData {
	group := pluginapi.PluginGameData{Name: id, Fields: record.Fields, CheckedAt: record.CheckedAt, ExpiresAt: record.ExpiresAt}
	if d.Registry != nil {
		if registered, ok := d.Registry.Get(id); ok {
			manifest := registered.Manifest()
			group.Name = manifest.Name
			group.Definition = append(group.Definition, manifest.DataFields...)
			for _, property := range manifest.GameProperties {
				group.Definition = append(group.Definition, pluginapi.PluginDataField{
					Key: property.Key, Entity: pluginapi.EntityGame, Label: property.Label,
					Type: pluginapi.ValueType(property.Type),
				})
			}
		}
	}
	return group
}

func EncodeGame(game *gamemodel.Game) (map[string]json.RawMessage, error) {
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

// Add validates plugin data, delegates core game-field updates to the library/
// metadata boundary, then merges the caller's plugin namespaces into storage.
// A JSON null field resets it: a plugin namespace key is removed, while a
// standard game field is stored as SQL NULL by the update callback. Add returns
// the complete updated view from one read after the writes. The update callback
// owns core game-field rules; plugins package owns the plugin snapshot format
// and persistence.
func (d Data) Add(ctx context.Context, callerID, gameID string, update pluginapi.GameDataUpdate, updateGame func(context.Context, string, map[string]json.RawMessage) error) (pluginapi.GameData, error) {
	if strings.TrimSpace(gameID) == "" {
		return pluginapi.GameData{}, fmt.Errorf("%w: game ID is empty", ErrInvalidGameData)
	}
	if callerID == "" && (len(update.Fields) > 0 || update.ExpiresAt != nil) {
		return pluginapi.GameData{}, fmt.Errorf("%w: plugin fields require an explicit namespace", ErrInvalidGameData)
	}
	pluginUpdates := make(map[string]pluginapi.PluginGameData, len(update.Plugins)+1)
	if len(update.Fields) > 0 || update.ExpiresAt != nil {
		pluginUpdates[callerID] = pluginapi.PluginGameData{Fields: update.Fields, ExpiresAt: update.ExpiresAt}
	}
	for namespace, group := range update.Plugins {
		if strings.TrimSpace(namespace) == "" || namespace == "game" {
			return pluginapi.GameData{}, fmt.Errorf("%w: invalid plugin namespace %q", ErrInvalidGameData, namespace)
		}
		prior := pluginUpdates[namespace]
		if prior.Fields == nil {
			prior.Fields = make(map[string]json.RawMessage)
		}
		for key, value := range group.Fields {
			prior.Fields[key] = append(json.RawMessage(nil), value...)
		}
		if group.ExpiresAt != nil {
			prior.ExpiresAt = group.ExpiresAt
		}
		pluginUpdates[namespace] = prior
	}
	for namespace, group := range pluginUpdates {
		for key, value := range group.Fields {
			if strings.TrimSpace(key) == "" || !json.Valid(value) {
				return pluginapi.GameData{}, fmt.Errorf("%w: invalid field %q in namespace %q", ErrInvalidGameData, key, namespace)
			}
		}
	}
	for key, value := range update.Game {
		if strings.TrimSpace(key) == "" || !json.Valid(value) {
			return pluginapi.GameData{}, fmt.Errorf("%w: invalid game field %q", ErrInvalidGameData, key)
		}
	}
	if len(update.Game) > 0 {
		if updateGame == nil {
			return pluginapi.GameData{}, fmt.Errorf("%w: core game fields are not writable", ErrInvalidGameData)
		}
		if err := updateGame(ctx, gameID, update.Game); err != nil {
			return pluginapi.GameData{}, err
		}
	}
	for namespace, group := range pluginUpdates {
		if group.Fields == nil {
			group.Fields = map[string]json.RawMessage{}
		}
		existing, err := d.Store.PluginGameData(ctx, namespace, gameID)
		if err != nil && !errors.Is(err, database.ErrPluginDataNotFound) {
			return pluginapi.GameData{}, err
		}
		fields := make(map[string]json.RawMessage, len(existing.Fields)+len(group.Fields))
		for key, value := range existing.Fields {
			fields[key] = append(json.RawMessage(nil), value...)
		}
		for key, value := range group.Fields {
			if isJSONNull(value) {
				delete(fields, key)
				continue
			}
			fields[key] = append(json.RawMessage(nil), value...)
		}
		expiresAt := group.ExpiresAt
		if expiresAt == nil && existing.ExpiresAt != nil {
			expiresAt = existing.ExpiresAt
		}
		if err := d.Store.SavePluginGameData(ctx, namespace, gameID, fields, time.Now().UTC(), expiresAt); err != nil {
			return pluginapi.GameData{}, err
		}
	}
	return d.Get(ctx, gameID)
}

func isJSONNull(raw json.RawMessage) bool {
	return strings.TrimSpace(string(raw)) == "null"
}
