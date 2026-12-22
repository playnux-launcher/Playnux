package catalog

import (
	"archive/zip"
	"bytes"
	"context"
	"crypto/ed25519"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func validEntry() RegistryEntry {
	sum := sha256.Sum256([]byte("artifact"))
	return RegistryEntry{
		ID:          "store-x",
		Name:        "Store X",
		Category:    CategoryStore,
		Version:     "1.2.0",
		DownloadURL: "https://example.com/store-x-1.2.0.zip",
		SHA256:      hex.EncodeToString(sum[:]),
		Repository:  "acme/playnux-plugins",
		Signature:   base64.StdEncoding.EncodeToString(make([]byte, ed25519.SignatureSize)),
		KeyID:       OfficialKeyID,
	}
}

func testSigningKey() (ed25519.PrivateKey, ed25519.PublicKey) {
	seed := make([]byte, ed25519.SeedSize)
	seed[0] = 7
	privateKey := ed25519.NewKeyFromSeed(seed)
	return privateKey, privateKey.Public().(ed25519.PublicKey)
}

func signForTest(t *testing.T, entry RegistryEntry, keyID string, privateKey ed25519.PrivateKey) RegistryEntry {
	t.Helper()
	signed, err := SignEntry(entry, keyID, privateKey)
	if err != nil {
		t.Fatal(err)
	}
	return signed
}

func TestRegistryAllowsMultiplePluginsInOneRepository(t *testing.T) {
	entry := validEntry()
	registry := Registry{SchemaVersion: 1, Entries: []RegistryEntry{
		entry,
		{ID: "meta-y", Name: "Meta Y", Category: CategoryMetadata, Version: "0.1.0", DownloadURL: entry.DownloadURL, SHA256: entry.SHA256, Repository: entry.Repository, Signature: entry.Signature, KeyID: entry.KeyID},
		{ID: "theme-z", Name: "Theme Z", Category: CategoryTheme, Version: "2.0.0", DownloadURL: entry.DownloadURL, SHA256: entry.SHA256, Repository: entry.Repository, Signature: entry.Signature, KeyID: entry.KeyID},
	}}
	if err := registry.Validate(); err != nil {
		t.Fatal(err)
	}
}

func TestRegistryRejectsUnsafeEntries(t *testing.T) {
	cases := map[string]func(*RegistryEntry){
		"duplicate id": func(e *RegistryEntry) {},
		"invalid hash": func(e *RegistryEntry) {
			e.SHA256 = "ABC"
		},
		"http": func(e *RegistryEntry) {
			e.DownloadURL = "http://example.com/a.zip"
		},
		"insecure readme": func(e *RegistryEntry) {
			e.ReadmeURL = "http://example.com/README.md"
		},
		"version": func(e *RegistryEntry) {
			e.Version = "v1.2"
		},
		"category": func(e *RegistryEntry) {
			e.Category = "emulator"
		},
		"repository": func(e *RegistryEntry) {
			e.Repository = "acme"
		},
		"icon": func(e *RegistryEntry) {
			e.Icon = "http://example.com/icon.png"
		},
		"updated": func(e *RegistryEntry) {
			e.Updated = "05/12/2026"
		},
		"author": func(e *RegistryEntry) {
			e.Author = strings.Repeat("a", 81)
		},
	}
	for name, mutate := range cases {
		t.Run(name, func(t *testing.T) {
			entry := validEntry()
			mutate(&entry)
			registry := Registry{SchemaVersion: 1, Entries: []RegistryEntry{entry}}
			if name == "duplicate id" {
				registry.Entries = append(registry.Entries, validEntry())
			}
			if err := registry.Validate(); err == nil {
				t.Fatalf("expected an error for %s", name)
			}
		})
	}
}

func TestRegistryAcceptsStoreMetadata(t *testing.T) {
	entry := validEntry()
	entry.Author = "Acme"
	entry.Icon = "https://example.com/icon.png"
	entry.Updated = "2026-12-04"
	registry := Registry{SchemaVersion: 1, Entries: []RegistryEntry{entry}}
	if err := registry.Validate(); err != nil {
		t.Fatal(err)
	}
}

func TestValidateUpdateRejectsSameVersionWithNewHash(t *testing.T) {
	old := validEntry()
	next := old
	next.SHA256 = strings.Repeat("a", 64)
	err := ValidateUpdate(Registry{SchemaVersion: 1, Entries: []RegistryEntry{next}}, Registry{SchemaVersion: 1, Entries: []RegistryEntry{old}})
	if err == nil || !strings.Contains(err.Error(), "already published") {
		t.Fatalf("error = %v", err)
	}

	next.Version = "1.3.0"
	if err := ValidateUpdate(Registry{SchemaVersion: 1, Entries: []RegistryEntry{next}}, Registry{SchemaVersion: 1, Entries: []RegistryEntry{old}}); err != nil {
		t.Fatal(err)
	}
}

func TestDownloadVerifiesExactSHA256AndSignature(t *testing.T) {
	payload := []byte("plugin content")
	server := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write(payload)
	}))
	defer server.Close()

	privateKey, publicKey := testSigningKey()
	keys := map[string]ed25519.PublicKey{"test-key": publicKey}
	sum := sha256.Sum256(payload)
	entry := validEntry()
	entry.DownloadURL = server.URL
	entry.SHA256 = hex.EncodeToString(sum[:])
	entry = signForTest(t, entry, "test-key", privateKey)

	data, err := DownloadWithKeys(context.Background(), server.Client(), entry, keys)
	if err != nil || string(data) != string(payload) {
		t.Fatalf("download = %q, error = %v", data, err)
	}

	tampered := entry
	tampered.SHA256 = strings.Repeat("0", 64)
	if _, err := DownloadWithKeys(context.Background(), server.Client(), tampered, keys); err == nil {
		t.Fatal("a wrong hash should reject the artifact")
	}
}

func TestSignatureCoversIdentityVersionAndHash(t *testing.T) {
	privateKey, publicKey := testSigningKey()
	keys := map[string]ed25519.PublicKey{"test-key": publicKey}
	entry := signForTest(t, validEntry(), "test-key", privateKey)
	if err := VerifySignatureWithKeys(entry, keys); err != nil {
		t.Fatal(err)
	}
	for name, mutate := range map[string]func(*RegistryEntry){
		"id":      func(e *RegistryEntry) { e.ID = "store-y" },
		"version": func(e *RegistryEntry) { e.Version = "1.2.1" },
		"hash":    func(e *RegistryEntry) { e.SHA256 = strings.Repeat("f", 64) },
		"key":     func(e *RegistryEntry) { e.KeyID = "unknown-key" },
	} {
		t.Run(name, func(t *testing.T) {
			changed := entry
			mutate(&changed)
			if err := VerifySignatureWithKeys(changed, keys); err == nil {
				t.Fatalf("mutated %s was accepted", name)
			}
		})
	}
	if err := VerifySignatureWithKeys(validEntry(), keys); err == nil {
		t.Fatal("unsigned/invalid signature was accepted")
	}
	// Key rotation accepts a new key ID when both keys are trusted.
	rotated := signForTest(t, validEntry(), "next-key", privateKey)
	if err := VerifySignatureWithKeys(rotated, map[string]ed25519.PublicKey{"next-key": publicKey}); err != nil {
		t.Fatalf("rotated key rejected: %v", err)
	}
	if err := VerifySignatureWithKeys(rotated, keys); err == nil {
		t.Fatal("unknown rotated key was accepted")
	}
}

func TestOfficialKeyRotationKeepsPreviousCatalogKey(t *testing.T) {
	if OfficialKeyID != "official-2026-2" {
		t.Fatalf("current official key ID = %q, want official-2026-2", OfficialKeyID)
	}
	for _, keyID := range []string{"official-2026", OfficialKeyID} {
		key, ok := officialPublicKeys[keyID]
		if !ok || len(key) != ed25519.PublicKeySize {
			t.Fatalf("trusted public key %q is missing or invalid", keyID)
		}
	}
}

func TestVerifyRejectsTamperedArtifact(t *testing.T) {
	privateKey, publicKey := testSigningKey()
	keys := map[string]ed25519.PublicKey{"test-key": publicKey}
	payload := []byte("plugin content")
	sum := sha256.Sum256(payload)
	entry := validEntry()
	entry.SHA256 = hex.EncodeToString(sum[:])
	entry = signForTest(t, entry, "test-key", privateKey)
	if err := VerifyWithKeys(entry, payload, keys); err != nil {
		t.Fatal(err)
	}
	if err := VerifyWithKeys(entry, []byte("tampered content"), keys); err == nil {
		t.Fatal("tampered artifact accepted")
	}
}

func TestDownloadRejectsHTTPError(t *testing.T) {
	server := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		http.Error(w, "no", http.StatusNotFound)
	}))
	defer server.Close()
	entry := validEntry()
	entry.DownloadURL = server.URL
	if _, err := Download(context.Background(), server.Client(), entry); err == nil {
		t.Fatal("status 404 should fail")
	}
}

func TestDownloadRejectsArtifactLargerThanLimit(t *testing.T) {
	server := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Length", "67108865")
		w.WriteHeader(http.StatusOK)
	}))
	defer server.Close()
	entry := validEntry()
	entry.DownloadURL = server.URL
	if _, err := Download(context.Background(), server.Client(), entry); err == nil || !strings.Contains(err.Error(), "exceeds") {
		t.Fatalf("oversized download error = %v", err)
	}
}

func TestInstalledSignatureSidecarVerification(t *testing.T) {
	privateKey, publicKey := testSigningKey()
	keys := map[string]ed25519.PublicKey{"test-key": publicKey}
	entry := validEntry()
	entry = signForTest(t, entry, "test-key", privateKey)
	dir := t.TempDir()
	if err := WriteInstalledSignature(dir, entry, entry.ID, entry.Version); err != nil {
		t.Fatal(err)
	}
	if err := VerifyInstalledSignatureWithKeys(dir, entry.ID, entry.Version, keys); err != nil {
		t.Fatalf("valid sidecar rejected: %v", err)
	}
	if err := VerifyInstalledSignatureWithKeys(dir, entry.ID, "9.9.9", keys); err == nil {
		t.Fatal("sidecar with a different manifest version was accepted")
	}
	if err := VerifyInstalledSignatureWithKeys(dir, "other-id", entry.Version, keys); err == nil {
		t.Fatal("sidecar with a different manifest id was accepted")
	}
	if err := VerifyInstalledSignatureWithKeys(dir, entry.ID, entry.Version, map[string]ed25519.PublicKey{"other": publicKey}); err == nil {
		t.Fatal("sidecar with an unknown key id was accepted")
	}
	empty := t.TempDir()
	if err := VerifyInstalledSignatureWithKeys(empty, entry.ID, entry.Version, keys); err != nil {
		t.Fatalf("unsigned local package should be accepted: %v", err)
	}
}

func TestInstalledArtifactDetectsReplacedPluginBinary(t *testing.T) {
	privateKey, publicKey := testSigningKey()
	keys := map[string]ed25519.PublicKey{"test-key": publicKey}
	binary := []byte("official plugin binary")
	var archive bytes.Buffer
	zipWriter := zip.NewWriter(&archive)
	file, err := zipWriter.Create("plugin.so")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := file.Write(binary); err != nil {
		t.Fatal(err)
	}
	if err := zipWriter.Close(); err != nil {
		t.Fatal(err)
	}
	artifact := archive.Bytes()
	sum := sha256.Sum256(artifact)
	entry := validEntry()
	entry.SHA256 = hex.EncodeToString(sum[:])
	entry = signForTest(t, entry, "test-key", privateKey)
	dir := t.TempDir()
	installedPath := filepath.Join(dir, "plugin.so")
	if err := os.WriteFile(installedPath, binary, 0o600); err != nil {
		t.Fatal(err)
	}
	if err := WriteInstalledArtifact(dir, artifact); err != nil {
		t.Fatal(err)
	}
	if err := WriteInstalledSignature(dir, entry, entry.ID, entry.Version); err != nil {
		t.Fatal(err)
	}
	if err := VerifyInstalledArtifactFileWithKeys(dir, installedPath, "plugin.so", keys); err != nil {
		t.Fatalf("valid installed binary rejected: %v", err)
	}
	if err := os.WriteFile(installedPath, []byte("replacement binary"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := VerifyInstalledArtifactFileWithKeys(dir, installedPath, "plugin.so", keys); err == nil {
		t.Fatal("replaced plugin binary passed verification")
	}
}
