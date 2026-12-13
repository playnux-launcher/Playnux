package library

import "context"

func (s *Service) Clear(ctx context.Context) error {
	if err := s.db.ClearLibrary(ctx); err != nil {
		return err
	}
	if local, _ := s.localLibrary(); local != nil {
		if err := saveFolders(ctx, s.db, localFolders, nil); err != nil {
			return err
		}
		local.SetFolders(nil)
		if err := s.saveSelection(ctx, nil); err != nil {
			return err
		}
		local.SetSelection(nil)
	}
	return nil
}
