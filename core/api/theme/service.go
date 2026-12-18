package theme

import (
	"context"
	"fmt"
	"net/http"
	"os"
	"path"
	"path/filepath"
	"sort"
	"strings"

	"github.com/playnux/core/plugins"
	"github.com/playnux/core/plugins/api"
	pluginhost "github.com/playnux/core/plugins/host"
)

const (
	BuiltinThemeID      = "theme-playnite-dark"
	PluginThemePrefix   = "theme-"
	themeAssetPrefix    = "/plugin-theme/"
	themeFrontendPrefix = ThemeFramePrefix
	themeDirName        = "themes"
)

// Theme is the information required by the system UI to present an installed
// theme. The App maps this to its stable Wails DTO.
type Theme struct {
	ID          string `json:"id"`
	Name        string `json:"name"`
	Version     string `json:"version,omitempty"`
	Description string `json:"description,omitempty"`
	Surface     string `json:"surface"`
	Entry       string `json:"entry,omitempty"`
	Stylesheet  string `json:"stylesheet,omitempty"`
	Builtin     bool   `json:"builtin"`
}

// Service discovers installed theme packages, validates theme IDs, and serves
// only their declared stylesheet/frontend assets.
type Service struct {
	dir string // optional fixed root used by isolated tests
}

func NewService() *Service { return &Service{} }

func (s *Service) ThemesDir() (string, error) {
	if s != nil && s.dir != "" {
		return s.dir, nil
	}
	pluginsDir, err := pluginhost.DefaultDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(filepath.Dir(pluginsDir), themeDirName), nil
}

func NormalizeThemeValue(raw string) string {
	theme := strings.TrimSpace(raw)
	if theme == BuiltinThemeID {
		return theme
	}
	if id, ok := ThemePluginID(theme); ok {
		return PluginThemePrefix + id
	}
	return BuiltinThemeID
}

func ThemePluginID(theme string) (string, bool) {
	if !strings.HasPrefix(theme, PluginThemePrefix) {
		return "", false
	}
	id := strings.TrimPrefix(theme, PluginThemePrefix)
	if !plugins.ValidID(id) {
		return "", false
	}
	return id, true
}

func ValidateTheme(theme string) error {
	if NormalizeThemeValue(theme) != theme {
		return fmt.Errorf("unknown theme %q", theme)
	}
	return nil
}

func NormalizeBigPictureTheme(raw string) string {
	theme := strings.TrimSpace(raw)
	if theme == "" {
		return ""
	}
	if id, ok := ThemePluginID(theme); ok {
		return PluginThemePrefix + id
	}
	return ""
}

// List returns the builtin theme first, then installed themes ordered by name.
func (s *Service) List(context.Context) ([]Theme, error) {
	result := []Theme{{ID: BuiltinThemeID, Name: "Playnux Dark", Surface: string(pluginapi.SurfaceBoth), Builtin: true}}
	dir, err := s.ThemesDir()
	if err != nil {
		return nil, err
	}
	installed, _ := pluginhost.ScanInstalled(dir)
	for _, item := range installed {
		if item.Manifest.Kind != pluginapi.KindTheme {
			continue
		}
		result = append(result, ThemeFromManifest(item.Manifest))
	}
	sort.SliceStable(result[1:], func(left, right int) bool {
		return strings.ToLower(result[1+left].Name) < strings.ToLower(result[1+right].Name)
	})
	return result, nil
}

func (s *Service) Installed(id string) (pluginapi.Manifest, bool) {
	if !plugins.ValidID(id) {
		return pluginapi.Manifest{}, false
	}
	dir, err := s.ThemesDir()
	if err != nil {
		return pluginapi.Manifest{}, false
	}
	manifest, err := pluginhost.ReadManifestFile(filepath.Join(dir, id, "plugin.json"))
	if err != nil || manifest.Kind != pluginapi.KindTheme || manifest.ID != id {
		return pluginapi.Manifest{}, false
	}
	return manifest, true
}

func (s *Service) ThemeAvailable(theme string) bool {
	if theme == BuiltinThemeID {
		return true
	}
	id, ok := ThemePluginID(theme)
	if !ok {
		return false
	}
	manifest, ok := s.Installed(id)
	return ok && ThemeSurface(manifest) != pluginapi.SurfaceBigPicture
}

func (s *Service) BigPictureThemeAvailable(theme string) bool {
	if theme == "" || theme == BuiltinThemeID {
		return true
	}
	id, ok := ThemePluginID(theme)
	if !ok {
		return false
	}
	manifest, ok := s.Installed(id)
	if !ok {
		return false
	}
	switch ThemeSurface(manifest) {
	case pluginapi.SurfaceBigPicture, pluginapi.SurfaceBoth:
		return true
	}
	return false
}

func (s *Service) ServeAssets(next http.Handler) http.Handler {
	return http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		if strings.HasPrefix(request.URL.Path, themeFrontendPrefix) {
			s.serveFrontend(writer, request)
			return
		}
		if strings.HasPrefix(request.URL.Path, themeAssetPrefix) {
			s.serveStylesheet(writer, request)
			return
		}
		next.ServeHTTP(writer, request)
	})
}

func (s *Service) serveFrontend(w http.ResponseWriter, r *http.Request) {
	id, name, ok := strings.Cut(strings.TrimPrefix(r.URL.Path, themeFrontendPrefix), "/")
	if !ok || !plugins.ValidID(id) || path.Clean(name) != name || !filepath.IsLocal(name) {
		http.NotFound(w, r)
		return
	}
	manifest, ok := s.Installed(id)
	if !ok {
		http.NotFound(w, r)
		return
	}
	contentType := map[string]string{
		".html": "text/html; charset=utf-8", ".js": "text/javascript; charset=utf-8",
		".mjs": "text/javascript; charset=utf-8", ".css": "text/css; charset=utf-8",
		".png": "image/png", ".jpg": "image/jpeg", ".jpeg": "image/jpeg", ".webp": "image/webp",
		".svg": "image/svg+xml", ".avif": "image/avif", ".gif": "image/gif",
		".woff": "font/woff", ".woff2": "font/woff2", ".json": "application/json",
	}[filepath.Ext(name)]
	if contentType == "" || (manifest.Entry == "" && !strings.HasPrefix(contentType, "image/")) || (filepath.Ext(name) == ".html" && name != manifest.Entry) || name == "plugin.json" {
		http.NotFound(w, r)
		return
	}
	dir, err := s.ThemesDir()
	if err != nil {
		http.NotFound(w, r)
		return
	}
	root, err := filepath.EvalSymlinks(filepath.Join(dir, id))
	if err != nil {
		http.NotFound(w, r)
		return
	}
	filename, err := filepath.EvalSymlinks(filepath.Join(root, name))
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
	w.Header().Set("Content-Security-Policy", "sandbox allow-scripts; default-src 'none'; script-src 'self' 'unsafe-inline' wails:; style-src 'self' 'unsafe-inline' wails:; img-src 'self' https: data: blob:; font-src 'self' data:; media-src 'self' http://127.0.0.1:* https: blob:; frame-src http://127.0.0.1:*; form-action 'none'; base-uri 'none'")
	http.ServeContent(w, r, info.Name(), info.ModTime(), file)
}

func (s *Service) serveStylesheet(w http.ResponseWriter, r *http.Request) {
	name := strings.TrimPrefix(r.URL.Path, themeAssetPrefix)
	if !strings.HasSuffix(name, ".css") {
		http.NotFound(w, r)
		return
	}
	id := strings.TrimSuffix(name, ".css")
	if !plugins.ValidID(id) {
		http.NotFound(w, r)
		return
	}
	dir, err := s.ThemesDir()
	if err != nil {
		http.Error(w, "cannot resolve the themes folder", http.StatusInternalServerError)
		return
	}
	root, err := filepath.EvalSymlinks(filepath.Join(dir, id))
	if err != nil {
		http.NotFound(w, r)
		return
	}
	manifest, err := pluginhost.ReadManifestFile(filepath.Join(root, "plugin.json"))
	if err != nil || manifest.Kind != pluginapi.KindTheme || manifest.Style == "" {
		http.NotFound(w, r)
		return
	}
	filename, err := filepath.EvalSymlinks(filepath.Join(root, manifest.Style))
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
	if err != nil || info.IsDir() {
		http.NotFound(w, r)
		return
	}
	w.Header().Set("Content-Type", "text/css; charset=utf-8")
	w.Header().Set("Cache-Control", "no-cache")
	http.ServeContent(w, r, manifest.Style, info.ModTime(), file)
}

func ThemeFromManifest(manifest pluginapi.Manifest) Theme {
	result := Theme{ID: PluginThemePrefix + manifest.ID, Name: manifest.Name, Version: manifest.Version,
		Description: manifest.Description, Surface: string(ThemeSurface(manifest))}
	if manifest.Style != "" {
		result.Stylesheet = themeAssetPrefix + manifest.ID + ".css?v=" + manifest.Version
	}
	if manifest.Entry != "" {
		result.Entry = themeFrontendPrefix + manifest.ID + "/" + manifest.Entry + "?v=" + manifest.Version
	}
	return result
}

func ThemeSurface(manifest pluginapi.Manifest) pluginapi.Surface {
	if manifest.Surface == "" {
		return pluginapi.SurfaceApp
	}
	return manifest.Surface
}
