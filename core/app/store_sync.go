package app

import (
	"context"
	"encoding/json"
	"sort"

	"github.com/playnux/core/models"
	"github.com/playnux/core/runner/applications"
	"github.com/playnux/core/store"
	"github.com/playnux/core/store/builtins/steam"
)

const settingEpicPlayable = "epic.playable_library"

// A full Epic sync replaces the cloud listing. Retained rows preserve local
// edits, artwork and favorites but absent entitlements no longer show as games.
func (c *App) rememberEpicLibrary(ctx context.Context, storeID string, games []*models.Game, syncErr error) ([]*models.Game, error) {
	if syncErr != nil || storeID != "epic" {
		return games, syncErr
	}
	playable := make(map[string]bool, len(games))
	for _, game := range games {
		playable[game.GameID] = true
	}
	raw, err := json.Marshal(playable)
	if err != nil {
		return games, err
	}
	return games, c.db.SetSetting(ctx, settingEpicPlayable, string(raw))
}

func (c *App) SyncStore(ctx context.Context, storeID string) ([]*models.Game, error) {
	games, err := c.manager.Sync(ctx, storeID)
	return c.rememberEpicLibrary(ctx, storeID, games, err)
}

func (c *App) Login(ctx context.Context, storeID string) ([]*models.Game, error) {
	_, games, err := c.manager.Login(ctx, storeID)
	return c.rememberEpicLibrary(ctx, storeID, games, err)
}

// ImportInstalled importa somente os jogos instalados localmente de uma loja.
func (c *App) ImportInstalled(ctx context.Context, storeID string) ([]*models.Game, error) {
	return c.manager.ImportInstalled(ctx, storeID)
}

// ConnectSteamID conecta a Steam pelo SteamID64 público, sem senha.
func (c *App) ConnectSteamID(ctx context.Context, steamID string) ([]*models.Game, error) {
	return c.manager.ConnectAccount(ctx, "steam", steamID)
}

// DetectSteamID lê o SteamID64 do cliente Steam instalado neste PC.
func (c *App) DetectSteamID(context.Context) (string, error) {
	return steam.DetectLocalAccountID()
}

// Stores devolve as lojas registradas e se há uma sessão persistida. A leitura
// é local (sem rede) para a UI abrir instantaneamente.
func (c *App) Stores(ctx context.Context) []StoreInfo {
	stores := make([]StoreInfo, 0, len(c.providers))
	clientStatus := make(map[store.ApplicationID]ApplicationStatus)
	for id, provider := range c.providers {
		// Fontes locais não têm sessão; as demais aparecem desconectadas quando
		// não há login persistido, sem impedir uma nova tentativa.
		info := StoreInfo{ID: id, Name: provider.Name()}
		if web, ok := provider.(store.WebAuthenticator); ok {
			info.LoginUnavailableReason = web.WebLogin().UnavailableReason
		}
		if local, ok := provider.(store.LocalProvider); ok && local.IsLocal() {
			info.Connected = true
		} else if session, err := c.db.LoadSession(ctx, id); err == nil && info.LoginUnavailableReason == "" {
			info.Connected = true
			info.APIKeySaved = session.APIKey != ""
			if id == "steam" {
				info.AccountID = session.AccountID
			}
		}
		if managed, ok := provider.(store.ApplicationProvider); ok {
			for _, required := range managed.ApplicationRequirements() {
				status, found := clientStatus[required]
				if !found {
					_, _, installed := applications.Command(required)
					status = ApplicationStatus{Name: applications.Name(required), Installed: installed}
					clientStatus[required] = status
				}
				info.Clients = append(info.Clients, status)
			}
		}
		stores = append(stores, info)
	}
	sort.Slice(stores, func(i, j int) bool { return stores[i].Name < stores[j].Name })
	return stores
}
