package plugins

import (
	"context"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"

	"github.com/playnux/core/catalog"
	pluginapi "github.com/playnux/core/plugins/api"
	pluginhost "github.com/playnux/core/plugins/host"
)

func writeInstalledPlugin(t *testing.T, dir, id, version string, apiVersion int) {
	t.Helper()
	folder := filepath.Join(dir, id)
	if err := os.MkdirAll(folder, 0o700); err != nil {
		t.Fatal(err)
	}
	manifest := pluginapi.Manifest{
		APIVersion: apiVersion,
		ID:         id,
		Name:       id,
		Version:    version,
		Kind:       pluginapi.KindStore,
	}
	data, err := json.Marshal(manifest)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(folder, "plugin.json"), data, 0o600); err != nil {
		t.Fatal(err)
	}
}

func catalogRegistryServer(t *testing.T, entries ...catalog.RegistryEntry) *httptest.Server {
	t.Helper()
	server := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/registry.json" {
			http.NotFound(w, r)
			return
		}
		registry := catalog.Registry{SchemaVersion: 1, Entries: entries}
		_ = json.NewEncoder(w).Encode(registry)
	}))
	t.Cleanup(server.Close)
	return server
}

func testCatalogEntry(id, version string) catalog.RegistryEntry {
	sum := sha256.Sum256([]byte(id + "@" + version))
	return catalog.RegistryEntry{
		ID: id, Name: id, Category: catalog.CategoryStore, Version: version,
		DownloadURL: "https://example.com/" + id + ".zip",
		SHA256:      hex.EncodeToString(sum[:]),
		Signature:   base64.StdEncoding.EncodeToString(make([]byte, 64)),
	}
}

func TestCatalogListUsesSemverForUpdates(t *testing.T) {
	pluginDir := t.TempDir()
	writeInstalledPlugin(t, pluginDir, "old-plugin", "1.0.0", pluginapi.SupportedAPIVersion)
	writeInstalledPlugin(t, pluginDir, "ahead-plugin", "2.0.0", pluginapi.SupportedAPIVersion)

	server := catalogRegistryServer(t,
		testCatalogEntry("old-plugin", "1.2.0"),
		testCatalogEntry("ahead-plugin", "1.5.0"),
		testCatalogEntry("new-plugin", "1.0.0"),
	)
	t.Setenv("PLAYNUX_CATALOG_URL", server.URL+"/registry.json")

	service := CatalogService{HTTP: server.Client(), PluginDir: func() (string, error) { return pluginDir, nil }}
	list, err := service.List(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	byID := make(map[string]CatalogItem, len(list.Items))
	for _, item := range list.Items {
		byID[item.ID] = item
	}
	if got := byID["old-plugin"]; !got.Installed || got.InstalledVersion != "1.0.0" || !got.UpdateAvailable {
		t.Fatalf("older installed plugin = %+v", got)
	}
	if got := byID["ahead-plugin"]; !got.Installed || got.InstalledVersion != "2.0.0" || got.UpdateAvailable {
		t.Fatalf("newer installed plugin must not offer a downgrade = %+v", got)
	}
	if got := byID["new-plugin"]; got.Installed || got.UpdateAvailable {
		t.Fatalf("missing plugin = %+v", got)
	}
}

func TestCatalogListUsesInstalledPluginIconAsset(t *testing.T) {
	pluginDir := t.TempDir()
	folder := filepath.Join(pluginDir, "steam")
	if err := os.MkdirAll(folder, 0o700); err != nil {
		t.Fatal(err)
	}
	manifest := pluginapi.Manifest{APIVersion: pluginapi.SupportedAPIVersion, ID: "steam", Name: "Steam", Version: "1.0.0", Kind: pluginapi.KindStore, Icon: "assets/icon.png"}
	data, err := json.Marshal(manifest)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(folder, "plugin.json"), data, 0o600); err != nil {
		t.Fatal(err)
	}
	server := catalogRegistryServer(t, testCatalogEntry("steam", "1.0.0"))
	t.Setenv("PLAYNUX_CATALOG_URL", server.URL+"/registry.json")
	service := CatalogService{HTTP: server.Client(), PluginDir: func() (string, error) { return pluginDir, nil }}
	list, err := service.List(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if len(list.Items) != 1 || list.Items[0].Icon != "/plugin-page/steam/assets/icon.png" {
		t.Fatalf("catalog icon should use the installed package asset, got %+v", list.Items)
	}
}

func TestCatalogListShowsIncompatibleInstalledPlugin(t *testing.T) {
	pluginDir := t.TempDir()
	futureAPI := pluginapi.SupportedAPIVersion + 1
	writeInstalledPlugin(t, pluginDir, "future-plugin", "0.2.0", futureAPI)

	server := catalogRegistryServer(t, testCatalogEntry("future-plugin", "0.3.0"))
	t.Setenv("PLAYNUX_CATALOG_URL", server.URL+"/registry.json")

	installed, failures := pluginhost.ScanInstalled(pluginDir)
	if len(installed) != 1 || len(failures) != 0 {
		t.Fatalf("ScanInstalled() = %+v, failures = %+v", installed, failures)
	}
	if installed[0].Compatible {
		t.Fatalf("future apiVersion was reported as compatible: %+v", installed[0])
	}

	service := CatalogService{HTTP: server.Client(), PluginDir: func() (string, error) { return pluginDir, nil }}
	list, err := service.List(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if len(list.Items) != 1 {
		t.Fatalf("items = %+v", list.Items)
	}
	item := list.Items[0]
	if !item.Installed || item.InstalledVersion != "0.2.0" || item.InstalledAPIVersion != futureAPI {
		t.Fatalf("installed fields = %+v", item)
	}
	if !item.Incompatible || item.UpdateAvailable {
		t.Fatalf("incompatible plugin must block the update = %+v", item)
	}
}
