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

// Open prepara a conexão SQLite, aplica migrações pendentes e devolve a chave
// local usada para cifrar as sessões das lojas.
func Open(path string) (*sql.DB, []byte, error) {
	conn, err := sql.Open("sqlite", path)
	if err != nil {
		return nil, nil, fmt.Errorf("erro ao abrir sqlite: %w", err)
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

	// O banco contém tokens de lojas: restringe o acesso ao usuário atual.
	if !IsMemoryPath(path) {
		_ = os.Chmod(path, 0o600)
	}

	return conn, key, nil
}

// sessionKey usa uma chave persistida ao lado do banco. Em bancos em memória
// (usados em testes) gera uma chave efêmera.
func sessionKey(path string) ([]byte, error) {
	if IsMemoryPath(path) {
		key := make([]byte, keySize)
		_, err := rand.Read(key)
		return key, err
	}
	return loadOrCreateKey(path + ".key")
}

// IsMemoryPath informa se o caminho aponta para um banco SQLite em memória.
func IsMemoryPath(path string) bool {
	return path == ":memory:" || strings.Contains(path, "mode=memory")
}
