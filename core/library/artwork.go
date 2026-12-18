package library

import (
	"context"
	"strings"

	gamemodel "github.com/playnux/core/game"
)

func (s *Service) CopyArtwork(ctx context.Context, targetID, sourceID string) (*gamemodel.Game, error) {
	if targetID == sourceID {
		return s.GetGame(ctx, targetID)
	}
	source, err := s.db.GetGame(ctx, sourceID)
	if err != nil {
		return nil, err
	}
	for field, image := range map[string]string{"icon": source.Icon, "cover": source.CoverImage, "background": source.BackgroundImage, "logo": source.LogoImage} {
		if strings.TrimSpace(image) == "" {
			continue
		}
		if err := s.db.SetGameArtwork(ctx, targetID, field, image); err != nil {
			return nil, err
		}
	}
	return s.db.GetGame(ctx, targetID)
}
