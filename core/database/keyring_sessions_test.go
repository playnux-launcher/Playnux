package database

import (
	"context"
	"os"
	"path/filepath"
	"testing"

	authsession "github.com/playnux/core/auth/session"
	"github.com/playnux/core/database/sqlite"
)

type mapKeyStore struct{ data map[string]string }

func (s *mapKeyStore) Get(service, account string) ([]byte, error) {
	value, ok := s.data[service+"/"+account]
	if !ok {
		return nil, sqlite.ErrKeyNotFound
	}
	return []byte(value), nil
}
func (s *mapKeyStore) Set(service, account string, secret []byte) error {
	s.data[service+"/"+account] = string(secret)
	return nil
}
func (s *mapKeyStore) Delete(service, account string) error {
	delete(s.data, service+"/"+account)
	return nil
}

func TestCopiedDatabaseWithoutKeyringKeyFailsSessionDecrypt(t *testing.T) {
	ctx := context.Background()
	dir := t.TempDir()
	path := filepath.Join(dir, "playnux.db")
	store := &mapKeyStore{data: map[string]string{}}
	db, status, err := OpenWithKeyStore(path, store)
	if err != nil {
		t.Fatal(err)
	}
	if status.Source != sqlite.KeySourceKeyring {
		t.Fatalf("source = %q", status.Source)
	}
	if err := db.SaveSession(ctx, &authsession.Session{
		PluginID: "epic", AccessToken: "secret-access", RefreshToken: "secret-refresh",
	}); err != nil {
		t.Fatal(err)
	}
	if err := db.Close(); err != nil {
		t.Fatal(err)
	}

	copiedPath := filepath.Join(dir, "copied.db")
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(copiedPath, data, 0o600); err != nil {
		t.Fatal(err)
	}
	// New machine: the keyring has no key for the copied database path. Opening
	// must fail rather than silently creating a key that cannot decrypt sessions.
	emptyStore := &mapKeyStore{data: map[string]string{}}
	if copied, _, err := OpenWithKeyStore(copiedPath, emptyStore); err == nil {
		_ = copied.Close()
		t.Fatal("opened a database with encrypted sessions but without its original key")
	}
}
