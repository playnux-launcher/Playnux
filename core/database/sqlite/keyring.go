package sqlite

import (
	"bytes"
	"crypto/rand"
	"encoding/base64"
	"errors"
	"fmt"
	"os"
	"path/filepath"

	"github.com/zalando/go-keyring"
)

const (
	// KeyringService is the Secret Service / Credential Manager / Keychain
	// service name used for the local database key.
	KeyringService = "com.playnux.Playnux"
	keyringAccount = "session-key"
)

// KeySource reports where the local encryption key came from.
type KeySource string

const (
	KeySourceKeyring KeySource = "keyring"
	KeySourceFile    KeySource = "file"
	KeySourceMemory  KeySource = "memory"
)

// KeyStatus is returned by OpenWithKeyStore so the app can report when the OS
// keyring is unavailable and the legacy 0600 file fallback is in use.
type KeyStatus struct {
	Source        KeySource
	FallbackError error
}

// ErrKeyNotFound means the keyring is available and has no key for this DB.
var ErrKeyNotFound = errors.New("keyring key not found")

// KeyStore is the minimal OS keyring contract. Tests and headless environments
// can inject a fake implementation.
type KeyStore interface {
	Get(service, account string) ([]byte, error)
	Set(service, account string, secret []byte) error
	Delete(service, account string) error
}

type systemKeyStore struct{}

// SystemKeyStore uses Secret Service/KWallet on Linux, Credential Manager on
// Windows, and Keychain on macOS through github.com/zalando/go-keyring.
func SystemKeyStore() KeyStore { return systemKeyStore{} }

func (systemKeyStore) Get(service, account string) ([]byte, error) {
	secret, err := keyring.Get(service, account)
	if errors.Is(err, keyring.ErrNotFound) {
		return nil, ErrKeyNotFound
	}
	if err != nil {
		return nil, err
	}
	return []byte(secret), nil
}

func (systemKeyStore) Set(service, account string, secret []byte) error {
	return keyring.Set(service, account, string(secret))
}

func (systemKeyStore) Delete(service, account string) error {
	return keyring.Delete(service, account)
}

func resolveSessionKey(path string, store KeyStore, hasEncryptedSessions bool) ([]byte, KeyStatus, error) {
	absPath, err := filepath.Abs(path)
	if err != nil {
		return nil, KeyStatus{}, err
	}
	account := keyringAccount + ":" + absPath
	legacyPath := path + ".key"

	legacy, legacyErr := os.ReadFile(legacyPath)
	hasLegacy := legacyErr == nil
	if legacyErr != nil && !os.IsNotExist(legacyErr) {
		return nil, KeyStatus{}, fmt.Errorf("read legacy session key: %w", legacyErr)
	}
	if hasLegacy && len(legacy) != keySize {
		return nil, KeyStatus{}, fmt.Errorf("invalid session key in %s", legacyPath)
	}

	var ringKey []byte
	ringErr := ErrKeyNotFound
	if store != nil {
		secret, err := store.Get(KeyringService, account)
		ringErr = err
		if err == nil {
			decoded, decodeErr := base64.StdEncoding.DecodeString(string(secret))
			if decodeErr != nil || len(decoded) != keySize {
				return nil, KeyStatus{}, fmt.Errorf("invalid session key in OS keyring for %s", filepath.Base(path))
			}
			ringKey = decoded
		}
	}

	if hasLegacy {
		// Existing database: keep its key so old sessions remain readable.
		key := legacy
		if store != nil && (ringErr == nil || errors.Is(ringErr, ErrKeyNotFound)) {
			if !bytes.Equal(ringKey, key) {
				if err := store.Set(KeyringService, account, []byte(base64.StdEncoding.EncodeToString(key))); err != nil {
					return key, KeyStatus{Source: KeySourceFile, FallbackError: err}, nil
				}
			}
			if err := os.Remove(legacyPath); err != nil {
				return nil, KeyStatus{}, fmt.Errorf("remove migrated session key file: %w", err)
			}
			return key, KeyStatus{Source: KeySourceKeyring}, nil
		}
		return key, KeyStatus{Source: KeySourceFile, FallbackError: ringErr}, nil
	}

	if ringKey != nil {
		return ringKey, KeyStatus{Source: KeySourceKeyring}, nil
	}
	if hasEncryptedSessions {
		if ringErr == nil || errors.Is(ringErr, ErrKeyNotFound) {
			return nil, KeyStatus{}, fmt.Errorf("database exists but its session key is missing; refusing to create a replacement key")
		}
		return nil, KeyStatus{}, fmt.Errorf("database exists but its session key is unavailable from the OS keyring: %w", ringErr)
	}

	// No key exists yet: generate one and prefer the OS keyring.
	key := make([]byte, keySize)
	if _, err := rand.Read(key); err != nil {
		return nil, KeyStatus{}, fmt.Errorf("error generating session key: %w", err)
	}
	if store != nil {
		if err := store.Set(KeyringService, account, []byte(base64.StdEncoding.EncodeToString(key))); err == nil {
			return key, KeyStatus{Source: KeySourceKeyring}, nil
		} else {
			ringErr = err
		}
	}
	if err := writeKeyFile(legacyPath, key); err != nil {
		return nil, KeyStatus{}, err
	}
	return key, KeyStatus{Source: KeySourceFile, FallbackError: ringErr}, nil
}
