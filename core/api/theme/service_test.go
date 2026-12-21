package theme

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/playnux/core/plugins/api"
)

func TestThemeValueNormalization(t *testing.T) {
	for input, want := range map[string]string{
		"theme-playnite-dark": "theme-playnite-dark",
		" theme-steam-theme ": "theme-steam-theme",
		"neon":                BuiltinThemeID,
		"theme-../bad":        BuiltinThemeID,
	} {
		if got := NormalizeThemeValue(input); got != want {
			t.Errorf("NormalizeThemeValue(%q) = %q, want %q", input, got, want)
		}
	}
	if got := NormalizeBigPictureTheme(" theme-cinema "); got != "theme-cinema" {
		t.Fatalf("NormalizeBigPictureTheme() = %q", got)
	}
	if got := NormalizeBigPictureTheme("theme-../bad"); got != "" {
		t.Fatalf("invalid Big Picture theme normalized to %q", got)
	}
	if err := ValidateTheme("neon"); err == nil {
		t.Fatal("ValidateTheme accepted an unknown theme")
	}
}

func TestServiceListsThemesAndServesDeclaredAssets(t *testing.T) {
	root := t.TempDir()
	writeTheme(t, root, "z-theme", "Zulu", "index.html", "body{color:blue}")
	writeTheme(t, root, "a-theme", "Alpha", "index.html", "body{color:red}")
	service := &Service{dir: root}

	items, err := service.List(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	gotIDs := []string{items[0].ID, items[1].ID, items[2].ID}
	wantIDs := []string{BuiltinThemeID, "theme-a-theme", "theme-z-theme"}
	if !reflect.DeepEqual(gotIDs, wantIDs) {
		t.Fatalf("theme order = %v, want %v", gotIDs, wantIDs)
	}
	if items[0].Entry != "" {
		t.Fatalf("builtin Entry = %q, want native rendering with no iframe entry", items[0].Entry)
	}
	if !service.ThemeAvailable("theme-a-theme") || service.BigPictureThemeAvailable("theme-a-theme") {
		t.Fatal("app-only theme surface availability is wrong")
	}

	handler := service.ServeAssets(http.NotFoundHandler())
	for path, want := range map[string]string{
		"/plugin-theme/a-theme.css":      "body{color:red}",
		"/theme-view/a-theme/index.html": "<!doctype html>",
	} {
		response := httptest.NewRecorder()
		handler.ServeHTTP(response, httptest.NewRequest(http.MethodGet, path, nil))
		if response.Code != http.StatusOK || !contains(response.Body.String(), want) {
			t.Errorf("GET %s: status %d, body %q", path, response.Code, response.Body.String())
		}
	}
}

func TestBuiltinThemeAssetsUseEmbeddedFallbackWithSandboxHeaders(t *testing.T) {
	service := &Service{dir: t.TempDir(), builtinAssets: builtinManifestFS()}
	var served []string
	fallback := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		served = append(served, r.URL.Path)
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte("embedded asset"))
	})
	handler := service.ServeAssets(fallback)

	for path, contentType := range map[string]string{
		"/theme-view/theme-playnite-dark/entry.html":       "text/html; charset=utf-8",
		"/theme-view/theme-playnite-dark/assets/theme.css": "text/css; charset=utf-8",
		"/theme-view/theme-playnite-dark/assets/theme.js":  "text/javascript; charset=utf-8",
	} {
		response := httptest.NewRecorder()
		handler.ServeHTTP(response, httptest.NewRequest(http.MethodGet, path, nil))
		if response.Code != http.StatusOK || response.Body.String() != "embedded asset" {
			t.Errorf("GET %s: status=%d body=%q", path, response.Code, response.Body.String())
		}
		if got := response.Header().Get("Content-Type"); got != contentType {
			t.Errorf("GET %s Content-Type = %q, want %q", path, got, contentType)
		}
		if got := response.Header().Get("X-Content-Type-Options"); got != "nosniff" {
			t.Errorf("GET %s X-Content-Type-Options = %q", path, got)
		}
		if got := response.Header().Get("Content-Security-Policy"); !strings.Contains(got, "sandbox allow-scripts") || strings.Contains(got, "allow-same-origin") {
			t.Errorf("GET %s CSP = %q", path, got)
		}
		if got := response.Header().Get("Content-Security-Policy");
				!strings.Contains(got, "img-src 'self' wails: https: data: blob:;") || !strings.Contains(got, "font-src 'self' wails: data:;") {
			t.Errorf("GET %s CSP blocks local Wails images/fonts in opaque sandbox: %q", path, got)
		}
		if got := response.Header().Get("Access-Control-Allow-Origin"); got != "null" {
			t.Errorf("GET %s Access-Control-Allow-Origin = %q", path, got)
		}
	}
	if len(served) != 3 {
		t.Fatalf("embedded fallback served %v; want 3 builtin assets", served)
	}

	for _, path := range []string{
		"/theme-view/not-playnux-dark/entry.html",
		"/theme-view/theme-playnite-dark/other.html",
		"/theme-view/theme-playnite-dark/plugin.json",
		"/theme-view/theme-playnite-dark/assets/../entry.html",
		"/theme-view/theme-playnite-dark/assets/../../secret.js",
	} {
		response := httptest.NewRecorder()
		handler.ServeHTTP(response, httptest.NewRequest(http.MethodGet, path, nil))
		if response.Code != http.StatusNotFound {
			t.Errorf("GET %s: status=%d, want 404", path, response.Code)
		}
	}
	if len(served) != 3 {
		t.Fatalf("invalid requests reached embedded fallback: %v", served)
	}
}

func TestBuiltinThemeAssetPathIsConfined(t *testing.T) {
	manifest, ok := (&Service{builtinAssets: builtinManifestFS()}).BuiltinManifest()
	if !ok {
		t.Fatal("valid embedded builtin manifest was rejected")
	}
	for requestPath, wantOK := range map[string]bool{
		BuiltinThemeEntry: true,
		"/theme-view/theme-playnite-dark/assets/theme.css":       true,
		"/theme-view/other-theme/entry.html":                     false,
		"/theme-view/theme-playnite-dark/plugin.json":            false,
		"/theme-view/theme-playnite-dark/other.html":             false,
		"/theme-view/theme-playnite-dark/assets/../entry.html":   false,
		"/theme-view/theme-playnite-dark/assets/../../secret.js": false,
		"/theme-view/theme-playnite-dark/assets\\..\\secret.js":  false,
		"/theme-view/theme-playnite-dark//entry.html":            false,
		"/theme-view/theme-playnite-dark/":                       false,
	} {
		_, gotOK := builtinThemeAsset(requestPath, manifest)
		if gotOK != wantOK {
			t.Errorf("builtinThemeAsset(%q) ok = %t, want %t", requestPath, gotOK, wantOK)
		}
	}
}

func TestBuiltinManifestUsesPackageMetadataWithoutActivatingEntry(t *testing.T) {
	service := &Service{dir: t.TempDir(), builtinAssets: fstest.MapFS{
		"plugin.json": &fstest.MapFile{Data: []byte(`{"apiVersion":3,"id":"theme-playnite-dark","name":"Playnux Dark Candidate","version":"0.4.0-test","description":"candidate","kind":"theme","entry":"entry.html","style":"theme.css","surface":"both"}`)},
	}}
	manifest, ok := service.BuiltinManifest()
	if !ok || manifest.Version != "0.4.0-test" {
		t.Fatalf("BuiltinManifest() = %#v, %t", manifest, ok)
	}
	items, err := service.List(context.Background())
	if err != nil || len(items) == 0 {
		t.Fatalf("List() = %v, %v", items, err)
	}
	if items[0].ID != BuiltinThemeID || items[0].Name != manifest.Name || items[0].Version != manifest.Version || items[0].Entry != BuiltinThemeEntry+"?v=0.4.0-test" || items[0].Stylesheet != "/plugin-theme/theme-playnite-dark.css?v=0.4.0-test" {
		t.Fatalf("built-in theme = %#v; want manifest-derived package routes", items[0])
	}

	invalid := &Service{builtinAssets: fstest.MapFS{
		"plugin.json": &fstest.MapFile{Data: []byte(`{"apiVersion":3,"id":"theme-wrong","name":"Wrong","version":"1.0.0","kind":"theme","entry":"entry.html","style":"theme.css","surface":"both"}`)},
	}}
	if _, ok := invalid.BuiltinManifest(); ok {
		t.Fatal("manifest with a different id was accepted as the embedded builtin")
	}
}

func builtinManifestFS() fstest.MapFS {
	return fstest.MapFS{"plugin.json": &fstest.MapFile{Data: []byte(`{"apiVersion":3,"id":"theme-playnite-dark","name":"Playnux Dark","version":"0.3.0-alpha","description":"built-in theme","kind":"theme","entry":"entry.html","style":"theme.css","surface":"both"}`)}}
}

func TestStylesheetSymlinkCannotEscapeThemeFolder(t *testing.T) {
	root := t.TempDir()
	writeTheme(t, root, "linked-theme", "Linked", "index.html", "body{}")
	outside := filepath.Join(t.TempDir(), "outside.css")
	if err := os.WriteFile(outside, []byte("private"), 0o600); err != nil {
		t.Fatal(err)
	}
	style := filepath.Join(root, "linked-theme", "theme.css")
	if err := os.Remove(style); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(outside, style); err != nil {
		t.Skipf("symlinks unavailable: %v", err)
	}

	response := httptest.NewRecorder()
	(&Service{dir: root}).ServeAssets(http.NotFoundHandler()).ServeHTTP(
		response, httptest.NewRequest(http.MethodGet, "/plugin-theme/linked-theme.css", nil))
	if response.Code != http.StatusNotFound || response.Body.String() == "private" {
		t.Fatalf("symlinked stylesheet response: status=%d body=%q", response.Code, response.Body.String())
	}
}

func writeTheme(t *testing.T, root, id, name, entry, css string) {
	t.Helper()
	dir := filepath.Join(root, id)
	if err := os.MkdirAll(dir, 0o700); err != nil {
		t.Fatal(err)
	}
	manifest := pluginapi.Manifest{APIVersion: pluginapi.SupportedAPIVersion, ID: id, Name: name,
		Version: "1.0.0", Kind: pluginapi.KindTheme, Style: "theme.css", Entry: entry,
		Surface: pluginapi.SurfaceApp}
	encoded, err := json.Marshal(manifest)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "plugin.json"), encoded, 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "theme.css"), []byte(css), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, entry), []byte("<!doctype html><html></html>"), 0o600); err != nil {
		t.Fatal(err)
	}
}

func contains(value, substring string) bool {
	for i := 0; i+len(substring) <= len(value); i++ {
		if value[i:i+len(substring)] == substring {
			return true
		}
	}
	return false
}
