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
// the local key used to encrypt the store sessions. It uses the system keyring
// when available and falls back to the legacy 0600 key file.
func Open(path string) (*sql.DB, []byte, error) {
	conn, key, _, err := OpenWithKeyStore(path, SystemKeyStore())
	return conn, key, err
}

// OpenWithKeyStore is Open with an injectable key store. The returned status
// tells whether the key lives in the OS keyring, in the legacy file fallback
// (with the keyring error), or was ephemeral for an in-memory DB.
func OpenWithKeyStore(path string, store KeyStore) (*sql.DB, []byte, KeyStatus, error) {
	conn, err := sql.Open("sqlite", path)
	if err != nil {
		return nil, nil, KeyStatus{}, fmt.Errorf("error opening sqlite: %w", err)
	}

	if err := migrateDatabase(conn, path); err != nil {
		_ = conn.Close()
		return nil, nil, KeyStatus{}, err
	}

	var hasEncryptedSessions bool
	if !IsMemoryPath(path) {
		if err := conn.QueryRow(`SELECT EXISTS(SELECT 1 FROM store_sessions LIMIT 1)`).Scan(&hasEncryptedSessions); err != nil {
			_ = conn.Close()
			return nil, nil, KeyStatus{}, fmt.Errorf("check saved sessions before resolving key: %w", err)
		}
	}
	key, status, err := sessionKey(path, store, hasEncryptedSessions)
	if err != nil {
		_ = conn.Close()
		return nil, nil, KeyStatus{}, err
	}

	// The database holds store tokens: restrict access to the current user.
	if !IsMemoryPath(path) {
		_ = os.Chmod(path, 0o600)
	}

	return conn, key, status, nil
}

// sessionKey resolves the local key: migrate the legacy file key into the OS
// keyring when possible, otherwise fall back to the 0600 file. In-memory
// databases (tests) get an ephemeral key.
func sessionKey(path string, store KeyStore, hasEncryptedSessions bool) ([]byte, KeyStatus, error) {
	if IsMemoryPath(path) {
		key := make([]byte, keySize)
		if _, err := rand.Read(key); err != nil {
			return nil, KeyStatus{}, err
		}
		return key, KeyStatus{Source: KeySourceMemory}, nil
	}
	return resolveSessionKey(path, store, hasEncryptedSessions)
}

// IsMemoryPath reports whether the path points to an in-memory SQLite database.
func IsMemoryPath(path string) bool {
	return path == ":memory:" || strings.Contains(path, "mode=memory")
}
