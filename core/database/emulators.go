package database

import (
	"context"

	"github.com/playnux/core/database/repositories/emulators"
)

// EmulatorRecord is a custom emulator persisted in SQLite. Profiles are stored
// as JSON so the Core owns their schema.
type EmulatorRecord = emulators.Record

// ListCustomEmulators returns user-defined emulators ordered by name.
func (db *DB) ListCustomEmulators(ctx context.Context) ([]EmulatorRecord, error) {
	return db.emulators.List(ctx)
}

// SaveCustomEmulator inserts or updates a custom emulator definition.
func (db *DB) SaveCustomEmulator(ctx context.Context, record EmulatorRecord) error {
	return db.emulators.Save(ctx, record)
}

// DeleteCustomEmulator removes a user-defined emulator.
func (db *DB) DeleteCustomEmulator(ctx context.Context, id string) error {
	return db.emulators.Delete(ctx, id)
}
