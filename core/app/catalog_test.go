package app

import (
	"archive/zip"
	"bytes"
	"context"
	"crypto/ed25519"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/playnux/core/api/system"
	"github.com/playnux/core/catalog"
	"github.com/playnux/core/plugins/api"
)

func pluginArchive(t *testing.T, manifest pluginapi.Manifest, so []byte) []byte {
	t.Helper()
	var buffer bytes.Buffer
	writer := zip.NewWriter(&buffer)
	manifestFile, err := writer.Create("plugin.json")
	if err != nil {
		t.Fatal(err)
	}
	if err := json.NewEncoder(manifestFile).Encode(manifest); err != nil {
		t.Fatal(err)
	}
	soFile, err := writer.Create("plugin.so")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := soFile.Write(so); err != nil {
		t.Fatal(err)
	}
	if err := writer.Close(); err != nil {
		t.Fatal(err)
	}
	return buffer.Bytes()
}

func testPluginManifest(id string) pluginapi.Manifest {
	return pluginapi.Manifest{
		APIVersion: pluginapi.SupportedAPIVersion,
		ID:         id,
		Name:       id,
		Version:    "1.0.0",
		Kind:       pluginapi.KindStore,
	}
}

var testCatalogSigningKey = func() ed25519.PrivateKey {
	seed := make([]byte, ed25519.SeedSize)
	seed[0] = 11
	return ed25519.NewKeyFromSeed(seed)
}()

func testCatalogKeys() map[string]ed25519.PublicKey {
	return map[string]ed25519.PublicKey{"test-key": testCatalogSigningKey.Public().(ed25519.PublicKey)}
}

func signedCatalogEntry(entry catalog.RegistryEntry) catalog.RegistryEntry {
	signed, err := catalog.SignEntry(entry, "test-key", testCatalogSigningKey)
	if err != nil {
		panic(err)
	}
	return signed
}

func catalogServer(t *testing.T, archive []byte, manifest pluginapi.Manifest) *httptest.Server {
	t.Helper()
	digest := sha256.Sum256(archive)
	mux := http.NewServeMux()
	var server *httptest.Server
	mux.HandleFunc("/registry.json", func(w http.ResponseWriter, r *http.Request) {
		registry := catalog.Registry{
			SchemaVersion: 1,
			Entries: []catalog.RegistryEntry{signedCatalogEntry(catalog.RegistryEntry{
				ID:          manifest.ID,
				Name:        manifest.Name,
				Category:    catalog.CategoryStore,
				Version:     manifest.Version,
				DownloadURL: server.URL + "/plugin.zip",
				SHA256:      hex.EncodeToString(digest[:]),
			})},
		}
		_ = json.NewEncoder(w).Encode(registry)
	})
	mux.HandleFunc("/plugin.zip", func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write(archive)
	})
	server = httptest.NewTLSServer(mux)
	return server
}

func catalogServerCustom(t *testing.T, archive []byte, manifest pluginapi.Manifest, mutate func(*catalog.RegistryEntry), key ed25519.PrivateKey) *httptest.Server {
	t.Helper()
	digest := sha256.Sum256(archive)
	mux := http.NewServeMux()
	var server *httptest.Server
	mux.HandleFunc("/registry.json", func(w http.ResponseWriter, r *http.Request) {
		entry := catalog.RegistryEntry{
			ID:          manifest.ID,
			Name:        manifest.Name,
			Category:    catalog.CategoryStore,
			Version:     manifest.Version,
			DownloadURL: server.URL + "/plugin.zip",
			SHA256:      hex.EncodeToString(digest[:]),
		}
		if mutate != nil {
			mutate(&entry)
		}
		if key != nil {
			signed, err := catalog.SignEntry(entry, "test-key", key)
			if err != nil {
				panic(err)
			}
			entry = signed
		}
		registry := catalog.Registry{SchemaVersion: 1, Entries: []catalog.RegistryEntry{entry}}
		_ = json.NewEncoder(w).Encode(registry)
	})
	mux.HandleFunc("/plugin.zip", func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write(archive)
	})
	server = httptest.NewTLSServer(mux)
	return server
}

func newCatalogApp(t *testing.T, pluginDir string) *App {
	t.Helper()
	if err := os.MkdirAll(pluginDir, 0o700); err != nil {
		t.Fatal(err)
	}
	core, err := NewWithProviders(":memory:", nil, nil)
	if err != nil {
		t.Fatalf("NewWithProviders: %v", err)
	}
	core.catalogSigningKeys = testCatalogKeys()
	t.Cleanup(func() { _ = core.Close() })
	return core
}

func TestPluginCatalogInstallsAndRemovesVerifiedPackage(t *testing.T) {
	pluginDir := t.TempDir()
	manifest := testPluginManifest("demo-store")
	archive := pluginArchive(t, manifest, []byte("fake so"))
	server := catalogServer(t, archive, manifest)
	defer server.Close()

	t.Setenv("PLAYNUX_PLUGIN_DIR", pluginDir)
	t.Setenv("PLAYNUX_CATALOG_URL", server.URL+"/registry.json")
	core := newCatalogApp(t, pluginDir)
	core.catalogClient = server.Client()
	ctx := context.Background()

	list, err := core.GetPluginCatalog(ctx)
	if err != nil {
		t.Fatalf("PluginCatalog: %v", err)
	}
	if list.Warning != "" || len(list.Items) != 1 || list.Items[0].Installed {
		t.Fatalf("initial catalog = %+v", list)
	}

	if err := core.InstallPlugin(ctx, PluginInstallRequest{Origin: system.PluginOriginCatalog, ID: "demo-store"}); err != nil {
		t.Fatalf("InstallPlugin: %v", err)
	}
	installed, err := os.ReadFile(filepath.Join(pluginDir, "demo-store", "plugin.json"))
	if err != nil {
		t.Fatalf("plugin.json was not installed: %v", err)
	}
	if !strings.Contains(string(installed), `"demo-store"`) {
		t.Fatalf("unexpected plugin.json: %s", installed)
	}

	list, err = core.GetPluginCatalog(ctx)
	if err != nil {
		t.Fatalf("PluginCatalog after install: %v", err)
	}
	if len(list.Items) != 1 || !list.Items[0].Installed || list.Items[0].InstalledVersion != "1.0.0" {
		t.Fatalf("catalog after install = %+v", list)
	}

	if err := core.RemovePlugin(ctx, "demo-store"); err != nil {
		t.Fatalf("RemovePlugin: %v", err)
	}
	if _, err := os.Stat(filepath.Join(pluginDir, "demo-store")); !os.IsNotExist(err) {
		t.Fatalf("plugin is still on disk after removal: %v", err)
	}
	if err := core.RemovePlugin(ctx, "demo-store"); err == nil {
		t.Fatal("removing a missing plugin should fail")
	}
}

func TestInstallPluginPackageFromDisk(t *testing.T) {
	pluginDir := t.TempDir()
	manifest := testPluginManifest("local-store")
	archive := pluginArchive(t, manifest, []byte("fake so"))
	packagePath := filepath.Join(t.TempDir(), "local-store.zip")
	if err := os.WriteFile(packagePath, archive, 0o600); err != nil {
		t.Fatal(err)
	}

	t.Setenv("PLAYNUX_PLUGIN_DIR", pluginDir)
	core := newCatalogApp(t, pluginDir)
	if err := core.InstallPlugin(context.Background(), PluginInstallRequest{Origin: system.PluginOriginPackage, Path: packagePath}); err != nil {
		t.Fatalf("InstallPlugin package: %v", err)
	}
	installed, err := os.ReadFile(filepath.Join(pluginDir, "local-store", "plugin.json"))
	if err != nil {
		t.Fatalf("plugin.json was not installed: %v", err)
	}
	if !strings.Contains(string(installed), `"local-store"`) {
		t.Fatalf("unexpected plugin.json: %s", installed)
	}
	if _, err := os.Stat(filepath.Join(pluginDir, "local-store", "plugin.so")); err != nil {
		t.Fatalf("plugin.so was not installed: %v", err)
	}
}

func TestPluginCatalogRejectsPackageWithWrongID(t *testing.T) {
	pluginDir := t.TempDir()
	archive := pluginArchive(t, testPluginManifest("another-store"), []byte("fake so"))
	server := catalogServer(t, archive, testPluginManifest("demo-store"))
	defer server.Close()

	t.Setenv("PLAYNUX_PLUGIN_DIR", pluginDir)
	t.Setenv("PLAYNUX_CATALOG_URL", server.URL+"/registry.json")
	core := newCatalogApp(t, pluginDir)
	core.catalogClient = server.Client()

	err := core.InstallPlugin(context.Background(), PluginInstallRequest{Origin: system.PluginOriginCatalog, ID: "demo-store"})
	if err == nil || !strings.Contains(err.Error(), "declares plugin") {
		t.Fatalf("package with a swapped id = %v", err)
	}
	if _, statErr := os.Stat(filepath.Join(pluginDir, "demo-store")); !os.IsNotExist(statErr) {
		t.Fatalf("invalid install left files behind: %v", statErr)
	}
}

func TestInstallPluginRequiresValidOrigin(t *testing.T) {
	pluginDir := t.TempDir()
	t.Setenv("PLAYNUX_PLUGIN_DIR", pluginDir)
	core := newCatalogApp(t, pluginDir)
	ctx := context.Background()
	if err := core.InstallPlugin(ctx, PluginInstallRequest{}); err == nil {
		t.Fatal("missing origin should fail")
	}
	if err := core.InstallPlugin(ctx, PluginInstallRequest{Origin: system.PluginOriginCatalog}); err == nil {
		t.Fatal("catalog install without ID should fail")
	}
	if err := core.InstallPlugin(ctx, PluginInstallRequest{Origin: system.PluginOriginPackage}); err == nil {
		t.Fatal("package install without path should fail")
	}
	if err := core.InstallPlugin(ctx, PluginInstallRequest{Origin: "other", ID: "demo-store"}); err == nil {
		t.Fatal("unknown origin should fail")
	}
}

func TestExtractPackageRejectsUnsafePaths(t *testing.T) {
	var buffer bytes.Buffer
	writer := zip.NewWriter(&buffer)
	file, err := writer.Create("../escape.txt")
	if err != nil {
		t.Fatal(err)
	}
	_, _ = file.Write([]byte("nope"))
	if err := writer.Close(); err != nil {
		t.Fatal(err)
	}
	if err := extractPackage(buffer.Bytes(), t.TempDir()); err == nil {
		t.Fatal("path with .. should be rejected")
	}
}

func themeArchive(t *testing.T, manifest pluginapi.Manifest, files map[string]string) []byte {
	t.Helper()
	var buffer bytes.Buffer
	writer := zip.NewWriter(&buffer)
	manifestFile, err := writer.Create("plugin.json")
	if err != nil {
		t.Fatal(err)
	}
	if err := json.NewEncoder(manifestFile).Encode(manifest); err != nil {
		t.Fatal(err)
	}
	for name, content := range files {
		file, err := writer.Create(name)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := file.Write([]byte(content)); err != nil {
			t.Fatal(err)
		}
	}
	if err := writer.Close(); err != nil {
		t.Fatal(err)
	}
	return buffer.Bytes()
}

func testThemeManifest() pluginapi.Manifest {
	return pluginapi.Manifest{
		APIVersion: pluginapi.SupportedAPIVersion,
		ID:         "steam-theme",
		Name:       "Steam",
		Version:    "1.0.0",
		Kind:       pluginapi.KindTheme,
		Style:      "theme.css",
	}
}

func installThemePackage(t *testing.T, core *App, archive []byte) error {
	t.Helper()
	packagePath := filepath.Join(t.TempDir(), "theme.zip")
	if err := os.WriteFile(packagePath, archive, 0o600); err != nil {
		t.Fatal(err)
	}
	return core.InstallPlugin(context.Background(), PluginInstallRequest{Origin: system.PluginOriginPackage, Path: packagePath})
}

func TestThemePackageInstallsNextToPlugins(t *testing.T) {
	pluginDir := filepath.Join(t.TempDir(), "plugins")
	archive := themeArchive(t, testThemeManifest(), map[string]string{"theme.css": "body{--accent:#66c0f4}"})
	t.Setenv("PLAYNUX_PLUGIN_DIR", pluginDir)
	core := newCatalogApp(t, pluginDir)

	if err := installThemePackage(t, core, archive); err != nil {
		t.Fatalf("install theme: %v", err)
	}
	themesDir, err := ThemesDir()
	if err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(themesDir, "steam-theme", "theme.css")); err != nil {
		t.Fatalf("theme.css was not installed: %v", err)
	}
	if _, err := os.Stat(filepath.Join(pluginDir, "steam-theme")); !os.IsNotExist(err) {
		t.Fatalf("theme was installed as a plugin: %v", err)
	}

	themes, err := core.Themes(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if len(themes) != 2 || themes[1].ID != ThemePluginPrefix+"steam-theme" || themes[1].Stylesheet != "/plugin-theme/steam-theme.css?v=1.0.0" {
		t.Fatalf("themes = %+v", themes)
	}

	if err := core.RemovePlugin(context.Background(), "steam-theme"); err != nil {
		t.Fatalf("remove theme: %v", err)
	}
	if _, err := os.Stat(filepath.Join(themesDir, "steam-theme")); !os.IsNotExist(err) {
		t.Fatalf("theme is still on disk: %v", err)
	}
}

func TestPluginCatalogRejectsVersionMismatchAndBadArtifacts(t *testing.T) {
	root := t.TempDir()
	pluginDir := filepath.Join(root, "plugins")
	if err := os.MkdirAll(pluginDir, 0o700); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PLAYNUX_PLUGIN_DIR", pluginDir)
	core := newCatalogApp(t, pluginDir)
	ctx := context.Background()

	v1 := testPluginManifest("demo-store")
	v1Path := filepath.Join(root, "demo-v1.zip")
	if err := os.WriteFile(v1Path, pluginArchive(t, v1, []byte("so v1")), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := core.InstallPlugin(ctx, PluginInstallRequest{Origin: system.PluginOriginPackage, Path: v1Path}); err != nil {
		t.Fatalf("install v1: %v", err)
	}

	v11 := testPluginManifest("demo-store")
	v11.Version = "1.1.0"
	v111 := v11
	v111.Version = "1.1.1"
	goodArchive := pluginArchive(t, v11, []byte("so v11"))
	wrongVersionArchive := pluginArchive(t, v111, []byte("so v111"))
	truncated := goodArchive[:len(goodArchive)/2]
	otherKey := ed25519.NewKeyFromSeed([]byte{99, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0})

	cases := []struct {
		name     string
		archive  []byte
		manifest pluginapi.Manifest
		mutate   func(*catalog.RegistryEntry)
		key      ed25519.PrivateKey
		want     string
	}{
		{"manifest version differs from catalog", wrongVersionArchive, v11, nil, testCatalogSigningKey, "declares version"},
		{"hash mismatch", goodArchive, v11, func(entry *catalog.RegistryEntry) { entry.SHA256 = strings.Repeat("0", 64) }, testCatalogSigningKey, "SHA-256"},
		{"invalid signature", goodArchive, v11, nil, otherKey, "signature"},
		{"unsigned entry", goodArchive, v11, nil, nil, "signature"},
		{"truncated zip", truncated, v11, nil, testCatalogSigningKey, "invalid zip"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			server := catalogServerCustom(t, tc.archive, tc.manifest, tc.mutate, tc.key)
			defer server.Close()
			t.Setenv("PLAYNUX_CATALOG_URL", server.URL+"/registry.json")
			core.catalogClient = server.Client()
			err := core.InstallPlugin(ctx, PluginInstallRequest{Origin: system.PluginOriginCatalog, ID: "demo-store"})
			if err == nil || !strings.Contains(strings.ToLower(err.Error()), strings.ToLower(tc.want)) {
				t.Fatalf("install error = %v, want substring %q", err, tc.want)
			}
			manifestData, readErr := os.ReadFile(filepath.Join(pluginDir, "demo-store", "plugin.json"))
			if readErr != nil || !strings.Contains(string(manifestData), `"1.0.0"`) {
				t.Fatalf("previous manifest was changed: %s (%v)", manifestData, readErr)
			}
			soData, readErr := os.ReadFile(filepath.Join(pluginDir, "demo-store", "plugin.so"))
			if readErr != nil || string(soData) != "so v1" {
				t.Fatalf("previous binary was changed: %q (%v)", soData, readErr)
			}
			entries, readErr := os.ReadDir(root)
			if readErr != nil {
				t.Fatal(readErr)
			}
			for _, entry := range entries {
				if strings.HasPrefix(entry.Name(), ".install-package-") {
					t.Fatalf("failed install left staging folder %s", entry.Name())
				}
			}
		})
	}
}

func TestLocalPackageInstallRejectsOversizedFutureAPITruncatedAndFuturePackage(t *testing.T) {
	root := t.TempDir()
	pluginDir := filepath.Join(root, "plugins")
	if err := os.MkdirAll(pluginDir, 0o700); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PLAYNUX_PLUGIN_DIR", pluginDir)
	core := newCatalogApp(t, pluginDir)
	ctx := context.Background()

	overSized := filepath.Join(root, "huge.zip")
	file, err := os.Create(overSized)
	if err != nil {
		t.Fatal(err)
	}
	if err := file.Truncate((128 << 20) + 1); err != nil {
		_ = file.Close()
		t.Fatal(err)
	}
	if err := file.Close(); err != nil {
		t.Fatal(err)
	}
	if err := core.InstallPlugin(ctx, PluginInstallRequest{Origin: system.PluginOriginPackage, Path: overSized}); err == nil || !strings.Contains(err.Error(), "exceeds") {
		t.Fatalf("oversized package error = %v", err)
	}

	future := testPluginManifest("future-store")
	future.APIVersion = pluginapi.SupportedAPIVersion + 1
	futurePath := filepath.Join(root, "future.zip")
	if err := os.WriteFile(futurePath, pluginArchive(t, future, []byte("so future")), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := core.InstallPlugin(ctx, PluginInstallRequest{Origin: system.PluginOriginPackage, Path: futurePath}); err == nil || !strings.Contains(strings.ToLower(err.Error()), "api") {
		t.Fatalf("future API package error = %v", err)
	}

	local := testPluginManifest("truncated-store")
	archive := pluginArchive(t, local, []byte("so"))
	truncatedPath := filepath.Join(root, "truncated.zip")
	if err := os.WriteFile(truncatedPath, archive[:len(archive)/2], 0o600); err != nil {
		t.Fatal(err)
	}
	if err := core.InstallPlugin(ctx, PluginInstallRequest{Origin: system.PluginOriginPackage, Path: truncatedPath}); err == nil || !strings.Contains(err.Error(), "invalid zip") {
		t.Fatalf("truncated package error = %v", err)
	}

	for _, id := range []string{"future-store", "truncated-store"} {
		if _, err := os.Stat(filepath.Join(pluginDir, id)); !os.IsNotExist(err) {
			t.Fatalf("rejected package %s left files behind: %v", id, err)
		}
	}
}

func TestThemePackageRejectsCodeAndMissingStylesheet(t *testing.T) {
	tests := []struct {
		name    string
		files   map[string]string
		wantErr string
	}{
		{"missing stylesheet", map[string]string{"other.css": "body{}"}, "theme.css"},
		{"ships code", map[string]string{"theme.css": "body{}", "plugin.so": "fake"}, "ships code"},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			pluginDir := filepath.Join(t.TempDir(), "plugins")
			t.Setenv("PLAYNUX_PLUGIN_DIR", pluginDir)
			core := newCatalogApp(t, pluginDir)
			err := installThemePackage(t, core, themeArchive(t, testThemeManifest(), test.files))
			if err == nil || !strings.Contains(err.Error(), test.wantErr) {
				t.Fatalf("error = %v, expected it to mention %q", err, test.wantErr)
			}
		})
	}
}

func TestPluginCatalogReportsUnavailableInvalidAndTimeoutRegistry(t *testing.T) {
	root := t.TempDir()
	pluginDir := filepath.Join(root, "plugins")
	if err := os.MkdirAll(pluginDir, 0o700); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PLAYNUX_PLUGIN_DIR", pluginDir)
	core := newCatalogApp(t, pluginDir)
	ctx := context.Background()

	cases := []struct {
		name    string
		handler http.HandlerFunc
	}{
		{"unavailable", func(w http.ResponseWriter, _ *http.Request) { http.Error(w, "down", http.StatusServiceUnavailable) }},
		{"invalid json", func(w http.ResponseWriter, _ *http.Request) { _, _ = w.Write([]byte("{not json")) }},
		{"timeout", func(w http.ResponseWriter, r *http.Request) {
			select {
			case <-time.After(300 * time.Millisecond):
			case <-r.Context().Done():
			}
		}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			server := httptest.NewTLSServer(tc.handler)
			defer server.Close()
			t.Setenv("PLAYNUX_CATALOG_URL", server.URL+"/registry.json")
			core.catalogClient = server.Client()
			callCtx := ctx
			cancel := func() {}
			if tc.name == "timeout" {
				callCtx, cancel = context.WithTimeout(ctx, 60*time.Millisecond)
			}
			defer cancel()
			list, err := core.GetPluginCatalog(callCtx)
			if err != nil {
				t.Fatalf("GetPluginCatalog should degrade to a warning: %v", err)
			}
			if list.Warning == "" {
				t.Fatalf("catalog warning is empty: %+v", list)
			}
			notifications, err := core.GetNotifications(ctx)
			if err != nil {
				t.Fatal(err)
			}
			found := false
			for _, note := range notifications {
				if note.Kind == "catalog" && note.Message != "" {
					found = true
				}
			}
			if !found {
				t.Fatalf("catalog warning was not consolidated into notifications: %+v", notifications)
			}
		})
	}
}
