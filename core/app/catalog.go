package app

import (
	"archive/zip"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"time"

	"github.com/playnux/core/catalog"
	"github.com/playnux/core/pluginapi"
	"github.com/playnux/core/pluginhost"
)

const (
	// defaultCatalogURL is the approved official registry.json.
	// PLAYNUX_CATALOG_URL points to a local catalog during development.
	defaultCatalogURL   = "https://raw.githubusercontent.com/playnux-launcher/playnux-catalog/main/registry.json"
	maxRegistrySize     = 4 << 20
	maxExtractedSize    = 128 << 20
	maxPackageSize      = 128 << 20
	catalogDirPerm      = 0o755
	catalogFilePerm     = 0o644
	catalogRequestLimit = 30 * time.Second
)

var catalogIDPattern = regexp.MustCompile(`^[a-z0-9][a-z0-9._-]{0,63}$`)

// CatalogItem is a catalog plugin combined with what is already installed.
// The origin fields (repository, author, icon, updated) are what the store
// shows on the card and in the plugin information screen.
type CatalogItem struct {
	ID               string `json:"id"`
	Name             string `json:"name"`
	Category         string `json:"category"`
	Description      string `json:"description,omitempty"`
	Author           string `json:"author,omitempty"`
	Repository       string `json:"repository,omitempty"`
	Homepage         string `json:"homepage,omitempty"`
	Icon             string `json:"icon,omitempty"`
	Updated          string `json:"updated,omitempty"`
	Version          string `json:"version"`
	Installed        bool   `json:"installed"`
	InstalledVersion string `json:"installed_version,omitempty"`
	UpdateAvailable  bool   `json:"update_available"`
	ReviewStatus     string `json:"review_status,omitempty"`
	ReviewVersion    string `json:"review_version,omitempty"`
}

// PluginCatalog is the list ready for the UI. Warning explains, without
// hiding installed plugins, why the online catalog could not be read.
type PluginCatalog struct {
	Items   []CatalogItem `json:"items"`
	Warning string        `json:"warning,omitempty"`
}

// PluginCatalog reads registry.json and merges it with the installed
// plugin.json files. Theme packages are installed next to plugins/ and appear
// in the same list, under the theme category.
func (c *App) PluginCatalog(ctx context.Context) (PluginCatalog, error) {
	dir, err := pluginhost.DefaultDir()
	if err != nil {
		return PluginCatalog{}, fmt.Errorf("resolve plugins folder: %w", err)
	}
	installed, _ := pluginhost.ScanInstalled(dir)
	if themesDir, themesErr := ThemesDir(); themesErr == nil {
		themes, _ := pluginhost.ScanInstalled(themesDir)
		installed = append(installed, themes...)
	}
	byID := make(map[string]pluginapi.Manifest, len(installed))
	for _, item := range installed {
		byID[item.Manifest.ID] = item.Manifest
	}

	registry, fetchErr := c.fetchRegistry(ctx)
	items := make([]CatalogItem, 0, len(registry.Entries)+len(installed))
	seen := make(map[string]bool, len(registry.Entries))
	for _, entry := range registry.Entries {
		item := CatalogItem{
			ID:          entry.ID,
			Name:        entry.Name,
			Category:    string(entry.Category),
			Description: entry.Description,
			Author:      entry.Author,
			Repository:  entry.Repository,
			Homepage:    entry.Homepage,
			Icon:        entry.Icon,
			Updated:     entry.Updated,
			Version:     entry.Version,
		}
		if entry.ReviewVersion == entry.Version {
			item.ReviewStatus = entry.ReviewStatus
			item.ReviewVersion = entry.ReviewVersion
		}
		if manifest, ok := byID[entry.ID]; ok {
			item.Installed = true
			item.InstalledVersion = manifest.Version
			item.UpdateAvailable = manifest.Version != entry.Version
		}
		items = append(items, item)
		seen[entry.ID] = true
	}
	// Plugins installed manually stay visible so they can be removed even when
	// they are not in the catalog.
	for _, manifest := range byID {
		if seen[manifest.ID] {
			continue
		}
		items = append(items, CatalogItem{
			ID:               manifest.ID,
			Name:             manifest.Name,
			Category:         catalogCategoryFor(manifest.Kind),
			Description:      manifest.Description,
			Version:          manifest.Version,
			Installed:        true,
			InstalledVersion: manifest.Version,
		})
	}

	sort.SliceStable(items, func(left, right int) bool {
		leftRank := catalogCategoryRank(items[left].Category)
		rightRank := catalogCategoryRank(items[right].Category)
		if leftRank != rightRank {
			return leftRank < rightRank
		}
		return strings.ToLower(items[left].Name) < strings.ToLower(items[right].Name)
	})

	result := PluginCatalog{Items: items}
	if fetchErr != nil {
		result.Warning = fmt.Sprintf("Catalog unavailable: %v", fetchErr)
	}
	return result, nil
}

// InstallPlugin downloads the exact version approved in the catalog, checks
// the SHA-256, extracts the package, and installs it into
// ~/.local/share/playnux/plugins/<id>/. The swap is atomic: an error midway
// leaves the previous version untouched.
func (c *App) InstallPlugin(ctx context.Context, id string) error {
	if !catalogIDPattern.MatchString(id) {
		return fmt.Errorf("invalid plugin id: %q", id)
	}
	registry, err := c.fetchRegistry(ctx)
	if err != nil {
		return err
	}
	var entry catalog.RegistryEntry
	found := false
	for _, candidate := range registry.Entries {
		if candidate.ID == id {
			entry = candidate
			found = true
			break
		}
	}
	if !found {
		return fmt.Errorf("plugin %q is not in the catalog", id)
	}

	dir, err := pluginhost.DefaultDir()
	if err != nil {
		return fmt.Errorf("resolve plugins folder: %w", err)
	}
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return fmt.Errorf("create plugins folder: %w", err)
	}

	artifact, err := catalog.Download(ctx, c.httpClient(), entry)
	if err != nil {
		return err
	}
	return installPluginPackage(dir, artifact, entry.ID, entry.Version)
}

// InstallPluginPackage installs a local .zip package. It uses the same
// extraction rules, manifest validation, and atomic swap as the catalog path,
// so a package built with the SDK can be installed without a published
// catalog entry. The package must contain plugin.json and plugin.so at its root.
func (c *App) InstallPluginPackage(_ context.Context, source string) error {
	file, err := os.Open(source)
	if err != nil {
		return fmt.Errorf("open plugin package: %w", err)
	}
	defer file.Close()
	info, err := file.Stat()
	if err != nil {
		return fmt.Errorf("inspect plugin package: %w", err)
	}
	if info.IsDir() {
		return fmt.Errorf("plugin package is a folder, not a .zip file")
	}
	if info.Size() > maxPackageSize {
		return fmt.Errorf("plugin package exceeds %d bytes", maxPackageSize)
	}
	artifact, err := io.ReadAll(io.LimitReader(file, maxPackageSize+1))
	if err != nil {
		return fmt.Errorf("read plugin package: %w", err)
	}
	if len(artifact) > maxPackageSize {
		return fmt.Errorf("plugin package exceeds %d bytes", maxPackageSize)
	}

	dir, err := pluginhost.DefaultDir()
	if err != nil {
		return fmt.Errorf("resolve plugins folder: %w", err)
	}
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return fmt.Errorf("create plugins folder: %w", err)
	}
	return installPluginPackage(dir, artifact, "", "")
}

// installPluginPackage extracts a package into a staging folder and only swaps
// it into place after validating plugin.json and the payload: plugin.so for a
// plugin, the declared frontend files for a theme. A failed install leaves the
// previous version untouched.
func installPluginPackage(pluginsDir string, artifact []byte, expectedID, expectedVersion string) error {
	// Staging lives next to plugins/ and themes/ so the final rename stays on
	// the same filesystem.
	stage, err := os.MkdirTemp(filepath.Dir(pluginsDir), ".install-package-")
	if err != nil {
		return fmt.Errorf("create install staging folder: %w", err)
	}
	defer os.RemoveAll(stage)

	if err := extractPackage(artifact, stage); err != nil {
		return fmt.Errorf("invalid package: %w", err)
	}
	manifest, err := pluginhost.ReadManifestFile(filepath.Join(stage, "plugin.json"))
	if err != nil {
		return fmt.Errorf("invalid package: %w", err)
	}
	if expectedID != "" && manifest.ID != expectedID {
		return fmt.Errorf("package for %s declares plugin %q", expectedID, manifest.ID)
	}
	if expectedVersion != "" && manifest.Version != expectedVersion {
		return fmt.Errorf("package for %s declares version %s, catalog approved %s", expectedID, manifest.Version, expectedVersion)
	}
	targetDir := pluginsDir
	if manifest.Kind == pluginapi.KindTheme {
		if err := validateThemePackage(stage, manifest); err != nil {
			return err
		}
		if targetDir, err = ThemesDir(); err != nil {
			return fmt.Errorf("resolve themes folder: %w", err)
		}
		if err := os.MkdirAll(targetDir, 0o700); err != nil {
			return fmt.Errorf("create themes folder: %w", err)
		}
	} else {
		info, err := os.Stat(filepath.Join(stage, "plugin.so"))
		if err != nil || info.IsDir() {
			return fmt.Errorf("package for %s has no plugin.so", manifest.ID)
		}
	}

	target := filepath.Join(targetDir, manifest.ID)
	backup := filepath.Join(targetDir, ".backup-"+manifest.ID)
	if err := os.RemoveAll(backup); err != nil {
		return fmt.Errorf("clean previous install of %s: %w", manifest.ID, err)
	}
	replaced := false
	if _, err := os.Stat(target); err == nil {
		if err := os.Rename(target, backup); err != nil {
			return fmt.Errorf("preserve previous install of %s: %w", manifest.ID, err)
		}
		replaced = true
	} else if !errors.Is(err, os.ErrNotExist) {
		return fmt.Errorf("check previous install of %s: %w", manifest.ID, err)
	}
	if err := os.Rename(stage, target); err != nil {
		if replaced {
			_ = os.Rename(backup, target)
		}
		return fmt.Errorf("install %s: %w", manifest.ID, err)
	}
	if replaced {
		_ = os.RemoveAll(backup)
	}
	return nil
}

// validateThemePackage keeps a theme to its stylesheet: the declared file must
// exist and the package must not carry loadable code.
func validateThemePackage(stage string, manifest pluginapi.Manifest) error {
	for _, name := range []string{manifest.Entry, manifest.Style} {
		if name == "" {
			continue
		}
		info, err := os.Stat(filepath.Join(stage, name))
		if err != nil || !info.Mode().IsRegular() {
			return fmt.Errorf("package for %s has no %s", manifest.ID, name)
		}
	}
	return filepath.WalkDir(stage, func(path string, entry os.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if strings.EqualFold(filepath.Ext(path), ".so") {
			return fmt.Errorf("theme %s ships code; native libraries are not allowed", manifest.ID)
		}
		return nil
	})
}

// RemovePlugin deletes an installed plugin or theme folder. A .so in use stays
// in memory until Playnux restarts; the removal applies on the next launch and
// an active theme falls back to the builtin one.
func (c *App) RemovePlugin(_ context.Context, id string) error {
	if !catalogIDPattern.MatchString(id) {
		return fmt.Errorf("invalid plugin id: %q", id)
	}
	dirs := make([]string, 0, 2)
	if pluginsDir, err := pluginhost.DefaultDir(); err == nil {
		dirs = append(dirs, pluginsDir)
	}
	if themesDir, err := ThemesDir(); err == nil {
		dirs = append(dirs, themesDir)
	}
	if len(dirs) == 0 {
		return fmt.Errorf("resolve plugins folder")
	}
	for _, dir := range dirs {
		target := filepath.Join(dir, id)
		if filepath.Dir(target) != filepath.Clean(dir) {
			return fmt.Errorf("invalid plugin path: %q", id)
		}
		info, err := os.Stat(target)
		if errors.Is(err, os.ErrNotExist) {
			continue
		}
		if err != nil {
			return fmt.Errorf("check plugin %q: %w", id, err)
		}
		if !info.IsDir() {
			return fmt.Errorf("plugin %q was not installed by the catalog", id)
		}
		if err := os.RemoveAll(target); err != nil {
			return fmt.Errorf("remove plugin %q: %w", id, err)
		}
		return nil
	}
	return fmt.Errorf("plugin %q is not installed", id)
}

func (c *App) httpClient() *http.Client {
	if c.catalogClient != nil {
		return c.catalogClient
	}
	return &http.Client{Timeout: 2 * time.Minute}
}

func (c *App) fetchRegistry(ctx context.Context) (catalog.Registry, error) {
	endpoint := strings.TrimSpace(os.Getenv("PLAYNUX_CATALOG_URL"))
	if endpoint == "" {
		endpoint = defaultCatalogURL
	}
	ctx, cancel := context.WithTimeout(ctx, catalogRequestLimit)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, endpoint, nil)
	if err != nil {
		return catalog.Registry{}, fmt.Errorf("catalog: invalid request: %w", err)
	}
	client := c.httpClient()
	if c.catalogClient == nil {
		client = &http.Client{Timeout: catalogRequestLimit}
	}
	resp, err := client.Do(req)
	if err != nil {
		return catalog.Registry{}, fmt.Errorf("catalog: %w", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return catalog.Registry{}, fmt.Errorf("catalog: HTTP %d", resp.StatusCode)
	}
	data, err := io.ReadAll(io.LimitReader(resp.Body, maxRegistrySize+1))
	if err != nil {
		return catalog.Registry{}, fmt.Errorf("catalog: read response: %w", err)
	}
	if len(data) > maxRegistrySize {
		return catalog.Registry{}, fmt.Errorf("catalog: registry.json exceeds %d bytes", maxRegistrySize)
	}
	var registry catalog.Registry
	if err := json.Unmarshal(data, &registry); err != nil {
		return catalog.Registry{}, fmt.Errorf("catalog: invalid JSON: %w", err)
	}
	if err := registry.Validate(); err != nil {
		return catalog.Registry{}, err
	}
	return registry, nil
}

// extractPackage only accepts regular files inside the destination folder.
// Zips with absolute paths, "..", symbolic links, or a lying declared size are
// rejected before any file is written.
func extractPackage(artifact []byte, dest string) error {
	reader, err := zip.NewReader(bytes.NewReader(artifact), int64(len(artifact)))
	if err != nil {
		return fmt.Errorf("invalid zip: %w", err)
	}
	root := filepath.Clean(dest)
	seen := make(map[string]bool, len(reader.File))
	total := int64(0)
	for _, file := range reader.File {
		name := filepath.Clean(filepath.FromSlash(file.Name))
		if name == "." {
			continue
		}
		if filepath.IsAbs(name) || name == ".." || strings.HasPrefix(name, ".."+string(os.PathSeparator)) {
			return fmt.Errorf("unsafe path in zip: %q", file.Name)
		}
		if file.Mode()&os.ModeSymlink != 0 {
			return fmt.Errorf("symbolic link in zip: %q", file.Name)
		}
		target := filepath.Join(root, name)
		if target != root && !strings.HasPrefix(target, root+string(os.PathSeparator)) {
			return fmt.Errorf("path outside the package: %q", file.Name)
		}
		if seen[name] {
			return fmt.Errorf("duplicate file in zip: %q", file.Name)
		}
		seen[name] = true
		if file.FileInfo().IsDir() {
			if err := os.MkdirAll(target, catalogDirPerm); err != nil {
				return err
			}
			continue
		}
		total += int64(file.UncompressedSize64)
		if total > maxExtractedSize {
			return fmt.Errorf("extracted content exceeds %d bytes", maxExtractedSize)
		}
		if err := os.MkdirAll(filepath.Dir(target), catalogDirPerm); err != nil {
			return err
		}
		if err := extractFile(file, target); err != nil {
			return err
		}
	}
	return nil
}

func extractFile(file *zip.File, target string) error {
	source, err := file.Open()
	if err != nil {
		return err
	}
	defer source.Close()
	dest, err := os.OpenFile(target, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, catalogFilePerm)
	if err != nil {
		return err
	}
	defer dest.Close()
	written, err := io.Copy(dest, io.LimitReader(source, int64(file.UncompressedSize64)+1))
	if err != nil {
		return err
	}
	if uint64(written) > file.UncompressedSize64 {
		return fmt.Errorf("%s: size declared in the zip does not match", file.Name)
	}
	return dest.Sync()
}

func catalogCategoryFor(kind pluginapi.Kind) string {
	switch kind {
	case pluginapi.KindStore:
		return string(catalog.CategoryStore)
	case pluginapi.KindMetadata:
		return string(catalog.CategoryMetadata)
	case pluginapi.KindTheme:
		return string(catalog.CategoryTheme)
	default:
		return string(catalog.CategoryMisc)
	}
}

func catalogCategoryRank(category string) int {
	switch category {
	case string(catalog.CategoryStore):
		return 0
	case string(catalog.CategoryMetadata):
		return 1
	case string(catalog.CategoryTheme):
		return 3
	default:
		return 2
	}
}
