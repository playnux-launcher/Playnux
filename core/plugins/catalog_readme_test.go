package plugins

import (
	"context"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/playnux/core/catalog"
)

func TestCatalogServiceLoadsReadmeAndReturnsBaseURL(t *testing.T) {
	readmeBody := "# Example\n\n![preview](images/preview.png)\n"
	var server *httptest.Server
	server = httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/registry.json" {
			sum := sha256.Sum256([]byte("artifact"))
			registry := catalog.Registry{SchemaVersion: 1, Entries: []catalog.RegistryEntry{{
				ID: "store-x", Name: "Store X", Category: catalog.CategoryStore, Version: "1.0.0",
				DownloadURL: "https://example.com/store-x.zip", SHA256: hex.EncodeToString(sum[:]),
				Signature: base64.StdEncoding.EncodeToString(make([]byte, 64)),
				ReadmeURL: server.URL + "/store-x/README.md",
			}}}
			_ = json.NewEncoder(w).Encode(registry)
			return
		}
		if r.URL.Path == "/store-x/README.md" {
			_, _ = w.Write([]byte(readmeBody))
			return
		}
		http.NotFound(w, r)
	}))
	defer server.Close()
	t.Setenv("PLAYNUX_CATALOG_URL", server.URL+"/registry.json")

	service := CatalogService{HTTP: server.Client()}
	got, err := service.Readme(context.Background(), "store-x")
	if err != nil {
		t.Fatal(err)
	}
	if got.Markdown != readmeBody || got.BaseURL != server.URL+"/store-x/README.md" {
		t.Fatalf("Readme() = %#v", got)
	}
}
