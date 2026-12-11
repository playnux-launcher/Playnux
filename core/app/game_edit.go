package app

import (
	"context"
	"fmt"
	"net/url"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/playnux/core/models"
)

// GameEdit is the complete form of the properties General tab. List fields
// arrive as arrays so they do not depend on a specific separator.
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

func (c *App) SaveGameDetails(ctx context.Context, id string, edit GameEdit) (*models.Game, error) {
	game, err := c.db.GetGame(ctx, id)
	if err != nil {
		return nil, err
	}

	name := strings.Join(strings.Fields(edit.Name), " ")
	if name == "" {
		return nil, fmt.Errorf("game name cannot be empty")
	}
	if utf8.RuneCountInString(name) > 300 {
		return nil, fmt.Errorf("game name must be at most 300 characters")
	}
	description := strings.TrimSpace(edit.Description)
	if utf8.RuneCountInString(description) > 20000 {
		return nil, fmt.Errorf("synopsis must be at most 20,000 characters")
	}
	version := strings.TrimSpace(edit.Version)
	if utf8.RuneCountInString(version) > 100 {
		return nil, fmt.Errorf("version must be at most 100 characters")
	}
	trailer := strings.TrimSpace(edit.TrailerURL)
	if trailer != "" {
		parsed, parseErr := url.Parse(trailer)
		if parseErr != nil || (parsed.Scheme != "https" && parsed.Scheme != "http") || parsed.Host == "" || len(trailer) > 500 {
			return nil, fmt.Errorf("provide a valid http(s) trailer URL")
		}
	}

	var release *time.Time
	if value := strings.TrimSpace(edit.ReleaseDate); value != "" {
		parsed, parseErr := time.Parse("2006-01-02", value)
		if parseErr != nil {
			return nil, fmt.Errorf("invalid release date; use YYYY-MM-DD")
		}
		release = &parsed
	}

	game.Name = name
	game.SortingName = name
	game.Description = description
	game.ReleaseDate = release
	if edit.PlaytimeSeconds != nil {
		game.Playtime = *edit.PlaytimeSeconds
	}
	if edit.LastActivity != nil {
		value := strings.TrimSpace(*edit.LastActivity)
		if value == "" {
			game.LastActivity = nil
		} else {
			var parsed time.Time
			var parseErr error
			for _, layout := range []string{time.RFC3339Nano, "2006-01-02T15:04:05", "2006-01-02T15:04"} {
				if layout == time.RFC3339Nano {
					parsed, parseErr = time.Parse(layout, value)
				} else {
					parsed, parseErr = time.ParseInLocation(layout, value, time.Local)
				}
				if parseErr == nil {
					break
				}
			}
			if parseErr != nil {
				return nil, fmt.Errorf("invalid last played date and time")
			}
			game.LastActivity = &parsed
		}
	}
	game.ReleaseYear = 0
	if release != nil {
		game.ReleaseYear = release.Year()
	}
	game.Version = version
	game.TrailerURL = trailer
	game.Genres = cleanEditList(edit.Genres)
	game.Developers = cleanEditList(edit.Developers)
	game.Publishers = cleanEditList(edit.Publishers)
	game.Platforms = cleanEditList(edit.Platforms)
	game.Tags = cleanEditList(edit.Tags)
	game.Categories = cleanEditList(edit.Categories)
	game.Features = cleanEditList(edit.Features)
	game.CriticScore = cleanScore(edit.CriticScore)
	game.CommunityScore = cleanScore(edit.CommunityScore)
	game.UserScore = cleanScore(edit.UserScore)

	if err := c.db.UpdateGameDetails(ctx, game); err != nil {
		return nil, err
	}
	return c.db.GetGame(ctx, id)
}

func cleanEditList(values []string) []string {
	if len(values) > 50 {
		values = values[:50]
	}
	seen := make(map[string]bool)
	result := make([]string, 0, len(values))
	for _, value := range values {
		value = strings.Join(strings.Fields(value), " ")
		if value == "" || utf8.RuneCountInString(value) > 200 {
			continue
		}
		key := strings.ToLower(value)
		if seen[key] {
			continue
		}
		seen[key] = true
		result = append(result, value)
	}
	return result
}

func cleanScore(value *int) *int {
	if value == nil {
		return nil
	}
	score := *value
	if score < 0 || score > 100 {
		return nil
	}
	return &score
}
