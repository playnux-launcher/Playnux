package app

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"

	"github.com/playnux/core/api/system"
	"github.com/playnux/core/catalog"
	"github.com/playnux/core/plugins/api"
)

func serveTheme(t *testing.T, core *App, path string) *httptest.ResponseRecorder {
	t.Helper()
	handler := core.ServeAssets(http.NotFoundHandler())
	request := httptest.NewRequest(http.MethodGet, path, nil)
	recorder := httptest.NewRecorder()
	handler.ServeHTTP(recorder, request)
	return recorder
}

// themeCatalogServer approves one theme package the way the real catalog does.
func themeCatalogServer(t *testing.T, archive []byte, manifest pluginapi.Manifest) *httptest.Server {
	t.Helper()
	digest := sha256.Sum256(archive)
	mux := http.NewServeMux()
	var server *httptest.Server
	mux.HandleFunc("/registry.json", func(w http.ResponseWriter, r *http.Request) {
		_ = json.NewEncoder(w).Encode(catalog.Registry{
			SchemaVersion: 1,
			Entries: []catalog.RegistryEntry{signedCatalogEntry(catalog.RegistryEntry{
				ID:          manifest.ID,
				Name:        manifest.Name,
				Category:    catalog.CategoryTheme,
				Version:     manifest.Version,
				DownloadURL: server.URL + "/theme.zip",
				SHA256:      hex.EncodeToString(digest[:]),
			})},
		})
	})
	mux.HandleFunc("/theme.zip", func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write(archive)
	})
	server = httptest.NewTLSServer(mux)
	return server
}

func TestPluginCatalogInstallsTheme(t *testing.T) {
	pluginDir := filepath.Join(t.TempDir(), "plugins")
	manifest := testThemeManifest()
	archive := themeArchive(t, manifest, map[string]string{"theme.css": "body{--accent:#66c0f4}"})
	server := themeCatalogServer(t, archive, manifest)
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
	if len(list.Items) != 1 || list.Items[0].Category != "theme" || list.Items[0].Installed {
		t.Fatalf("catalog = %+v", list)
	}
	if err := core.InstallPlugin(ctx, PluginInstallRequest{Origin: system.PluginOriginCatalog, ID: manifest.ID}); err != nil {
		t.Fatalf("InstallPlugin: %v", err)
	}
	themes, err := core.Themes(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if len(themes) != 2 || themes[1].ID != ThemePluginPrefix+manifest.ID {
		t.Fatalf("themes = %+v", themes)
	}
	if err := core.RemovePlugin(ctx, manifest.ID); err != nil {
		t.Fatalf("RemovePlugin: %v", err)
	}
	themes, _ = core.Themes(ctx)
	if len(themes) != 1 || !themes[0].Builtin {
		t.Fatalf("themes after removal = %+v", themes)
	}
}

func TestServeThemeStylesheet(t *testing.T) {
	pluginDir := filepath.Join(t.TempDir(), "plugins")
	archive := themeArchive(t, testThemeManifest(), map[string]string{"theme.css": ":root{--accent:#66c0f4}"})
	t.Setenv("PLAYNUX_PLUGIN_DIR", pluginDir)
	core := newCatalogApp(t, pluginDir)
	if err := installThemePackage(t, core, archive); err != nil {
		t.Fatalf("install theme: %v", err)
	}

	response := serveTheme(t, core, "/plugin-theme/steam-theme.css")
	if response.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200", response.Code)
	}
	if contentType := response.Header().Get("Content-Type"); !strings.HasPrefix(contentType, "text/css") {
		t.Fatalf("content type = %q", contentType)
	}
	if body := response.Body.String(); !strings.Contains(body, "--accent:#66c0f4") {
		t.Fatalf("body = %q", body)
	}

	for _, path := range []string{
		"/plugin-theme/unknown.css",
		"/plugin-theme/../plugin.json",
		"/plugin-theme/steam-theme/theme.css",
		"/plugin-theme/steam-theme.png",
	} {
		if response := serveTheme(t, core, path); response.Code != http.StatusNotFound {
			t.Fatalf("%s: status = %d, want 404", path, response.Code)
		}
	}

	// Every other request keeps going to the embedded frontend.
	next := httptest.NewRecorder()
	fallback := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { w.WriteHeader(http.StatusNoContent) })
	request := httptest.NewRequest(http.MethodGet, "/index.html", nil)
	core.ServeAssets(fallback).ServeHTTP(next, request)
	if next.Code != http.StatusNoContent {
		t.Fatalf("fallback status = %d", next.Code)
	}
}

func TestInstallThemeFrontend(t *testing.T) {
	pluginDir := filepath.Join(t.TempDir(), "plugins")
	t.Setenv("PLAYNUX_PLUGIN_DIR", pluginDir)
	manifest := testThemeManifest()
	manifest.Style = ""
	manifest.Entry = "index.html"
	manifest.Surface = pluginapi.SurfaceBoth
	archive := themeArchive(t, manifest, map[string]string{
		"index.html":        "<script type=module src=assets/gallery.js></script>",
		"assets/gallery.js": "export const gallery = true;",
		"unlisted.html":     "<p>Not the entry</p>",
	})
	core := newCatalogApp(t, pluginDir)
	if err := installThemePackage(t, core, archive); err != nil {
		t.Fatal(err)
	}
	themes, err := core.Themes(context.Background())
	if err != nil || len(themes) != 2 || themes[1].Entry == "" || themes[1].Stylesheet != "" {
		t.Fatalf("Themes: %+v, %v", themes, err)
	}
	entry := serveTheme(t, core, themes[1].Entry)
	if entry.Code != http.StatusOK || !strings.Contains(entry.Header().Get("Content-Security-Policy"), "sandbox allow-scripts") {
		t.Fatalf("entry status = %d, headers = %v", entry.Code, entry.Header())
	}
	base := "/theme-view/" + manifest.ID + "/"
	script := serveTheme(t, core, base+"assets/gallery.js")
	if script.Code != http.StatusOK || script.Header().Get("Access-Control-Allow-Origin") != "null" {
		t.Fatalf("script status = %d, headers = %v", script.Code, script.Header())
	}
	for _, suffix := range []string{"plugin.json", "unlisted.html", "../index.html", "assets/../../index.html"} {
		if response := serveTheme(t, core, base+suffix); response.Code != http.StatusNotFound {
			t.Errorf("%s: got %d, want 404", suffix, response.Code)
		}
	}
}
