// Package builtin composes migrations for the compiled-in sources.
package builtin

import (
	"context"
	"fmt"

	"github.com/playnux/core/database"
	builtinemulation "github.com/playnux/core/sources/builtin/emulation"
	builtinlinux "github.com/playnux/core/sources/builtin/linux"
)

// MigrateLegacyData copies state owned by compiled-in sources into their
// plugin-data namespaces. Each source owns its compatibility mapping.
func MigrateLegacyData(ctx context.Context, db database.Persistence) error {
	for _, migrate := range []func(context.Context, database.Persistence) error{
		builtinlinux.MigrateLegacyData,
		builtinemulation.MigrateLegacyData,
	} {
		if err := migrate(ctx, db); err != nil {
			return fmt.Errorf("migrate built-in source data: %w", err)
		}
	}
	return nil
}
