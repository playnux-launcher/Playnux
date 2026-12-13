package library

import (
	"context"
	"encoding/json"
	"sort"
	"strings"
)

const (
	unifySetting = "library.unify"
	orderSetting = "library.priority"
)

func (s *Service) Settings() Preferences {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return Preferences{Unify: s.prefs.Unify, Priority: append([]string(nil), s.prefs.Priority...)}
}

func (s *Service) SaveSettings(ctx context.Context, unify bool, priority []string) error {
	priority = cleanPriority(priority, s.defaultPriority())
	rawOrder, err := json.Marshal(priority)
	if err != nil {
		return err
	}
	rawUnify, err := json.Marshal(unify)
	if err != nil {
		return err
	}
	if err := s.db.SetSetting(ctx, orderSetting, string(rawOrder)); err != nil {
		return err
	}
	if err := s.db.SetSetting(ctx, unifySetting, string(rawUnify)); err != nil {
		return err
	}
	s.mu.Lock()
	s.prefs = Preferences{Unify: unify, Priority: priority}
	s.mu.Unlock()
	return nil
}

func (s *Service) loadSettings(ctx context.Context) error {
	prefs := Preferences{Priority: s.defaultPriority()}
	if raw, err := s.db.GetSetting(ctx, unifySetting); err == nil {
		_ = json.Unmarshal([]byte(raw), &prefs.Unify)
	}
	if raw, err := s.db.GetSetting(ctx, orderSetting); err == nil {
		var priority []string
		if json.Unmarshal([]byte(raw), &priority) == nil && len(priority) > 0 {
			prefs.Priority = cleanPriority(priority, s.defaultPriority())
		}
	}
	s.mu.Lock()
	s.prefs = prefs
	s.mu.Unlock()
	return nil
}

func (s *Service) defaultPriority() []string {
	ids := []string{manualSourceID}
	for id := range s.providers {
		ids = append(ids, id)
	}
	sort.Strings(ids[1:])
	return ids
}

func cleanPriority(priority, defaults []string) []string {
	seen := make(map[string]bool)
	result := make([]string, 0, len(priority)+len(defaults))
	for _, id := range priority {
		id = strings.TrimSpace(strings.ToLower(id))
		if id == "" || seen[id] {
			continue
		}
		seen[id] = true
		result = append(result, id)
	}
	for _, id := range defaults {
		if !seen[id] {
			result = append(result, id)
		}
	}
	return result
}
