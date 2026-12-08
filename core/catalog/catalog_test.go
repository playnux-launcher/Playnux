package catalog

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"net/http"
	"net/http/httptest"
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
	}
}

func TestRegistryAllowsMultiplePluginsInOneRepository(t *testing.T) {
	entry := validEntry()
	registry := Registry{SchemaVersion: 1, Entries: []RegistryEntry{
		entry,
		{ID: "meta-y", Name: "Meta Y", Category: CategoryMetadata, Version: "0.1.0", DownloadURL: entry.DownloadURL, SHA256: entry.SHA256, Repository: entry.Repository},
		{ID: "theme-z", Name: "Theme Z", Category: CategoryTheme, Version: "2.0.0", DownloadURL: entry.DownloadURL, SHA256: entry.SHA256, Repository: entry.Repository},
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

func TestDownloadVerifiesExactSHA256(t *testing.T) {
	payload := []byte("plugin content")
	server := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write(payload)
	}))
	defer server.Close()

	sum := sha256.Sum256(payload)
	entry := validEntry()
	entry.DownloadURL = server.URL
	entry.SHA256 = hex.EncodeToString(sum[:])

	data, err := Download(context.Background(), server.Client(), entry)
	if err != nil || string(data) != string(payload) {
		t.Fatalf("download = %q, error = %v", data, err)
	}

	entry.SHA256 = strings.Repeat("0", 64)
	if _, err := Download(context.Background(), server.Client(), entry); err == nil {
		t.Fatal("a wrong hash should reject the artifact")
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
