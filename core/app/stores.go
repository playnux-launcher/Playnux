package app

import (
	"context"
	"fmt"
	gamemodel "github.com/playnux/core/game"
)

func (c *App) SyncStore(ctx context.Context, storeID string) ([]*gamemodel.Game, error) {
	games, err := c.storeService.Sync(ctx, storeID)
	if err == nil {
		c.queueCompatibilityRefreshes(ctx, games)
	}
	return games, err
}

func (c *App) Login(ctx context.Context, storeID string) ([]*gamemodel.Game, error) {
	games, err := c.storeService.Login(ctx, storeID)
	if err == nil {
		c.queueCompatibilityRefreshes(ctx, games)
	}
	return games, err
}

// ImportInstalled imports only the locally installed games of a store.
func (c *App) ImportInstalled(ctx context.Context, storeID string) ([]*gamemodel.Game, error) {
	games, err := c.storeService.ImportInstalled(ctx, storeID)
	if err == nil {
		c.queueCompatibilityRefreshes(ctx, games)
	}
	return games, err
}

// ConnectAccount connects a store by the account's public ID.
func (c *App) ConnectAccount(ctx context.Context, storeID, accountID string) ([]*gamemodel.Game, error) {
	games, err := c.storeService.ConnectAccount(ctx, storeID, accountID)
	if err == nil {
		c.queueCompatibilityRefreshes(ctx, games)
	}
	return games, err
}

// DetectAccountID reads the public ID of an account already signed in to the
// store's official client, if that source provides local account detection.
func (c *App) DetectAccountID(_ context.Context, storeID string) (string, error) {
	return c.storeService.DetectAccountID(storeID)
}

// storeInfos maps source status to the stable payload exposed inside GetPlugins.
func (c *App) storeInfos(ctx context.Context) []StoreInfo {
	items := c.storeService.List(ctx)
	result := make([]StoreInfo, 0, len(items))
	for _, item := range items {
		info := StoreInfo{
			ID: item.ID, Name: item.Name, Connected: item.Connected,
			Local:                   item.Local,
			SupportsInstalledImport: item.SupportsInstalledImport,
			APIKeySaved:             item.APIKeySaved, AccountID: item.AccountID,
			LoginUnavailableReason: item.LoginUnavailableReason,
		}
		for _, client := range item.Clients {
			info.Clients = append(info.Clients, ApplicationStatus{Name: client.Name, Installed: client.Installed})
		}
		result = append(result, info)
	}
	return result
}

type storeCallGuard struct{ app *App }

func (g storeCallGuard) CallStore(id, name string, call func() error) error {
	_, err := pluginCall(g.app, id, name, func() (struct{}, error) {
		return struct{}{}, call()
	})
	return err
}

// ConfigureAccount persists a store's public account credentials without
// opening its login window.
func (c *App) ConfigureAccount(ctx context.Context, storeID, accountID, key string, clearKey bool) error {
	if err := c.manager.ConfigureAccount(ctx, storeID, accountID, key, clearKey); err != nil {
		return err
	}
	// Account configuration is a Core-owned store workflow: after saving any
	// provider's credentials, immediately run its normal library sync.
	if _, err := c.SyncStore(ctx, storeID); err != nil {
		return fmt.Errorf("account saved, but library synchronization failed: %w", err)
	}
	return nil
}
