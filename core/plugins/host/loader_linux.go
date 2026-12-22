//go:build linux

package host

import (
	"debug/elf"
	"fmt"
	"os"
	"path/filepath"
	"plugin"
	"sort"
	"strings"

	"github.com/playnux/core/plugins/api"
	"github.com/playnux/core/sources/contracts"
)

// LoadDir opens the installed plugin .so files. A plugin may sit loose in the
// folder or inside a subfolder with plugin.so (the catalog package layout).
func LoadDir(dir string, filesystem pluginapi.FileSystem) ([]LoadedPlugin, []LoadFailure) {
	return LoadDirExcluding(dir, filesystem, nil)
}

// LoadDirExcluding skips packages whose installed manifest ID is owned by the
// host before plugin.Open. This is needed when a built-in replaces an older
// external package with the same ID: opening the stale Go plugin can fail
// before the caller has a chance to inspect its manifest.
func LoadDirExcluding(dir string, filesystem pluginapi.FileSystem, excluded map[string]struct{}) ([]LoadedPlugin, []LoadFailure) {
	paths, err := pluginPaths(dir)
	if err != nil {
		if os.IsNotExist(err) {
			return nil, nil
		}
		return nil, []LoadFailure{{Path: dir, Err: err}}
	}
	loaded := make([]LoadedPlugin, 0, len(paths))
	failures := make([]LoadFailure, 0)
	seen := make(map[string]bool, len(paths))
	for _, path := range paths {
		id := pluginIDFromPath(path)
		if manifest, err := ReadInstalledManifest(manifestPathForPlugin(path)); err == nil {
			id = manifest.ID
		}
		if _, skip := excluded[id]; skip {
			continue
		}
		item, err := loadPlugin(path, filesystem)
		if err != nil {
			failure := LoadFailure{Path: path, PluginID: pluginIDFromPath(path), Name: pluginIDFromPath(path), Err: err}
			if manifest, manifestErr := ReadInstalledManifest(filepath.Join(filepath.Dir(path), "plugin.json")); manifestErr == nil {
				failure.PluginID, failure.Name = manifest.ID, manifest.Name
			}
			failures = append(failures, failure)
			continue
		}
		id = item.Plugin.Manifest().ID
		if seen[id] {
			failures = append(failures, LoadFailure{Path: path, Err: fmt.Errorf("duplicate plugin %q", id)})
			continue
		}
		seen[id] = true
		loaded = append(loaded, item)
	}
	return loaded, failures
}

func pluginPaths(dir string) ([]string, error) {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return nil, err
	}
	paths := make([]string, 0)
	for _, entry := range entries {
		full := filepath.Join(dir, entry.Name())
		if entry.IsDir() {
			nested := filepath.Join(full, "plugin.so")
			if info, err := os.Stat(nested); err == nil && !info.IsDir() {
				paths = append(paths, nested)
			}
			continue
		}
		if strings.EqualFold(filepath.Ext(entry.Name()), ".so") {
			paths = append(paths, full)
		}
	}
	sort.Strings(paths)
	return paths, nil
}

func pluginIDFromPath(path string) string {
	if filepath.Base(path) == "plugin.so" {
		return filepath.Base(filepath.Dir(path))
	}
	return strings.TrimSuffix(filepath.Base(path), filepath.Ext(path))
}

func loadPlugin(path string, filesystem pluginapi.FileSystem) (item LoadedPlugin, err error) {
	defer func() {
		if recovered := recover(); recovered != nil {
			err = fmt.Errorf("plugin %s crashed while loading: %v", path, recovered)
		}
	}()
	if err := verifyInstalledSignature(path); err != nil {
		return LoadedPlugin{}, fmt.Errorf("%s: %w", path, err)
	}
	if !isGoPlugin(path) {
		return LoadedPlugin{}, fmt.Errorf("%s is not a valid Go plugin", path)
	}
	opened, err := plugin.Open(path)
	if err != nil {
		return LoadedPlugin{}, fmt.Errorf("open %s: %w", path, err)
	}
	registered, err := lookupPlugin(opened)
	if err != nil {
		return LoadedPlugin{}, fmt.Errorf("%s: %w", path, err)
	}
	if err := registered.Manifest().Validate(); err != nil {
		return LoadedPlugin{}, fmt.Errorf("%s: %w", path, err)
	}
	if err := verifyPackageManifest(path, registered.Manifest()); err != nil {
		return LoadedPlugin{}, fmt.Errorf("%s: %w", path, err)
	}
	if filesystem != nil && hasCapability(registered.Manifest(), pluginapi.CapabilityFileSystem) {
		if consumer, ok := registered.(interface{ SetFileSystem(pluginapi.FileSystem) }); ok {
			consumer.SetFileSystem(filesystem)
		}
	}
	item.Path = path
	item.Plugin = registered
	if provider, ok := registered.(store.StoreProvider); ok {
		item.Provider = provider
	}
	return item, nil
}

func hasCapability(manifest pluginapi.Manifest, capability pluginapi.Capability) bool {
	for _, declared := range manifest.Capabilities {
		if declared == capability {
			return true
		}
	}
	return false
}

// isGoPlugin avoids calling plugin.Open on an arbitrary library: the Go runtime
// would abort the process before any recover in that case.
func isGoPlugin(path string) bool {
	file, err := elf.Open(path)
	if err != nil {
		return false
	}
	defer file.Close()
	return file.Section(".go.module") != nil
}

func lookupPlugin(opened *plugin.Plugin) (pluginapi.Plugin, error) {
	if symbol, err := opened.Lookup("NewPlugin"); err == nil {
		factory, ok := symbol.(func() pluginapi.Plugin)
		if !ok {
			return nil, fmt.Errorf("NewPlugin has type %T, expected func() pluginapi.Plugin", symbol)
		}
		return factory(), nil
	}
	symbol, err := opened.Lookup("Plugin")
	if err != nil {
		return nil, fmt.Errorf("does not export NewPlugin or Plugin")
	}
	switch value := symbol.(type) {
	case pluginapi.Plugin:
		return value, nil
	case *pluginapi.Plugin:
		if value == nil || *value == nil {
			return nil, fmt.Errorf("Plugin is nil")
		}
		return *value, nil
	default:
		return nil, fmt.Errorf("Plugin has type %T, expected pluginapi.Plugin", symbol)
	}
}
