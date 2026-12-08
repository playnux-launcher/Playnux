// Package sqlite owns the low-level SQLite setup for the Playnux library:
// connection, schema migrations, backup before migration, and the local key
// used to encrypt store sessions.
package sqlite

import (
	"crypto/rand"
	"database/sql"
	"fmt"
	"os"
	"strings"

	_ "modernc.org/sqlite"
)

// Open prepares the SQLite connection, applies pending migrations, and returns
// the local key used to encrypt the store sessions.
func Open(path string) (*sql.DB, []byte, error) {
	conn, err := sql.Open("sqlite", path)
	if err != nil {
		return nil, nil, fmt.Errorf("error opening sqlite: %w", err)
	}

	if err := migrateDatabase(conn, path); err != nil {
		_ = conn.Close()
		return nil, nil, err
	}

	key, err := sessionKey(path)
	if err != nil {
		_ = conn.Close()
		return nil, nil, err
	}

	// The database holds store tokens: restrict access to the current user.
	if !IsMemoryPath(path) {
		_ = os.Chmod(path, 0o600)
	}

	return conn, key, nil
}

// sessionKey uses a key persisted next to the database. For in-memory databases
// (used in tests) it generates an ephemeral key.
func sessionKey(path string) ([]byte, error) {
	if IsMemoryPath(path) {
		key := make([]byte, keySize)
		_, err := rand.Read(key)
		return key, err
	}
	return loadOrCreateKey(path + ".key")
}

// IsMemoryPath reports whether the path points to an in-memory SQLite database.
func IsMemoryPath(path string) bool {
	return path == ":memory:" || strings.Contains(path, "mode=memory")
}
