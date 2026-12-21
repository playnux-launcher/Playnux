package pluginpage

import (
	"bytes"
	"net/http"
	"os"
	"path"
	"path/filepath"
	"strings"
	"time"

	"github.com/playnux/core/plugins"
	"github.com/playnux/core/plugins/api"
	pluginhost "github.com/playnux/core/plugins/host"
)

const (
	maxPageSize = 8 << 20

	pageCSP = "sandbox allow-scripts allow-forms; default-src 'none'; " +
		"script-src 'self' 'unsafe-inline' wails: http://127.0.0.1:* http://localhost:*; " +
		"style-src 'self' 'unsafe-inline' wails: http://127.0.0.1:* http://localhost:*; " +
		"img-src 'self' data: blob: https: http://127.0.0.1:* http://localhost:*; " +
		"media-src 'self' blob: https: http://127.0.0.1:* http://localhost:*; " +
		"font-src 'self' data: https:; " +
		"connect-src https: http://127.0.0.1:* http://localhost:* wails:; " +
		"frame-src https: http://127.0.0.1:* http://localhost:* wails:; " +
		"form-action 'none'; base-uri 'none'"
)

var contentTypes = map[string]string{
	".html":  "text/html; charset=utf-8",
	".js":    "text/javascript; charset=utf-8",
	".mjs":   "text/javascript; charset=utf-8",
	".css":   "text/css; charset=utf-8",
	".json":  "application/json",
	".png":   "image/png",
	".jpg":   "image/jpeg",
	".jpeg":  "image/jpeg",
	".webp":  "image/webp",
	".svg":   "image/svg+xml",
	".avif":  "image/avif",
	".gif":   "image/gif",
	".ico":   "image/x-icon",
	".woff":  "font/woff",
	".woff2": "font/woff2",
}

// PluginLookup resolves compiled-in plugins whose pages are embedded instead
// of being read from a package folder.
type PluginLookup interface {
	Get(id string) (pluginapi.Plugin, bool)
}

// Service serves declared plugin pages and the non-code assets in their
// package folders or embedded in built-in plugins.
type Service struct {
	dir     string // optional fixed root used by isolated tests
	plugins PluginLookup
}

func NewService() *Service { return &Service{} }

// WithPlugins enables serving assets embedded in registered built-in plugins.
func (s *Service) WithPlugins(plugins PluginLookup) *Service {
	s.plugins = plugins
	return s
}

func (s *Service) pluginsDir() (string, error) {
	if s != nil && s.dir != "" {
		return s.dir, nil
	}
	return pluginhost.DefaultDir()
}

// ServeAssets serves /plugin-page/<pluginID>/<path> requests and passes every
// other request to next.
func (s *Service) ServeAssets(next http.Handler) http.Handler {
	return http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		if strings.HasPrefix(request.URL.Path, PagePrefix) {
			s.servePageAsset(writer, request)
			return
		}
		next.ServeHTTP(writer, request)
	})
}

func (s *Service) servePageAsset(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet && r.Method != http.MethodHead {
		http.NotFound(w, r)
		return
	}
	rest := strings.TrimPrefix(r.URL.Path, PagePrefix)
	pluginID, name, ok := strings.Cut(rest, "/")
	if !ok || !plugins.ValidID(pluginID) || !safeAssetPath(name) {
		http.NotFound(w, r)
		return
	}
	if s.plugins != nil {
		if plugin, found := s.plugins.Get(pluginID); found {
			if handled := s.serveEmbedded(w, r, pluginID, name, plugin); handled {
				return
			}
		}
	}
	dir, err := s.pluginsDir()
	if err != nil {
		http.NotFound(w, r)
		return
	}
	base, err := filepath.EvalSymlinks(dir)
	if err != nil {
		http.NotFound(w, r)
		return
	}
	root, err := filepath.EvalSymlinks(filepath.Join(base, pluginID))
	if err != nil {
		http.NotFound(w, r)
		return
	}
	relativeRoot, rootErr := filepath.Rel(base, root)
	if rootErr != nil || relativeRoot == "." || !filepath.IsLocal(relativeRoot) {
		http.NotFound(w, r)
		return
	}
	manifest, err := pluginhost.ReadManifestFile(filepath.Join(root, "plugin.json"))
	if err != nil || manifest.ID != pluginID || manifest.Kind == pluginapi.KindTheme {
		http.NotFound(w, r)
		return
	}
	ext := strings.ToLower(filepath.Ext(name))
	contentType := contentTypes[ext]
	if contentType == "" || strings.EqualFold(filepath.Base(name), "plugin.json") || ext == ".so" {
		http.NotFound(w, r)
		return
	}
	if ext == ".html" && !declaredPage(manifest, name) {
		http.NotFound(w, r)
		return
	}
	filename, err := filepath.EvalSymlinks(filepath.Join(root, filepath.FromSlash(name)))
	relative, relErr := filepath.Rel(root, filename)
	if err != nil || relErr != nil || !filepath.IsLocal(relative) {
		http.NotFound(w, r)
		return
	}
	file, err := os.Open(filename)
	if err != nil {
		http.NotFound(w, r)
		return
	}
	defer file.Close()
	info, err := file.Stat()
	if err != nil || !info.Mode().IsRegular() {
		http.NotFound(w, r)
		return
	}
	w.Header().Set("Content-Type", contentType)
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.Header().Set("Access-Control-Allow-Origin", "null")
	w.Header().Set("Content-Security-Policy", pageCSP)
	if ext != ".html" {
		http.ServeContent(w, r, info.Name(), info.ModTime(), file)
		return
	}
	if info.Size() > maxPageSize {
		http.Error(w, "plugin page is too large", http.StatusRequestEntityTooLarge)
		return
	}
	var source bytes.Buffer
	if _, err := source.ReadFrom(file); err != nil {
		http.Error(w, "cannot read plugin page", http.StatusInternalServerError)
		return
	}
	page := injectRuntime(source.Bytes())
	w.Header().Set("Cache-Control", "no-cache")
	w.Header().Set("Content-Length", "")
	http.ServeContent(w, r, info.Name(), info.ModTime(), bytes.NewReader(page))
}

func (s *Service) serveEmbedded(w http.ResponseWriter, r *http.Request, pluginID, name string, plugin pluginapi.Plugin) bool {
	manifest := plugin.Manifest()
	if manifest.ID != pluginID || manifest.Kind == pluginapi.KindTheme {
		return false
	}
	assets, ok := plugin.(pluginapi.AssetProvider)
	if !ok {
		return false
	}
	ext := strings.ToLower(filepath.Ext(name))
	contentType := contentTypes[ext]
	if contentType == "" || strings.EqualFold(filepath.Base(name), "plugin.json") || ext == ".so" {
		http.NotFound(w, r)
		return true
	}
	if ext == ".html" && !declaredPage(manifest, name) {
		http.NotFound(w, r)
		return true
	}
	data, found := assets.Asset(name)
	if !found {
		http.NotFound(w, r)
		return true
	}
	w.Header().Set("Content-Type", contentType)
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.Header().Set("Access-Control-Allow-Origin", "null")
	w.Header().Set("Content-Security-Policy", pageCSP)
	if ext != ".html" {
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write(data)
		return true
	}
	if len(data) > maxPageSize {
		http.Error(w, "plugin page is too large", http.StatusRequestEntityTooLarge)
		return true
	}
	page := injectRuntime(data)
	w.Header().Set("Cache-Control", "no-cache")
	w.Header().Set("Content-Length", "")
	http.ServeContent(w, r, name, time.Time{}, bytes.NewReader(page))
	return true
}

func safeAssetPath(name string) bool {
	if name == "" || strings.ContainsAny(name, "\\\x00") {
		return false
	}
	if path.Clean(name) != name || !filepath.IsLocal(filepath.FromSlash(name)) {
		return false
	}
	for _, part := range strings.Split(name, "/") {
		if part == "" || part == "." || part == ".." || strings.HasPrefix(part, ".") {
			return false
		}
	}
	return true
}

func declaredPage(manifest pluginapi.Manifest, name string) bool {
	for _, screen := range manifest.Screens {
		if screen.Page == name {
			return true
		}
	}
	for _, tab := range manifest.PropertyTabs {
		if tab.Page == name {
			return true
		}
	}
	return false
}

// injectRuntime adds the shared runtime stylesheet and bridge script to the
// plugin HTML before the browser parses it. The plugin file on disk is never
// changed; relative plugin assets keep working because the page URL is the
// asset URL.
func injectRuntime(source []byte) []byte {
	tags := []byte(`<link rel="stylesheet" href="` + RuntimePrefix + `playnux-plugin.css"><script src="` + RuntimePrefix + `playnux-plugin.js"></script>`)
	lower := bytes.ToLower(source)
	if index := bytes.Index(lower, []byte("<head")); index >= 0 {
		if end := bytes.IndexByte(source[index:], '>'); end >= 0 {
			insert := index + end + 1
			result := make([]byte, 0, len(source)+len(tags))
			result = append(result, source[:insert]...)
			result = append(result, tags...)
			result = append(result, source[insert:]...)
			return result
		}
	}
	result := make([]byte, 0, len(source)+len(tags))
	result = append(result, tags...)
	result = append(result, source...)
	return result
}
