package library

import (
	"context"

	store "github.com/playnux/core/sources/contracts"
)

func (s *Service) Clear(ctx context.Context) error {
	if err := s.db.ClearLibrary(ctx); err != nil {
		return err
	}
	if local, sourceID := s.localLibrary(); local != nil {
		// Clear only the selection that controls which local apps are imported.
		// Providers own its persisted representation; do not clear unrelated
		// source configuration (for example emulator folders or profiles).
		if resetter, ok := s.providers[sourceID].(store.LibrarySelectionResetter); ok {
			if err := resetter.ClearLibrarySelection(ctx); err != nil {
				return err
			}
		}
		if err := s.saveSelection(ctx, nil); err != nil {
			return err
		}
		local.SetSelection(nil)
	}
	return nil
}
