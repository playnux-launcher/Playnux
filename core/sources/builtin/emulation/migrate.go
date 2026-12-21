package emulation

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"

	"github.com/playnux/core/database"
	emutypes "github.com/playnux/core/emulation/types"
)

// MigrateLegacyData copies persisted ROM folders and user emulator definitions
// into the plugin namespace. Legacy rows/settings are retained.
func MigrateLegacyData(ctx context.Context, db database.Persistence) error {
	for _, migration := range []struct{ oldKey, newKey string }{
		{"emulation.folders", "folders"},
		{"emulation.folder_profiles", "folder_profiles"},
	} {
		if err := migrateLegacySetting(ctx, db, migration.oldKey, migration.newKey); err != nil {
			return err
		}
	}
	fields, err := db.PluginDataForPluginEntity(ctx, "emulation", "plugin", "global")
	if err != nil {
		return err
	}
	if _, exists := fields["custom_emulators"]; exists {
		return nil
	}
	records, err := db.ListCustomEmulators(ctx)
	if err != nil {
		return fmt.Errorf("read custom emulators: %w", err)
	}
	if len(records) == 0 {
		return nil
	}
	definitions := make([]emutypes.EmulatorDefinition, 0, len(records))
	for _, record := range records {
		var profiles []emutypes.EmulatorProfile
		if record.ProfilesJSON != "" {
			_ = json.Unmarshal([]byte(record.ProfilesJSON), &profiles)
		}
		definitions = append(definitions, emutypes.EmulatorDefinition{ID: record.ID, Name: record.Name, Executable: record.Executable, FlatpakID: record.FlatpakID, Profiles: profiles, Custom: true})
	}
	raw, err := json.Marshal(definitions)
	if err != nil {
		return err
	}
	return db.PutPluginData(ctx, "emulation", "plugin", "global", "custom_emulators", raw)
}

func migrateLegacySetting(ctx context.Context, db database.Persistence, settingKey, dataKey string) error {
	fields, err := db.PluginDataForPluginEntity(ctx, "emulation", "plugin", "global")
	if err != nil {
		return err
	}
	if _, exists := fields[dataKey]; exists {
		return nil
	}
	legacy, err := db.GetSetting(ctx, settingKey)
	if errors.Is(err, database.ErrSettingNotFound) {
		return nil
	}
	if err != nil {
		return fmt.Errorf("read legacy setting %s: %w", settingKey, err)
	}
	if !json.Valid([]byte(legacy)) {
		return nil
	}
	if err := db.PutPluginData(ctx, "emulation", "plugin", "global", dataKey, []byte(legacy)); err != nil {
		return fmt.Errorf("copy legacy setting %s: %w", settingKey, err)
	}
	return nil
}
