package host

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"

	"github.com/playnux/core/catalog"
	"github.com/playnux/core/plugins/api"
)

// maxManifestSize limits the plugin.json read from disk. A manifest is small;
// anything larger is rejected before it occupies memory.
const maxManifestSize = 1 << 20

// InstalledManifest is a plugin.json found in the plugins folder. Compatible
// is false when the plugin requires a newer Playnux API version.
type InstalledManifest struct {
	Path       string
	Manifest   pluginapi.Manifest
	Compatible bool
}

// ReadManifestFile reads, decodes, and validates a plugin.json. This file is
// the contract approved in the catalog; the .so must declare the same id,
// version, and apiVersion.
func ReadManifestFile(path string) (pluginapi.Manifest, error) {
	manifest, err := decodeManifestFile(path)
	if err != nil {
		return pluginapi.Manifest{}, err
	}
	if err := manifest.Validate(); err != nil {
		return pluginapi.Manifest{}, fmt.Errorf("%s: %w", path, err)
	}
	return manifest, nil
}

// ReadInstalledManifest reads an installed plugin.json that may require a
// newer Playnux API version. The strict compatibility check stays at load
// time; the store uses this to show the installed version as incompatible
// instead of hiding it.
func ReadInstalledManifest(path string) (pluginapi.Manifest, error) {
	manifest, err := decodeManifestFile(path)
	if err != nil {
		return pluginapi.Manifest{}, err
	}
	if err := manifest.ValidateStructure(); err != nil {
		return pluginapi.Manifest{}, fmt.Errorf("%s: %w", path, err)
	}
	return manifest, nil
}

func decodeManifestFile(path string) (pluginapi.Manifest, error) {
	file, err := os.Open(path)
	if err != nil {
		return pluginapi.Manifest{}, err
	}
	defer file.Close()
	data, err := io.ReadAll(io.LimitReader(file, maxManifestSize+1))
	if err != nil {
		return pluginapi.Manifest{}, err
	}
	if len(data) > maxManifestSize {
		return pluginapi.Manifest{}, fmt.Errorf("%s exceeds %d bytes", path, maxManifestSize)
	}
	var manifest pluginapi.Manifest
	decoder := json.NewDecoder(bytes.NewReader(data))
	if err := decoder.Decode(&manifest); err != nil {
		return pluginapi.Manifest{}, fmt.Errorf("%s: invalid JSON: %w", path, err)
	}
	return manifest, nil
}

// manifestPathForPlugin returns the plugin.json that accompanies a .so.
// Catalog packages use <folder>/plugin.so + <folder>/plugin.json; a loose .so
// uses the same name with a .json extension.
func manifestPathForPlugin(pluginPath string) string {
	if strings.EqualFold(filepath.Base(pluginPath), "plugin.so") {
		return filepath.Join(filepath.Dir(pluginPath), "plugin.json")
	}
	return strings.TrimSuffix(pluginPath, filepath.Ext(pluginPath)) + ".json"
}

// verifyPackageManifest compares plugin.json with the manifest compiled into
// the .so. This prevents a renamed or swapped file from presenting a different
// id, version, or API contract.
func verifyPackageManifest(pluginPath string, actual pluginapi.Manifest) error {
	manifestPath := manifestPathForPlugin(pluginPath)
	declared, err := ReadManifestFile(manifestPath)
	if err != nil {
		if os.IsNotExist(err) {
			return fmt.Errorf("plugin.json missing in %s", filepath.Dir(manifestPath))
		}
		return fmt.Errorf("invalid plugin.json: %w", err)
	}
	if declared.ID != actual.ID {
		return fmt.Errorf("plugin %q: plugin.json declares id %q, but the loaded .so declares %q; restart Playnux after updating plugins and reinstall if the error continues", actual.ID, declared.ID, actual.ID)
	}
	if declared.Version != actual.Version {
		return fmt.Errorf("plugin %q: plugin.json declares version %s, but the loaded .so declares %s; restart Playnux after installing or updating plugins, then reinstall %s %s if the error continues", declared.ID, declared.Version, actual.Version, declared.ID, declared.Version)
	}
	if declared.APIVersion != actual.APIVersion || declared.APIMinorVersion != actual.APIMinorVersion {
		return fmt.Errorf("plugin %q: plugin.json declares API %d.%d, but the loaded .so declares %d.%d; restart Playnux and reinstall the plugin if the error continues", declared.ID, declared.APIVersion, declared.APIMinorVersion, actual.APIVersion, actual.APIMinorVersion)
	}
	return nil
}

// ScanInstalled lists the plugin.json files in the subfolders of a plugins
// folder. Invalid files become failures so the UI can report them without
// blocking the remaining plugins.
func ScanInstalled(dir string) ([]InstalledManifest, []LoadFailure) {
	entries, err := os.ReadDir(dir)
	if err != nil {
		if os.IsNotExist(err) {
			return nil, nil
		}
		return nil, []LoadFailure{{Path: dir, Err: err}}
	}
	installed := make([]InstalledManifest, 0, len(entries))
	failures := make([]LoadFailure, 0)
	for _, entry := range entries {
		if !entry.IsDir() {
			continue
		}
		manifestPath := filepath.Join(dir, entry.Name(), "plugin.json")
		manifest, err := ReadInstalledManifest(manifestPath)
		if err != nil {
			if !os.IsNotExist(err) {
				failures = append(failures, LoadFailure{Path: manifestPath, Err: err})
			}
			continue
		}
		installed = append(installed, InstalledManifest{Path: manifestPath, Manifest: manifest, Compatible: manifest.Compatible()})
	}
	return installed, failures
}

// verifyInstalledSignature checks the catalog signature sidecar before the
// .so is opened. Unsigned packages are local/development installs; a package
// with a sidecar must match its manifest identity/version and a trusted key.
func verifyInstalledSignature(pluginPath string) error {
	manifestPath := manifestPathForPlugin(pluginPath)
	dir := filepath.Dir(manifestPath)
	sidecar, found, err := catalog.ReadInstalledSignature(dir)
	if err != nil || !found {
		return err
	}
	manifest, err := ReadManifestFile(manifestPath)
	if err != nil {
		if os.IsNotExist(err) {
			return fmt.Errorf("plugin.json missing in %s", dir)
		}
		return fmt.Errorf("invalid plugin.json: %w", err)
	}
	if sidecar.ID != manifest.ID || sidecar.Version != manifest.Version {
		return fmt.Errorf("installed signature declares %s@%s, manifest declares %s@%s", sidecar.ID, sidecar.Version, manifest.ID, manifest.Version)
	}
	if err := catalog.VerifyInstalledSignature(dir, manifest.ID, manifest.Version); err != nil {
		return err
	}
	return catalog.VerifyInstalledArtifactFile(dir, pluginPath, "plugin.so")
}
