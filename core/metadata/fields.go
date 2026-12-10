package metadata

import "github.com/playnux/core/models"

// Field is a models.Game field that a plugin can fill in. The IDs form the fixed
// catalog declared by pluginapi.MetadataPlugin.Fields.
type Field struct {
	ID      string `json:"id"`
	Label   string `json:"label"`
	present func(*models.Game) bool
	restore func(dst, src *models.Game)
}

var Fields = []Field{
	{"name", "Name", func(g *models.Game) bool { return g.Name != "" }, func(d, s *models.Game) { d.Name, d.SortingName = s.Name, s.Name }},
	{"description", "Description", func(g *models.Game) bool { return g.Description != "" }, func(d, s *models.Game) { d.Description = s.Description }},
	{"release_date", "Release date", func(g *models.Game) bool { return g.ReleaseDate != nil || g.ReleaseYear > 0 }, func(d, s *models.Game) { d.ReleaseDate, d.ReleaseYear = s.ReleaseDate, s.ReleaseYear }},
	{"genres", "Genres", func(g *models.Game) bool { return len(g.Genres) > 0 }, func(d, s *models.Game) { d.Genres = s.Genres }},
	{"developers", "Developers", func(g *models.Game) bool { return len(g.Developers) > 0 }, func(d, s *models.Game) { d.Developers = s.Developers }},
	{"publishers", "Publishers", func(g *models.Game) bool { return len(g.Publishers) > 0 }, func(d, s *models.Game) { d.Publishers = s.Publishers }},
	{"critic_score", "Critic score", func(g *models.Game) bool { return g.CriticScore != nil }, func(d, s *models.Game) { d.CriticScore = s.CriticScore }},
	{"community_score", "Community score", func(g *models.Game) bool { return g.CommunityScore != nil }, func(d, s *models.Game) { d.CommunityScore = s.CommunityScore }},
	{"tags", "Tags", func(g *models.Game) bool { return len(g.Tags) > 0 }, func(d, s *models.Game) { d.Tags = s.Tags }},
	{"features", "Game modes and features", func(g *models.Game) bool { return len(g.Features) > 0 }, func(d, s *models.Game) { d.Features = s.Features }},
	{"platforms", "Platforms", func(g *models.Game) bool { return len(g.Platforms) > 0 }, func(d, s *models.Game) { d.Platforms = s.Platforms }},
	{"icon", "Icon", func(g *models.Game) bool { return g.Icon != "" }, func(d, s *models.Game) { d.Icon = s.Icon }},
	{"trailer", "Trailer", func(g *models.Game) bool { return g.TrailerURL != "" }, func(d, s *models.Game) { d.TrailerURL = s.TrailerURL }},
	{"cover", "Cover", func(g *models.Game) bool { return g.CoverImage != "" }, func(d, s *models.Game) { d.CoverImage = s.CoverImage }},
	{"background", "Background image", func(g *models.Game) bool { return g.BackgroundImage != "" }, func(d, s *models.Game) { d.BackgroundImage = s.BackgroundImage }},
	{"logo", "Logo", func(g *models.Game) bool { return g.LogoImage != "" }, func(d, s *models.Game) { d.LogoImage = s.LogoImage }},
}

func fieldByID(id string) *Field {
	for i := range Fields {
		if Fields[i].ID == id {
			return &Fields[i]
		}
	}
	return nil
}
