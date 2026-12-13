package theme

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"reflect"
	"testing"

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
