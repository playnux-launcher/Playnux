package sqlite

import (
	"bytes"
	"database/sql"
	"errors"
	"os"
	"path/filepath"
	"testing"
)

type fakeKeyStore struct {
	data map[string]string
	err  error
}

func newFakeKeyStore() *fakeKeyStore { return &fakeKeyStore{data: map[string]string{}} }

func (f *fakeKeyStore) Get(service, account string) ([]byte, error) {
	if f.err != nil {
		return nil, f.err
	}
	value, ok := f.data[service+"/"+account]
	if !ok {
		return nil, ErrKeyNotFound
	}
	return []byte(value), nil
}

func (f *fakeKeyStore) Set(service, account string, secret []byte) error {
	if f.err != nil {
		return f.err
	}
	f.data[service+"/"+account] = string(secret)
	return nil
}

func (f *fakeKeyStore) Delete(service, account string) error {
	delete(f.data, service+"/"+account)
	return nil
}

func TestMigratesLegacyFileKeyToKeyring(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "playnux.db")
	legacy := bytes.Repeat([]byte{9}, keySize)
	if err := os.WriteFile(path+".key", legacy, 0o600); err != nil {
		t.Fatal(err)
	}
	store := newFakeKeyStore()

	conn, key, status, err := OpenWithKeyStore(path, store)
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()
	if status.Source != KeySourceKeyring {
		t.Fatalf("source = %q, want keyring", status.Source)
	}
	if !bytes.Equal(key, legacy) {
		t.Fatal("migrated key differs from the legacy key")
	}
	if _, err := os.Stat(path + ".key"); !os.IsNotExist(err) {
		t.Fatalf("legacy key file was not removed: %v", err)
	}
	if len(store.data) != 1 {
		t.Fatalf("keyring entries = %v", store.data)
	}

	conn2, key2, status2, err := OpenWithKeyStore(path, store)
	if err != nil {
		t.Fatal(err)
	}
	defer conn2.Close()
	if status2.Source != KeySourceKeyring || !bytes.Equal(key2, legacy) {
		t.Fatalf("reopen did not use keyring key: status=%+v key=%x", status2, key2)
	}
}

func TestUnavailableKeyringFallsBackToFile(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "playnux.db")
	store := &fakeKeyStore{err: errors.New("keyring unavailable")}

	conn, key, status, err := OpenWithKeyStore(path, store)
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()
	if status.Source != KeySourceFile || status.FallbackError == nil {
		t.Fatalf("fallback status = %+v", status)
	}
	info, err := os.Stat(path + ".key")
	if err != nil || info.Mode().Perm() != 0o600 {
		t.Fatalf("fallback key file = %v, %v", info, err)
	}
	fileKey, err := os.ReadFile(path + ".key")
	if err != nil || !bytes.Equal(fileKey, key) {
		t.Fatalf("file key mismatch: %v", err)
	}

	conn2, key2, status2, err := OpenWithKeyStore(path, store)
	if err != nil {
		t.Fatal(err)
	}
	defer conn2.Close()
	if status2.Source != KeySourceFile || !bytes.Equal(key2, key) {
		t.Fatalf("reopen fallback = %+v", status2)
	}
}

func TestCreatesNewKeyInKeyringWithoutFile(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "playnux.db")
	store := newFakeKeyStore()
	conn, key, status, err := OpenWithKeyStore(path, store)
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()
	if status.Source != KeySourceKeyring || len(key) != keySize {
		t.Fatalf("status=%+v keylen=%d", status, len(key))
	}
	if _, err := os.Stat(path + ".key"); !os.IsNotExist(err) {
		t.Fatal("key file should not exist when keyring succeeds")
	}
}

func TestUnavailableKeyringDoesNotReplaceExistingDatabaseKey(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "playnux.db")
	store := newFakeKeyStore()
	conn, _, _, err := OpenWithKeyStore(path, store)
	if err != nil {
		t.Fatal(err)
	}
	if err := conn.Close(); err != nil {
		t.Fatal(err)
	}
	conn, err = sql.Open("sqlite", path)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := conn.Exec(`INSERT INTO store_sessions(plugin_id, payload, updated_at) VALUES('steam', x'0102', CURRENT_TIMESTAMP)`); err != nil {
		t.Fatal(err)
	}
	if err := conn.Close(); err != nil {
		t.Fatal(err)
	}
	store.err = errors.New("keyring temporarily unavailable")

	if conn, _, _, err := OpenWithKeyStore(path, store); err == nil {
		_ = conn.Close()
		t.Fatal("opened an existing database with a replacement key")
	}
	if _, err := os.Stat(path + ".key"); !os.IsNotExist(err) {
		t.Fatalf("fallback key was created and could mask the missing original key: %v", err)
	}
}

func TestTamperedCiphertextAndMissingKeyFail(t *testing.T) {
	key := bytes.Repeat([]byte{3}, keySize)
	wrong := bytes.Repeat([]byte{4}, keySize)
	sealed, err := Seal(key, []byte("super-secret-session"))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := OpenSealed(wrong, sealed); err == nil {
		t.Fatal("a copied database without its key decrypted successfully")
	}
	tampered := append([]byte(nil), sealed...)
	tampered[len(tampered)-1] ^= 0xff
	if _, err := OpenSealed(key, tampered); err == nil {
		t.Fatal("tampered ciphertext decrypted successfully")
	}
	plain, err := OpenSealed(key, sealed)
	if err != nil || string(plain) != "super-secret-session" {
		t.Fatalf("valid ciphertext failed: %q, %v", plain, err)
	}
}
