package pluginpage

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/playnux/core/plugins/api"
)

func writePluginPage(t *testing.T, root, id string) {
	t.Helper()
	dir := filepath.Join(root, id)
	if err := os.MkdirAll(filepath.Join(dir, "pages"), 0o755); err != nil {
		t.Fatal(err)
	}
	manifest := pluginapi.Manifest{
		APIVersion: pluginapi.SupportedAPIVersion,
		ID:         id,
		Name:       "Page Plugin",
		Version:    "1.0.0",
		Kind:       pluginapi.KindUtility,
		Screens:    []pluginapi.PluginScreen{{ID: "status", Title: "Status", Page: "pages/status.html"}},
	}
	raw, err := json.Marshal(manifest)
	if err != nil {
		t.Fatal(err)
	}
	files := map[string]string{
		"plugin.json":       string(raw),
		"pages/status.html": `<!doctype html><html><head><title>Status</title></head><body><h1>ok</h1></body></html>`,
		"pages/status.js":   `console.log("ok")`,
		"pages/status.css":  `body{color:red}`,
		"pages/other.html":  `<h1>undeclared</h1>`,
		"secret.json":       `{"secret":true}`,
		"plugin.so":         "binary",
	}
	for name, content := range files {
		if err := os.WriteFile(filepath.Join(dir, filepath.FromSlash(name)), []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
	}
}

func TestServiceServesDeclaredPageAndAssets(t *testing.T) {
	root := t.TempDir()
	writePluginPage(t, root, "page-demo")
	handler := (&Service{dir: root}).ServeAssets(http.NotFoundHandler())

	response := httptest.NewRecorder()
	handler.ServeHTTP(response, httptest.NewRequest(http.MethodGet, "/plugin-page/page-demo/pages/status.html", nil))
	if response.Code != http.StatusOK {
		t.Fatalf("page status = %d, body %q", response.Code, response.Body.String())
	}
	body := response.Body.String()
	if !strings.Contains(body, RuntimePrefix+"playnux-plugin.js") || !strings.Contains(body, RuntimePrefix+"playnux-plugin.css") {
		t.Fatalf("page missing injected runtime: %q", body)
	}
	if !strings.Contains(body, `<h1>ok</h1>`) {
		t.Fatalf("page content changed: %q", body)
	}
	csp := response.Header().Get("Content-Security-Policy")
	if !strings.Contains(csp, "connect-src https:") || !strings.Contains(csp, "frame-src https:") || !strings.Contains(csp, "sandbox allow-scripts allow-forms") {
		t.Fatalf("page CSP does not allow network frames or keep sandbox: %q", csp)
	}
	if response.Header().Get("X-Content-Type-Options") != "nosniff" {
		t.Fatalf("nosniff header missing")
	}

	for path, want := range map[string]string{
		"/plugin-page/page-demo/pages/status.js":  "$console.log",
		"/plugin-page/page-demo/pages/status.css": "body{color:red}",
		"/plugin-page/page-demo/secret.json":      `{"secret":true}`,
	} {
		if want == "$console.log" {
			want = `console.log("ok")`
		}
		rec := httptest.NewRecorder()
		handler.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, path, nil))
		if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), want) {
			t.Errorf("GET %s: status=%d body=%q", path, rec.Code, rec.Body.String())
		}
	}
}

func TestServiceBlocksUndeclaredCodeAndTraversal(t *testing.T) {
	root := t.TempDir()
	writePluginPage(t, root, "page-demo")
	handler := (&Service{dir: root}).ServeAssets(http.NotFoundHandler())
	for _, path := range []string{
		"/plugin-page/page-demo/pages/other.html",
		"/plugin-page/page-demo/plugin.json",
		"/plugin-page/page-demo/plugin.so",
		"/plugin-page/page-demo/../page-demo/pages/status.html",
		"/plugin-page/page-demo/pages/%2e%2e/plugin.json",
		"/plugin-page/page-demo/pages/status.txt",
		"/plugin-page/missing/pages/status.html",
	} {
		rec := httptest.NewRecorder()
		handler.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, path, nil))
		if rec.Code != http.StatusNotFound {
			t.Errorf("GET %s: status=%d, want 404 (body %q)", path, rec.Code, rec.Body.String())
		}
	}
	a, _ := os.ReadFile(filepath.Join(root, "page-demo", "plugin.json"))
	var manifest pluginapi.Manifest
	if err := json.Unmarshal(a, &manifest); err != nil {
		t.Fatal(err)
	}
	if manifest.Screens[0].Page != "pages/status.html" {
		t.Fatalf("fixture manifest page = %q", manifest.Screens[0].Page)
	}
}

func TestServiceBlocksPluginRootSymlinkOutsideInstallDirectory(t *testing.T) {
	root := t.TempDir()
	outside := t.TempDir()
	writePluginPage(t, outside, "alias")
	if err := os.Symlink(filepath.Join(outside, "alias"), filepath.Join(root, "alias")); err != nil {
		t.Skipf("symlink unavailable: %v", err)
	}
	handler := (&Service{dir: root}).ServeAssets(http.NotFoundHandler())
	response := httptest.NewRecorder()
	handler.ServeHTTP(response, httptest.NewRequest(http.MethodGet, "/plugin-page/alias/pages/status.html", nil))
	if response.Code != http.StatusNotFound {
		t.Fatalf("plugin root symlink escaped install directory: status=%d body=%q", response.Code, response.Body.String())
	}
}
