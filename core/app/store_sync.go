package app

import (
	"context"
	"encoding/json"
	"sort"

	"github.com/playnux/core/models"
	"github.com/playnux/core/store"
)

const settingLibrarySyncPrefix = "library.synced."

// rememberSyncedLibrary saves the IDs from the last full sync of a store that
// declares one. The library filter uses this set without knowing the store ID.
func (c *App) rememberSyncedLibrary(ctx context.Context, storeID string, games []*models.Game, syncErr error) ([]*models.Game, error) {
	if syncErr != nil {
		return games, syncErr
	}
	provider, ok := c.providers[storeID]
	if !ok {
		return games, nil
	}
	if _, ok := provider.(store.FullLibraryProvider); !ok {
		return games, nil
	}
	synced := make(map[string]bool, len(games))
	for _, game := range games {
		synced[game.GameID] = true
	}
	raw, err := json.Marshal(synced)
	if err != nil {
		return games, err
	}
	return games, c.db.SetSetting(ctx, settingLibrarySyncPrefix+storeID, string(raw))
}

func (c *App) SyncStore(ctx context.Context, storeID string) ([]*models.Game, error) {
	games, err := pluginCall(c, storeID, storeID, func() ([]*models.Game, error) { return c.manager.Sync(ctx, storeID) })
	return c.rememberSyncedLibrary(ctx, storeID, games, err)
}

func (c *App) Login(ctx context.Context, storeID string) ([]*models.Game, error) {
	games, err := pluginCall(c, storeID, storeID, func() ([]*models.Game, error) {
		_, games, callErr := c.manager.Login(ctx, storeID)
		return games, callErr
	})
	return c.rememberSyncedLibrary(ctx, storeID, games, err)
}

// ImportInstalled imports only the locally installed games of a store.
func (c *App) ImportInstalled(ctx context.Context, storeID string) ([]*models.Game, error) {
	return pluginCall(c, storeID, storeID, func() ([]*models.Game, error) { return c.manager.ImportInstalled(ctx, storeID) })
}

// ConnectAccount connects a store by the account's public ID.
func (c *App) ConnectAccount(ctx context.Context, storeID, accountID string) ([]*models.Game, error) {
	return pluginCall(c, storeID, storeID, func() ([]*models.Game, error) { return c.manager.ConnectAccount(ctx, storeID, accountID) })
}

// DetectAccountID reads the public ID of the account already signed in to the
// store's official client, when the plugin knows how to do that.
func (c *App) DetectAccountID(ctx context.Context, storeID string) (string, error) {
	provider, ok := c.providers[storeID]
	if !ok {
		return "", nil
	}
	detector, ok := provider.(store.LocalAccountDetector)
	if !ok {
		return "", nil
	}
	return detector.DetectLocalAccountID()
}

// Stores returns the registered stores and whether a session is persisted. The
// read is local (no network) so the UI opens instantly.
func (c *App) Stores(ctx context.Context) []StoreInfo {
	stores := make([]StoreInfo, 0, len(c.providers))
	clientStatus := make(map[store.ApplicationID]ApplicationStatus)
	for id, provider := range c.providers {
		// Local sources have no session; the others show as disconnected when no
		// login is persisted, without blocking a new attempt.
		info := StoreInfo{ID: id, Name: provider.Name()}
		if web, ok := provider.(store.WebAuthenticator); ok {
			info.LoginUnavailableReason = web.WebLogin().UnavailableReason
		}
		if local, ok := provider.(store.LocalProvider); ok && local.IsLocal() {
			info.Connected = true
		} else if session, err := c.db.LoadSession(ctx, id); err == nil && info.LoginUnavailableReason == "" {
			info.Connected = true
			info.APIKeySaved = session.APIKey != ""
			info.AccountID = session.AccountID
		}
		if managed, ok := provider.(store.ApplicationProvider); ok {
			for _, required := range managed.ApplicationRequirements() {
				status, found := clientStatus[required.ID]
				if !found {
					_, _, installed := c.apps.Command(required.ID)
					status = ApplicationStatus{Name: c.apps.Name(required.ID), Installed: installed}
					clientStatus[required.ID] = status
				}
				info.Clients = append(info.Clients, status)
			}
		}
		stores = append(stores, info)
	}
	sort.Slice(stores, func(i, j int) bool { return stores[i].Name < stores[j].Name })
	return stores
}
