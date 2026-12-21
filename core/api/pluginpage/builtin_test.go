package pluginpage

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/playnux/core/plugins/api"
	"github.com/playnux/core/sources/builtin/emulation"
	"github.com/playnux/core/sources/builtin/linux"
)

type builtinLookup map[string]pluginapi.Plugin

func (b builtinLookup) Get(id string) (pluginapi.Plugin, bool) {
	plugin, ok := b[id]
	return plugin, ok
}

func TestServesEmbeddedBuiltinPages(t *testing.T) {
	service := NewService().WithPlugins(builtinLookup{
		"linux":     linux.NewProvider(),
		"emulation": emulation.NewProvider(),
	}).ServeAssets(http.NotFoundHandler())
	for _, path := range []string{"/plugin-page/linux/pages/local.html", "/plugin-page/emulation/pages/emulation.html"} {
		recorder := httptest.NewRecorder()
		service.ServeHTTP(recorder, httptest.NewRequest(http.MethodGet, path, nil))
		if recorder.Code != http.StatusOK {
			t.Fatalf("%s: status = %d", path, recorder.Code)
		}
		if !strings.Contains(recorder.Header().Get("Content-Type"), "text/html") || !strings.Contains(recorder.Header().Get("Content-Security-Policy"), "sandbox") {
			t.Fatalf("%s: headers = %v", path, recorder.Header())
		}
	}
	recorder := httptest.NewRecorder()
	service.ServeHTTP(recorder, httptest.NewRequest(http.MethodGet, "/plugin-page/linux/plugin.json", nil))
	if recorder.Code != http.StatusNotFound {
		t.Fatalf("undeclared embedded asset status = %d", recorder.Code)
	}
}
