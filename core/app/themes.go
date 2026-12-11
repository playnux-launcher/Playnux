package app

import (
	"context"
	"fmt"
	"net/http"
	"os"
	"path"
	"path/filepath"
	"sort"
	"strings"

	"github.com/playnux/core/pluginapi"
	"github.com/playnux/core/pluginhost"
)

// A theme is a package with plugin.json and frontend assets, installed from the
// catalog or from a .zip. The Core only ships the Playnux Dark theme; every
// other theme lives in ~/.local/share/playnux/themes/<id>/.

const (
	// ThemePlayniteDark is the only theme shipped in the binary. The id keeps the
	// historical Playnite name so saved settings and installed packages keep
	// working; the user-facing name is Playnux Dark. Every other theme is a
	// package installed from the catalog.
	ThemePlayniteDark = "theme-playnite-dark"
	// ThemePluginPrefix marks a theme value that points to an installed theme
	// package: theme-<id>.
	ThemePluginPrefix = "theme-"
	// themeAssetPrefix is the route the frontend loads a theme stylesheet from.
	themeAssetPrefix    = "/plugin-theme/"
	themeFrontendPrefix = "/theme-view/"
	// themeDirName is the folder next to plugins/ where themes are installed.
	themeDirName = "themes"
)

// NormalizeThemeValue keeps the builtin theme or an installed theme package id
// and falls back to the builtin theme for anything else.
func NormalizeThemeValue(raw string) string {
	theme := strings.TrimSpace(raw)
	if theme == ThemePlayniteDark {
		return theme
	}
	if id, ok := ThemePluginID(theme); ok {
		return ThemePluginPrefix + id
	}
	return ThemePlayniteDark
}

// ThemePluginID returns the package id behind a theme value.
func ThemePluginID(theme string) (string, bool) {
	if !strings.HasPrefix(theme, ThemePluginPrefix) {
		return "", false
	}
	id := strings.TrimPrefix(theme, ThemePluginPrefix)
	if !catalogIDPattern.MatchString(id) {
		return "", false
	}
	return id, true
}

// ValidateTheme checks the value format; the App also checks that the package
// is installed before it saves the choice.
func ValidateTheme(theme string) error {
	if NormalizeThemeValue(theme) != theme {
		return fmt.Errorf("unknown theme %q", theme)
	}
	return nil
}

// NormalizeBigPictureTheme keeps an empty value or an installed theme package
// id. An empty value means Big Picture follows the library theme.
func NormalizeBigPictureTheme(raw string) string {
	theme := strings.TrimSpace(raw)
	if theme == "" {
		return ""
	}
	if id, ok := ThemePluginID(theme); ok {
		return ThemePluginPrefix + id
	}
	return ""
}

// Theme describes one selectable interface theme.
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

// Themes lists the builtin theme first, then every installed theme by name.
func (c *App) Themes(_ context.Context) ([]Theme, error) {
	themes := []Theme{{
		ID:      ThemePlayniteDark,
		Name:    "Playnux Dark",
		Surface: string(pluginapi.SurfaceBoth),
		Builtin: true,
	}}
	themesDir, err := ThemesDir()
	if err != nil {
		return nil, err
	}
	installed, _ := pluginhost.ScanInstalled(themesDir)
	for _, item := range installed {
		manifest := item.Manifest
		if manifest.Kind != pluginapi.KindTheme {
			continue
		}
		themes = append(themes, themeFromManifest(manifest))
	}
	sort.SliceStable(themes[1:], func(left, right int) bool {
		return strings.ToLower(themes[1+left].Name) < strings.ToLower(themes[1+right].Name)
	})
	return themes, nil
}

// ThemesDir is where theme packages are installed, next to plugins/.
func ThemesDir() (string, error) {
	pluginsDir, err := pluginhost.DefaultDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(filepath.Dir(pluginsDir), themeDirName), nil
}

// ServeAssets serves installed theme assets and delegates every other
// request to the embedded frontend.
func (c *App) ServeAssets(next http.Handler) http.Handler {
	artwork := c.artwork.ServeArtwork(next)
	return http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		if strings.HasPrefix(request.URL.Path, themeFrontendPrefix) {
			serveThemeFrontend(writer, request)
			return
		}
		if strings.HasPrefix(request.URL.Path, themeAssetPrefix) {
			c.serveThemeStylesheet(writer, request)
			return
		}
		artwork.ServeHTTP(writer, request)
	})
}

// serveThemeFrontend exposes only frontend assets from an installed theme.
func serveThemeFrontend(w http.ResponseWriter, r *http.Request) {
	id, name, ok := strings.Cut(strings.TrimPrefix(r.URL.Path, themeFrontendPrefix), "/")
	if !ok || !catalogIDPattern.MatchString(id) || path.Clean(name) != name || !filepath.IsLocal(name) {
		http.NotFound(w, r)
		return
	}
	manifest, ok := installedTheme(id)
	if !ok || manifest.Entry == "" {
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
	if contentType == "" || (filepath.Ext(name) == ".html" && name != manifest.Entry) || name == "plugin.json" {
		http.NotFound(w, r)
		return
	}
	dir, err := ThemesDir()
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
	// WebKit serves themes under the custom wails:// scheme. A sandboxed
	// document needs that scheme spelled out: 'self' alone does not allow the
	// package's own script under current WebKitGTK.
	w.Header().Set("Content-Security-Policy", "sandbox allow-scripts; default-src 'none'; script-src 'self' 'unsafe-inline' wails:; style-src 'self' 'unsafe-inline' wails:; img-src 'self' https: data: blob:; font-src 'self' data:; media-src 'self' http://127.0.0.1:* https: blob:; frame-src http://127.0.0.1:*; form-action 'none'; base-uri 'none'")
	http.ServeContent(w, r, info.Name(), info.ModTime(), file)
}

// serveThemeStylesheet returns the stylesheet declared by an installed theme.
// The id and the file name are validated, so a request can never escape the
// theme folder.
func (c *App) serveThemeStylesheet(writer http.ResponseWriter, request *http.Request) {
	name := strings.TrimPrefix(request.URL.Path, themeAssetPrefix)
	if !strings.HasSuffix(name, ".css") {
		http.NotFound(writer, request)
		return
	}
	id := strings.TrimSuffix(name, ".css")
	if !catalogIDPattern.MatchString(id) {
		http.NotFound(writer, request)
		return
	}
	themesDir, err := ThemesDir()
	if err != nil {
		http.Error(writer, "cannot resolve the themes folder", http.StatusInternalServerError)
		return
	}
	dir := filepath.Join(themesDir, id)
	manifest, err := pluginhost.ReadManifestFile(filepath.Join(dir, "plugin.json"))
	if err != nil || manifest.Kind != pluginapi.KindTheme || manifest.Style == "" {
		http.NotFound(writer, request)
		return
	}
	path := filepath.Join(dir, manifest.Style)
	file, err := os.Open(path)
	if err != nil {
		http.NotFound(writer, request)
		return
	}
	defer file.Close()
	info, err := file.Stat()
	if err != nil || info.IsDir() {
		http.NotFound(writer, request)
		return
	}
	writer.Header().Set("Content-Type", "text/css; charset=utf-8")
	writer.Header().Set("Cache-Control", "no-cache")
	http.ServeContent(writer, request, manifest.Style, info.ModTime(), file)
}

// installedTheme returns the manifest of one installed theme package.
func installedTheme(id string) (pluginapi.Manifest, bool) {
	themesDir, err := ThemesDir()
	if err != nil {
		return pluginapi.Manifest{}, false
	}
	manifest, err := pluginhost.ReadManifestFile(filepath.Join(themesDir, id, "plugin.json"))
	if err != nil || manifest.Kind != pluginapi.KindTheme || manifest.ID != id {
		return pluginapi.Manifest{}, false
	}
	return manifest, true
}

// themeAvailable reports whether a persisted theme value can be applied: the
// builtin theme or a theme package that is still installed.
func (c *App) themeAvailable(theme string) bool {
	switch theme {
	case ThemePlayniteDark:
		return true
	}
	id, ok := ThemePluginID(theme)
	if !ok {
		return false
	}
	manifest, ok := installedTheme(id)
	return ok && themeSurface(manifest) != pluginapi.SurfaceBigPicture
}

// bigPictureThemeAvailable reports whether a theme can restyle Big Picture: an
// empty value (follow the library) or a package that declares that surface.
func (c *App) bigPictureThemeAvailable(theme string) bool {
	if theme == "" || theme == ThemePlayniteDark {
		return true
	}
	id, ok := ThemePluginID(theme)
	if !ok {
		return false
	}
	manifest, ok := installedTheme(id)
	if !ok {
		return false
	}
	switch themeSurface(manifest) {
	case pluginapi.SurfaceBigPicture, pluginapi.SurfaceBoth:
		return true
	}
	return false
}

// themeFromManifest builds the UI view of an installed theme. The version in
// the URL defeats the WebView cache after an update.
func themeFromManifest(manifest pluginapi.Manifest) Theme {
	theme := Theme{
		ID:          ThemePluginPrefix + manifest.ID,
		Name:        manifest.Name,
		Version:     manifest.Version,
		Description: manifest.Description,
		Surface:     string(themeSurface(manifest)),
	}
	if manifest.Style != "" {
		theme.Stylesheet = themeAssetPrefix + manifest.ID + ".css?v=" + manifest.Version
	}
	if manifest.Entry != "" {
		theme.Entry = themeFrontendPrefix + manifest.ID + "/" + manifest.Entry + "?v=" + manifest.Version
	}
	return theme
}

// themeSurface reads the declared surface; a theme that leaves it empty
// restyles the normal interface.
func themeSurface(manifest pluginapi.Manifest) pluginapi.Surface {
	if manifest.Surface == "" {
		return pluginapi.SurfaceApp
	}
	return manifest.Surface
}
