package app

import (
	"context"
	"github.com/playnux/core/api/system"
	gamemodel "github.com/playnux/core/game"
	"github.com/playnux/core/library"
)

type LibrarySettings = system.LibrarySettings

func (c *App) ClearLibrary(ctx context.Context) error {
	if err := c.libraryService.Clear(ctx); err != nil {
		return err
	}
	return c.emulationService.ClearFolders(ctx)
}

func (c *App) LibrarySettings(context.Context) (LibrarySettings, error) {
	prefs := c.libraryService.Settings()
	return LibrarySettings{Unify: prefs.Unify, Priority: prefs.Priority}, nil
}

func (c *App) SaveLibrarySettings(ctx context.Context, settings LibrarySettings) error {
	return c.libraryService.SaveSettings(ctx, settings.Unify, settings.Priority)
}

func (c *App) CopyGameArtwork(ctx context.Context, targetID, sourceID string) (*gamemodel.Game, error) {
	if _, err := c.libraryService.CopyArtwork(ctx, targetID, sourceID); err != nil {
		return nil, err
	}
	return c.libraryService.GameWithVariants(ctx, targetID)
}

func (c *App) ListGames(ctx context.Context, filter string) ([]*gamemodel.Game, error) {
	return c.libraryService.List(ctx, filter)
}

func (c *App) SearchGames(ctx context.Context, query string) ([]*gamemodel.Game, error) {
	return c.libraryService.Search(ctx, query)
}

func (c *App) GetGame(ctx context.Context, id string) (*gamemodel.Game, error) {
	return c.libraryService.GameWithVariants(ctx, id)
}

func (c *App) RecordGameSession(ctx context.Context, id string, seconds uint64, newSession bool) error {
	return c.libraryService.RecordSession(ctx, id, seconds, newSession)
}

// SetGameFavorite persists the user's favorite flag and returns the updated
// public game record for frontends to refresh their library state.
func (c *App) SetGameFavorite(ctx context.Context, id string, favorite bool) (*gamemodel.Game, error) {
	return c.libraryService.SetFavorite(ctx, id, favorite)
}

// SetGameHidden persists the user's library visibility preference.
func (c *App) SetGameHidden(ctx context.Context, id string, hidden bool) (*gamemodel.Game, error) {
	return c.libraryService.SetHidden(ctx, id, hidden)
}

// HiddenGames returns games hidden from normal library views so users can restore them.
func (c *App) HiddenGames(ctx context.Context) ([]*gamemodel.Game, error) {
	return c.libraryService.HiddenGames(ctx)
}

// GameEdit is retained as an app-level alias for the API-owned edit payload.
type GameEdit = system.GameEdit

func (c *App) SaveGameDetails(ctx context.Context, id string, edit GameEdit) (*gamemodel.Game, error) {
	return c.libraryService.SaveDetails(ctx, id, library.DetailsEdit{
		Name: edit.Name, Description: edit.Description, ReleaseDate: edit.ReleaseDate,
		PlaytimeSeconds: edit.PlaytimeSeconds, LastActivity: edit.LastActivity,
		Version: edit.Version, Genres: edit.Genres, Developers: edit.Developers,
		Publishers: edit.Publishers, Platforms: edit.Platforms, Tags: edit.Tags,
		Categories: edit.Categories, Features: edit.Features, CriticScore: edit.CriticScore,
		CommunityScore: edit.CommunityScore, UserScore: edit.UserScore, TrailerURL: edit.TrailerURL,
	})
}

const manualPluginID = "manual"

// LocalFolders returns the configured DRM-free folders.
func (c *App) LocalFolders() []string {
	return c.libraryService.LocalFolders()
}

// RomFolders returns the extra ROM folders (beyond EmuDeck's defaults).
func (c *App) RomFolders() []string {
	return c.emulationService.Folders()
}

// AddLocalFolder saves a DRM-free folder and syncs the local source.
func (c *App) AddLocalFolder(ctx context.Context, path string) ([]*gamemodel.Game, error) {
	sourceID, err := c.libraryService.AddLocalFolder(ctx, path)
	if err != nil {
		return nil, err
	}
	return c.SyncStore(ctx, sourceID)
}

// RemoveLocalFolder stops scanning a DRM-free folder and refreshes its source.
func (c *App) RemoveLocalFolder(ctx context.Context, path string) ([]*gamemodel.Game, error) {
	sourceID, err := c.libraryService.RemoveLocalFolder(ctx, path)
	if err != nil {
		return nil, err
	}
	return c.SyncStore(ctx, sourceID)
}

// AddRomFolder saves an extra ROM folder and syncs the emulation source.
func (c *App) AddRomFolder(ctx context.Context, path string) ([]*gamemodel.Game, error) {
	sourceID, err := c.emulationService.AddROMSourceFolder(ctx, path)
	if err != nil {
		return nil, err
	}
	return c.SyncStore(ctx, sourceID)
}

// RemoveRomFolder stops scanning an extra ROM folder and refreshes emulation.
func (c *App) RemoveRomFolder(ctx context.Context, path string) ([]*gamemodel.Game, error) {
	sourceID, err := c.emulationService.RemoveROMFolder(ctx, path)
	if err != nil {
		return nil, err
	}
	return c.SyncStore(ctx, sourceID)
}

// loadFolders restores DRM-free folder settings during app startup. ROM folder
// settings are restored by emulation.Service.Load with the other emulator data.
func (c *App) loadFolders(ctx context.Context) error {
	return c.libraryService.LoadLocalFolders(ctx)
}
