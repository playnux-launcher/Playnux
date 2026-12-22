package plugins

import (
	"archive/zip"
	"bytes"
	"context"
	"crypto/ed25519"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"time"

	"github.com/playnux/core/catalog"
	"github.com/playnux/core/plugins/api"
	pluginhost "github.com/playnux/core/plugins/host"
)

const (
	defaultCatalogURL   = "https://raw.githubusercontent.com/playnux-launcher/playnux-catalog/main/registry.json"
	maxRegistrySize     = 4 << 20
	maxReadmeSize       = 512 << 10
	maxExtractedSize    = 128 << 20
	maxPackageSize      = 128 << 20
	catalogDirPerm      = 0o755
	catalogFilePerm     = 0o644
	catalogRequestLimit = 30 * time.Second
)

var catalogIDPattern = regexp.MustCompile(`^[a-z0-9][a-z0-9._-]{0,63}$`)

// renamePath is a seam so tests can simulate a failed atomic swap and verify
// that the previous installation is restored.
var renamePath = os.Rename

func ValidID(id string) bool { return catalogIDPattern.MatchString(id) }

// ExtractPackage validates and extracts an archive into a caller-owned folder.
// It is exported for package-level security tests and local import tooling.
func ExtractPackage(artifact []byte, dest string) error { return extractPackage(artifact, dest) }

type CatalogItem struct {
	ID                       string `json:"id"`
	Name                     string `json:"name"`
	Category                 string `json:"category"`
	Description              string `json:"description,omitempty"`
	ReadmeURL                string `json:"readme_url,omitempty"`
	Author                   string `json:"author,omitempty"`
	Repository               string `json:"repository,omitempty"`
	Homepage                 string `json:"homepage,omitempty"`
	Icon                     string `json:"icon,omitempty"`
	Updated                  string `json:"updated,omitempty"`
	Version                  string `json:"version"`
	Installed                bool   `json:"installed"`
	InstalledVersion         string `json:"installed_version,omitempty"`
	InstalledAPIVersion      int    `json:"installed_api_version,omitempty"`
	InstalledAPIMinorVersion int    `json:"installed_api_minor_version,omitempty"`
	Incompatible             bool   `json:"incompatible,omitempty"`
	UpdateAvailable          bool   `json:"update_available"`
	ReviewStatus             string `json:"review_status,omitempty"`
	ReviewVersion            string `json:"review_version,omitempty"`
}

type PluginCatalog struct {
	Items   []CatalogItem `json:"items"`
	Warning string        `json:"warning,omitempty"`
}

type PluginReadme struct {
	Markdown string `json:"markdown"`
	BaseURL  string `json:"base_url"`
}

type PluginDataCleaner interface {
	DeletePluginDataForPlugin(context.Context, string) error
}

type CatalogService struct {
	Data      PluginDataCleaner
	HTTP      *http.Client
	PluginDir func() (string, error)
	ThemeDir  func() (string, error)
	// IsBuiltin identifies plugins compiled into Playnux. Their old on-disk
	// packages must not appear as installable catalog entries or be replaced.
	IsBuiltin func(string) bool
	// Keys optionally overrides the trusted release public keys (tests/rotation).
	Keys map[string]ed25519.PublicKey
}

func (s CatalogService) pluginDir() (string, error) {
	if s.PluginDir != nil {
		return s.PluginDir()
	}
	return pluginhost.DefaultDir()
}

func (s CatalogService) themeDir() (string, error) {
	if s.ThemeDir == nil {
		return "", errors.New("theme directory is not configured")
	}
	return s.ThemeDir()
}

func (s CatalogService) httpClient() *http.Client {
	if s.HTTP != nil {
		return s.HTTP
	}
	return &http.Client{Timeout: 2 * time.Minute}
}

func (s CatalogService) List(ctx context.Context) (PluginCatalog, error) {
	dir, err := s.pluginDir()
	if err != nil {
		return PluginCatalog{}, fmt.Errorf("resolve plugins folder: %w", err)
	}
	installed, _ := pluginhost.ScanInstalled(dir)
	if themesDir, themesErr := s.themeDir(); themesErr == nil {
		themes, _ := pluginhost.ScanInstalled(themesDir)
		installed = append(installed, themes...)
	}
	byID := make(map[string]pluginhost.InstalledManifest, len(installed))
	for _, item := range installed {
		if s.IsBuiltin != nil && s.IsBuiltin(item.Manifest.ID) {
			continue
		}
		byID[item.Manifest.ID] = item
	}
	registry, fetchErr := s.fetchRegistry(ctx)
	items := make([]CatalogItem, 0, len(registry.Entries)+len(installed))
	seen := make(map[string]bool, len(registry.Entries))
	for _, entry := range registry.Entries {
		if s.IsBuiltin != nil && s.IsBuiltin(entry.ID) {
			continue
		}
		item := CatalogItem{ID: entry.ID, Name: entry.Name, Category: string(entry.Category), Description: entry.Description,
			ReadmeURL: entry.ReadmeURL,
			Author:    entry.Author, Repository: entry.Repository, Homepage: entry.Homepage, Icon: entry.Icon,
			Updated: entry.Updated, Version: entry.Version}
		if entry.ReviewVersion == entry.Version {
			item.ReviewStatus, item.ReviewVersion = entry.ReviewStatus, entry.ReviewVersion
		}
		if manifest, ok := byID[entry.ID]; ok {
			item.Installed = true
			item.InstalledVersion = manifest.Manifest.Version
			item.InstalledAPIVersion = manifest.Manifest.APIVersion
			item.InstalledAPIMinorVersion = manifest.Manifest.APIMinorVersion
			item.Incompatible = !manifest.Compatible
			if manifest.Manifest.Icon != "" {
				item.Icon = pluginIconURL(manifest.Manifest)
			}
			// Only a newer catalog version is an update. An installed version
			// that is newer than the catalog must not be downgraded.
			item.UpdateAvailable = !item.Incompatible && catalog.CompareSemver(entry.Version, manifest.Manifest.Version) > 0
		}
		items = append(items, item)
		seen[entry.ID] = true
	}
	for _, manifest := range byID {
		if seen[manifest.Manifest.ID] {
			continue
		}
		items = append(items, CatalogItem{ID: manifest.Manifest.ID, Name: manifest.Manifest.Name, Category: categoryFor(manifest.Manifest.Kind),
			Description: manifest.Manifest.Description, Icon: pluginIconURL(manifest.Manifest), Version: manifest.Manifest.Version, Installed: true,
			InstalledVersion: manifest.Manifest.Version, InstalledAPIVersion: manifest.Manifest.APIVersion,
			InstalledAPIMinorVersion: manifest.Manifest.APIMinorVersion,
			Incompatible:             !manifest.Compatible})
	}
	sort.SliceStable(items, func(i, j int) bool {
		left, right := categoryRank(items[i].Category), categoryRank(items[j].Category)
		if left != right {
			return left < right
		}
		return strings.ToLower(items[i].Name) < strings.ToLower(items[j].Name)
	})
	result := PluginCatalog{Items: items}
	if fetchErr != nil {
		result.Warning = fmt.Sprintf("Catalog unavailable: %v", fetchErr)
	}
	return result, nil
}

func pluginIconURL(manifest pluginapi.Manifest) string {
	if manifest.Icon == "" {
		return ""
	}
	prefix := "/plugin-page/"
	if manifest.Kind == pluginapi.KindTheme {
		prefix = "/theme-view/"
	}
	return prefix + manifest.ID + "/" + manifest.Icon
}

// Installed reports whether a package with this ID is present in the plugin or
// theme folders, without fetching the catalog.
func (s CatalogService) Installed(id string) bool {
	if !catalogIDPattern.MatchString(id) {
		return false
	}
	dirs := []func() (string, error){s.pluginDir}
	if s.ThemeDir != nil {
		dirs = append(dirs, s.themeDir)
	}
	for _, resolve := range dirs {
		dir, err := resolve()
		if err != nil {
			continue
		}
		installed, _ := pluginhost.ScanInstalled(dir)
		for _, item := range installed {
			if item.Manifest.ID == id {
				return true
			}
		}
	}
	return false
}

// Readme uses the installed package documentation when available, otherwise
// it fetches the catalog description.
func (s CatalogService) Readme(ctx context.Context, id string) (PluginReadme, error) {
	if !catalogIDPattern.MatchString(id) {
		return PluginReadme{}, fmt.Errorf("invalid plugin id: %q", id)
	}
	for _, location := range []struct {
		dir    func() (string, error)
		prefix string
	}{{s.pluginDir, "/plugin-page/"}, {s.themeDir, "/theme-view/"}} {
		dir, err := location.dir()
		if err != nil {
			continue
		}
		root := filepath.Join(dir, id)
		manifest, err := pluginhost.ReadManifestFile(filepath.Join(root, "plugin.json"))
		if err != nil || manifest.ID != id {
			continue
		}
		filename := filepath.Join(root, "README.md")
		info, err := os.Lstat(filename)
		if err != nil || !info.Mode().IsRegular() || info.Size() > maxReadmeSize {
			continue
		}
		data, err := os.ReadFile(filename)
		if err == nil && len(data) <= maxReadmeSize && strings.TrimSpace(string(data)) != "" {
			return PluginReadme{Markdown: string(data), BaseURL: location.prefix + id + "/README.md"}, nil
		}
	}
	registry, err := s.fetchRegistry(ctx)
	if err != nil {
		return PluginReadme{}, err
	}
	var readmeURL string
	for _, entry := range registry.Entries {
		if entry.ID == id {
			readmeURL = entry.ReadmeURL
			break
		}
	}
	if readmeURL == "" {
		return PluginReadme{}, nil
	}
	requestCtx, cancel := context.WithTimeout(ctx, catalogRequestLimit)
	defer cancel()
	req, err := http.NewRequestWithContext(requestCtx, http.MethodGet, readmeURL, nil)
	if err != nil {
		return PluginReadme{}, fmt.Errorf("plugin %s readme: invalid URL", id)
	}
	resp, err := s.httpClient().Do(req)
	if err != nil {
		return PluginReadme{}, fmt.Errorf("plugin %s readme: %w", id, err)
	}
	defer resp.Body.Close()
	if resp.Request == nil || (resp.Request.URL.Scheme != "https" && !(isUnsignedDevCatalog(s.catalogEndpoint()) && isUnsignedDevCatalog(resp.Request.URL.String()))) {
		return PluginReadme{}, fmt.Errorf("plugin %s readme: HTTPS is required", id)
	}
	if resp.StatusCode != http.StatusOK {
		return PluginReadme{}, fmt.Errorf("plugin %s readme: HTTP %d", id, resp.StatusCode)
	}
	data, err := io.ReadAll(io.LimitReader(resp.Body, maxReadmeSize+1))
	if err != nil {
		return PluginReadme{}, fmt.Errorf("plugin %s readme: read response: %w", id, err)
	}
	if len(data) > maxReadmeSize {
		return PluginReadme{}, fmt.Errorf("plugin %s readme exceeds %d bytes", id, maxReadmeSize)
	}
	return PluginReadme{Markdown: string(data), BaseURL: readmeURL}, nil
}

func (s CatalogService) Install(ctx context.Context, id string) error {
	if !catalogIDPattern.MatchString(id) {
		return fmt.Errorf("invalid plugin id: %q", id)
	}
	if s.IsBuiltin != nil && s.IsBuiltin(id) {
		return fmt.Errorf("plugin %q is built into Playnux and cannot be installed as a package", id)
	}
	registry, err := s.fetchRegistry(ctx)
	if err != nil {
		return err
	}
	var entry catalog.RegistryEntry
	found := false
	for _, candidate := range registry.Entries {
		if candidate.ID == id {
			entry, found = candidate, true
			break
		}
	}
	if !found {
		return fmt.Errorf("plugin %q is not in the catalog", id)
	}
	dir, err := s.pluginDir()
	if err != nil {
		return fmt.Errorf("resolve plugins folder: %w", err)
	}
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return fmt.Errorf("create plugins folder: %w", err)
	}
	var artifact []byte
	var installedEntry *catalog.RegistryEntry
	if isUnsignedDevCatalog(s.catalogEndpoint()) && entry.Signature == "" {
		artifact, err = catalog.DownloadUnsigned(ctx, s.httpClient(), entry)
	} else {
		installedEntry = &entry
		if len(s.Keys) > 0 {
			artifact, err = catalog.DownloadWithKeys(ctx, s.httpClient(), entry, s.Keys)
		} else {
			artifact, err = catalog.Download(ctx, s.httpClient(), entry)
		}
	}
	if err != nil {
		return err
	}
	return installPackage(dir, artifact, entry.ID, entry.Version, installedEntry, s.themeDir, s.IsBuiltin)
}

func (s CatalogService) InstallPackage(source string) error {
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
	dir, err := s.pluginDir()
	if err != nil {
		return fmt.Errorf("resolve plugins folder: %w", err)
	}
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return fmt.Errorf("create plugins folder: %w", err)
	}
	return installPackage(dir, artifact, "", "", nil, s.themeDir, s.IsBuiltin)
}

func (s CatalogService) Remove(ctx context.Context, id string) error {
	if !catalogIDPattern.MatchString(id) {
		return fmt.Errorf("invalid plugin id: %q", id)
	}
	if s.IsBuiltin != nil && s.IsBuiltin(id) {
		return fmt.Errorf("plugin %q is built into Playnux and cannot be removed", id)
	}
	dirs := make([]string, 0, 2)
	if pluginsDir, err := s.pluginDir(); err == nil {
		dirs = append(dirs, pluginsDir)
	}
	if themesDir, err := s.themeDir(); err == nil {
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
		if s.Data != nil {
			if err := s.Data.DeletePluginDataForPlugin(ctx, id); err != nil {
				return fmt.Errorf("remove saved data for plugin %q: %w", id, err)
			}
		}
		return nil
	}
	return fmt.Errorf("plugin %q is not installed", id)
}

func (s CatalogService) catalogEndpoint() string {
	endpoint := strings.TrimSpace(os.Getenv("PLAYNUX_CATALOG_URL"))
	if endpoint == "" {
		return defaultCatalogURL
	}
	return endpoint
}

func isUnsignedDevCatalog(endpoint string) bool {
	if os.Getenv("PLAYNUX_DEV_UNSIGNED_CATALOG") != "1" {
		return false
	}
	parsed, err := url.Parse(endpoint)
	if err != nil || parsed.Scheme != "http" {
		return false
	}
	host := parsed.Hostname()
	return host == "127.0.0.1" || host == "localhost" || host == "::1"
}

func (s CatalogService) fetchRegistry(ctx context.Context) (catalog.Registry, error) {
	endpoint := s.catalogEndpoint()
	ctx, cancel := context.WithTimeout(ctx, catalogRequestLimit)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, endpoint, nil)
	if err != nil {
		return catalog.Registry{}, fmt.Errorf("catalog: invalid request: %w", err)
	}
	client := s.HTTP
	if client == nil {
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
	if isUnsignedDevCatalog(endpoint) {
		seen := make(map[string]bool, len(registry.Entries))
		for index, entry := range registry.Entries {
			if err := entry.ValidateUnsigned(); err != nil {
				return catalog.Registry{}, fmt.Errorf("catalog: entries[%d]: %w", index, err)
			}
			if seen[entry.ID] {
				return catalog.Registry{}, fmt.Errorf("catalog: duplicate id %q", entry.ID)
			}
			seen[entry.ID] = true
		}
		return registry, nil
	}
	if err := registry.Validate(); err != nil {
		return catalog.Registry{}, err
	}
	return registry, nil
}

func installPackage(pluginsDir string, artifact []byte, expectedID, expectedVersion string, entry *catalog.RegistryEntry, resolveThemes func() (string, error), isBuiltin func(string) bool) error {
	stage, err := os.MkdirTemp(filepath.Dir(pluginsDir), ".install-package-")
	if err != nil {
		return fmt.Errorf("create install staging folder: %w", err)
	}
	defer os.RemoveAll(stage)
	if err := extractPackage(artifact, stage); err != nil {
		return fmt.Errorf("invalid package: %w", err)
	}
	manifest, err := pluginhost.ReadInstalledManifest(filepath.Join(stage, "plugin.json"))
	if err != nil {
		return fmt.Errorf("invalid package: %w", err)
	}
	if !manifest.Compatible() {
		return fmt.Errorf("plugin %s requires a newer Playnux version (API %d.%d; this version supports up to %d.%d); update Playnux to install it", manifest.ID, manifest.APIVersion, manifest.APIMinorVersion, pluginapi.SupportedAPIVersion, pluginapi.SupportedAPIMinorVersion)
	}
	if isBuiltin != nil && isBuiltin(manifest.ID) {
		return fmt.Errorf("plugin %q is built into Playnux and cannot be installed as a package", manifest.ID)
	}
	if expectedID != "" && manifest.ID != expectedID {
		return fmt.Errorf("package for %s declares plugin %q", expectedID, manifest.ID)
	}
	if expectedVersion != "" && manifest.Version != expectedVersion {
		return fmt.Errorf("package for %s declares version %s, catalog approved %s", expectedID, manifest.Version, expectedVersion)
	}
	if entry != nil {
		if err := catalog.WriteInstalledArtifact(stage, artifact); err != nil {
			return fmt.Errorf("retain signed package: %w", err)
		}
		if err := catalog.WriteInstalledSignature(stage, *entry, manifest.ID, manifest.Version); err != nil {
			return fmt.Errorf("write package signature: %w", err)
		}
	}
	targetDir := pluginsDir
	if manifest.Kind == pluginapi.KindTheme {
		if err := validateThemePackage(stage, manifest); err != nil {
			return err
		}
		if resolveThemes == nil {
			return fmt.Errorf("resolve themes folder")
		}
		targetDir, err = resolveThemes()
		if err != nil {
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
		if err := validatePluginPages(stage, manifest); err != nil {
			return err
		}
	}
	target := filepath.Join(targetDir, manifest.ID)
	backup := filepath.Join(targetDir, ".backup-"+manifest.ID)
	if err := os.RemoveAll(backup); err != nil {
		return fmt.Errorf("clean previous install of %s: %w", manifest.ID, err)
	}
	replaced := false
	if _, err := os.Stat(target); err == nil {
		if err := renamePath(target, backup); err != nil {
			return fmt.Errorf("preserve previous install of %s: %w", manifest.ID, err)
		}
		replaced = true
	} else if !errors.Is(err, os.ErrNotExist) {
		return fmt.Errorf("check previous install of %s: %w", manifest.ID, err)
	}
	if err := renamePath(stage, target); err != nil {
		if replaced {
			if restoreErr := renamePath(backup, target); restoreErr != nil {
				return fmt.Errorf("install %s: %w (restore previous version failed: %v; backup kept at %s)", manifest.ID, err, restoreErr, backup)
			}
		}
		return fmt.Errorf("install %s: %w", manifest.ID, err)
	}
	if replaced {
		_ = os.RemoveAll(backup)
	}
	return nil
}

// validatePluginPages checks that every page declared in the manifest exists in
// the package and stays inside its folder.
func validatePluginPages(stage string, manifest pluginapi.Manifest) error {
	type asset struct{ name, kind string }
	names := make([]asset, 0, len(manifest.Screens)+len(manifest.PropertyTabs)+1)
	if manifest.Icon != "" {
		names = append(names, asset{name: manifest.Icon, kind: "icon"})
	}
	for _, screen := range manifest.Screens {
		if screen.Page != "" {
			names = append(names, asset{name: screen.Page, kind: "page"})
		}
	}
	for _, tab := range manifest.PropertyTabs {
		if tab.Page != "" {
			names = append(names, asset{name: tab.Page, kind: "page"})
		}
	}
	for _, item := range names {
		filename := filepath.Join(stage, filepath.FromSlash(item.name))
		relative, err := filepath.Rel(stage, filename)
		if err != nil || !filepath.IsLocal(relative) {
			return fmt.Errorf("package for %s has an unsafe %s path %q", manifest.ID, item.kind, item.name)
		}
		info, err := os.Stat(filename)
		if err != nil || !info.Mode().IsRegular() {
			return fmt.Errorf("package for %s has no %s %s", manifest.ID, item.kind, item.name)
		}
	}
	return nil
}

func validateThemePackage(stage string, manifest pluginapi.Manifest) error {
	for _, name := range []string{manifest.Entry, manifest.Style, manifest.Icon} {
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

func categoryFor(kind pluginapi.Kind) string {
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

func categoryRank(category string) int {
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
