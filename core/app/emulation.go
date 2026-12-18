package app

import (
	"context"

	coreEmulation "github.com/playnux/core/emulation"
	emutypes "github.com/playnux/core/emulation/types"
	gamemodel "github.com/playnux/core/game"
)

func (c *App) Emulators(context.Context) []emutypes.EmulatorDefinition {
	return c.emulationService.Catalog()
}

func (c *App) SaveEmulator(ctx context.Context, input emutypes.CustomEmulator) error {
	return c.emulationService.Save(ctx, input)
}

func (c *App) RemoveEmulator(ctx context.Context, id string) error {
	return c.emulationService.Remove(ctx, id)
}

func (c *App) EmulationFolderProfiles() map[string]string { return c.emulationService.Profiles() }

// AddEmulationFolder saves source-specific folder/profile choices, then asks
// the regular source sync to scan and import the discovered ROMs.
func (c *App) AddEmulationFolder(ctx context.Context, path, profileID string) ([]*gamemodel.Game, error) {
	storeID, err := c.emulationService.AddROMFolder(ctx, path, profileID)
	if err != nil {
		return nil, err
	}
	return c.SyncStore(ctx, storeID)
}

func ValidateEmulationProfile(profile emutypes.EmulatorProfile) error {
	return coreEmulation.ValidateProfile(profile)
}
