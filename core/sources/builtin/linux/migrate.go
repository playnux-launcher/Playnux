package linux

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"

	"github.com/playnux/core/database"
)

// MigrateLegacyData copies the old local selection setting into this source's
// global plugin data. The old setting is retained for downgrade compatibility.
func MigrateLegacyData(ctx context.Context, db database.Persistence) error {
	return migrateLegacySetting(ctx, db, "local.selected", "selected_game_ids")
}

func migrateLegacySetting(ctx context.Context, db database.Persistence, settingKey, dataKey string) error {
	fields, err := db.PluginDataForPluginEntity(ctx, "linux", "plugin", "global")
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
	if err := db.PutPluginData(ctx, "linux", "plugin", "global", dataKey, []byte(legacy)); err != nil {
		return fmt.Errorf("copy legacy setting %s: %w", settingKey, err)
	}
	return nil
}
