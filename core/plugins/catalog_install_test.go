package plugins

import (
	"archive/zip"
	"bytes"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/playnux/core/plugins/api"
)

func installTestArchive(t *testing.T, manifest pluginapi.Manifest, files map[string]string) []byte {
	t.Helper()
	var buffer bytes.Buffer
	writer := zip.NewWriter(&buffer)
	manifestData, err := json.Marshal(manifest)
	if err != nil {
		t.Fatal(err)
	}
	file, err := writer.Create("plugin.json")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := file.Write(manifestData); err != nil {
		t.Fatal(err)
	}
	for name, content := range files {
		entry, err := writer.Create(name)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := entry.Write([]byte(content)); err != nil {
			t.Fatal(err)
		}
	}
	if err := writer.Close(); err != nil {
		t.Fatal(err)
	}
	return buffer.Bytes()
}

func installTestManifest(id, version string) pluginapi.Manifest {
	return pluginapi.Manifest{
		APIVersion:      pluginapi.SupportedAPIVersion,
		APIMinorVersion: pluginapi.SupportedAPIMinorVersion,
		ID:              id,
		Name:            strings.ToUpper(id),
		Version:         version,
		Kind:            pluginapi.KindStore,
		Icon:            "assets/icon.png",
		Screens:         []pluginapi.PluginScreen{{ID: "main", Title: "Main", Page: "pages/main.html"}},
	}
}

func installTestFiles(version string) map[string]string {
	return map[string]string{
		"plugin.so":       "so " + version,
		"assets/icon.png": "icon " + version,
		"pages/main.html": "<p>" + version + "</p>",
		"README.md":       "readme " + version,
	}
}

func testInstallDirs(t *testing.T) (pluginsDir, themesDir string, resolveThemes func() (string, error)) {
	t.Helper()
	root := t.TempDir()
	pluginsDir = filepath.Join(root, "plugins")
	themesDir = filepath.Join(root, "themes")
	if err := os.MkdirAll(pluginsDir, 0o700); err != nil {
		t.Fatal(err)
	}
	return pluginsDir, themesDir, func() (string, error) { return themesDir, nil }
}

func readInstalledTestFile(t *testing.T, pluginsDir, id, name string) string {
	t.Helper()
	data, err := os.ReadFile(filepath.Join(pluginsDir, id, name))
	if err != nil {
		t.Fatalf("read installed %s/%s: %v", id, name, err)
	}
	return string(data)
}

func assertNoInstallLeftovers(t *testing.T, root, id string) {
	t.Helper()
	staging, err := filepath.Glob(filepath.Join(root, ".install-package-*"))
	if err != nil {
		t.Fatal(err)
	}
	if len(staging) != 0 {
		t.Fatalf("staging folders were left behind: %v", staging)
	}
	if _, err := os.Stat(filepath.Join(root, "plugins", ".backup-"+id)); !os.IsNotExist(err) {
		t.Fatalf("backup folder was left behind for %s: %v", id, err)
	}
}

func TestInstallPackageRollsBackOnValidationFailure(t *testing.T) {
	pluginsDir, _, resolveThemes := testInstallDirs(t)
	root := filepath.Dir(pluginsDir)
	id := "demo-store"
	if err := installPackage(pluginsDir, installTestArchive(t, installTestManifest(id, "1.0.0"), installTestFiles("v1")), id, "1.0.0", nil, resolveThemes, nil); err != nil {
		t.Fatalf("install v1: %v", err)
	}

	cases := []struct {
		name     string
		artifact []byte
		want     string
	}{
		{
			name:     "missing declared page",
			artifact: installTestArchive(t, installTestManifest(id, "2.0.0"), map[string]string{"plugin.so": "so v2", "assets/icon.png": "icon v2"}),
			want:     "pages/main.html",
		},
		{
			name:     "missing declared icon",
			artifact: installTestArchive(t, installTestManifest(id, "2.0.0"), map[string]string{"plugin.so": "so v2", "pages/main.html": "v2"}),
			want:     "assets/icon.png",
		},
		{
			name:     "missing binary",
			artifact: installTestArchive(t, installTestManifest(id, "2.0.0"), map[string]string{"assets/icon.png": "icon v2", "pages/main.html": "v2"}),
			want:     "plugin.so",
		},
		{
			name:     "corrupt zip",
			artifact: []byte("not a zip"),
			want:     "invalid zip",
		},
		{
			name: "unsafe path",
			artifact: installTestArchive(t, installTestManifest(id, "2.0.0"), map[string]string{
				"plugin.so": "so v2", "assets/icon.png": "icon v2", "pages/main.html": "v2", "../escape.txt": "nope",
			}),
			want: "unsafe path",
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			err := installPackage(pluginsDir, tc.artifact, id, "", nil, resolveThemes, nil)
			if err == nil || !strings.Contains(err.Error(), tc.want) {
				t.Fatalf("install error = %v, want substring %q", err, tc.want)
			}
			if got := readInstalledTestFile(t, pluginsDir, id, "plugin.so"); got != "so v1" {
				t.Fatalf("previous binary changed after failed install: %q", got)
			}
			if got := readInstalledTestFile(t, pluginsDir, id, "plugin.json"); !strings.Contains(got, `"1.0.0"`) {
				t.Fatalf("previous manifest changed after failed install: %s", got)
			}
			if got := readInstalledTestFile(t, pluginsDir, id, "pages/main.html"); got != "<p>v1</p>" {
				t.Fatalf("previous page changed after failed install: %q", got)
			}
			assertNoInstallLeftovers(t, root, id)
		})
	}
}

func TestInstallPackageUpgradeReplacesAndCleansBackup(t *testing.T) {
	pluginsDir, _, resolveThemes := testInstallDirs(t)
	root := filepath.Dir(pluginsDir)
	id := "demo-store"
	if err := installPackage(pluginsDir, installTestArchive(t, installTestManifest(id, "1.0.0"), installTestFiles("v1")), id, "1.0.0", nil, resolveThemes, nil); err != nil {
		t.Fatalf("install v1: %v", err)
	}
	if err := installPackage(pluginsDir, installTestArchive(t, installTestManifest(id, "2.0.0"), installTestFiles("v2")), id, "2.0.0", nil, resolveThemes, nil); err != nil {
		t.Fatalf("upgrade to v2: %v", err)
	}
	if got := readInstalledTestFile(t, pluginsDir, id, "plugin.so"); got != "so v2" {
		t.Fatalf("upgraded binary = %q", got)
	}
	if got := readInstalledTestFile(t, pluginsDir, id, "plugin.json"); !strings.Contains(got, `"2.0.0"`) {
		t.Fatalf("upgraded manifest = %s", got)
	}
	assertNoInstallLeftovers(t, root, id)
	// Installing the same version again must be safe and idempotent.
	if err := installPackage(pluginsDir, installTestArchive(t, installTestManifest(id, "2.0.0"), installTestFiles("v2")), id, "2.0.0", nil, resolveThemes, nil); err != nil {
		t.Fatalf("repeat install v2: %v", err)
	}
	assertNoInstallLeftovers(t, root, id)
}

func TestInstallPackageSwapFailureRestoresPreviousVersion(t *testing.T) {
	pluginsDir, _, resolveThemes := testInstallDirs(t)
	root := filepath.Dir(pluginsDir)
	id := "demo-store"
	if err := installPackage(pluginsDir, installTestArchive(t, installTestManifest(id, "1.0.0"), installTestFiles("v1")), id, "1.0.0", nil, resolveThemes, nil); err != nil {
		t.Fatalf("install v1: %v", err)
	}
	originalRename := renamePath
	defer func() { renamePath = originalRename }()

	t.Run("swap fails and previous version is restored", func(t *testing.T) {
		calls := 0
		renamePath = func(oldPath, newPath string) error {
			calls++
			if calls == 2 {
				return errors.New("simulated swap failure")
			}
			return os.Rename(oldPath, newPath)
		}
		err := installPackage(pluginsDir, installTestArchive(t, installTestManifest(id, "2.0.0"), installTestFiles("v2")), id, "2.0.0", nil, resolveThemes, nil)
		if err == nil || !strings.Contains(err.Error(), "simulated swap failure") {
			t.Fatalf("install error = %v", err)
		}
		if got := readInstalledTestFile(t, pluginsDir, id, "plugin.so"); got != "so v1" {
			t.Fatalf("previous binary was not restored: %q", got)
		}
		if got := readInstalledTestFile(t, pluginsDir, id, "plugin.json"); !strings.Contains(got, `"1.0.0"`) {
			t.Fatalf("previous manifest was not restored: %s", got)
		}
		assertNoInstallLeftovers(t, root, id)
	})

	t.Run("backup rename fails before swap", func(t *testing.T) {
		renamePath = func(string, string) error { return errors.New("simulated backup failure") }
		err := installPackage(pluginsDir, installTestArchive(t, installTestManifest(id, "3.0.0"), installTestFiles("v3")), id, "3.0.0", nil, resolveThemes, nil)
		if err == nil || !strings.Contains(err.Error(), "simulated backup failure") {
			t.Fatalf("install error = %v", err)
		}
		if got := readInstalledTestFile(t, pluginsDir, id, "plugin.so"); got != "so v1" {
			t.Fatalf("previous binary changed after backup failure: %q", got)
		}
		assertNoInstallLeftovers(t, root, id)
	})

	t.Run("restore failure keeps backup for recovery", func(t *testing.T) {
		calls := 0
		renamePath = func(oldPath, newPath string) error {
			calls++
			if calls >= 2 {
				return errors.New("simulated rename failure")
			}
			return os.Rename(oldPath, newPath)
		}
		err := installPackage(pluginsDir, installTestArchive(t, installTestManifest(id, "4.0.0"), installTestFiles("v4")), id, "4.0.0", nil, resolveThemes, nil)
		if err == nil || !strings.Contains(err.Error(), "restore previous version failed") || !strings.Contains(err.Error(), ".backup-"+id) {
			t.Fatalf("install error = %v", err)
		}
		backup := filepath.Join(pluginsDir, ".backup-"+id)
		data, readErr := os.ReadFile(filepath.Join(backup, "plugin.so"))
		if readErr != nil || string(data) != "so v1" {
			t.Fatalf("backup does not preserve the previous binary: %q, %v", data, readErr)
		}
		if _, err := os.Stat(filepath.Join(pluginsDir, id)); !os.IsNotExist(err) {
			// The failed target was not installed; move the backup back manually.
			_ = os.RemoveAll(filepath.Join(pluginsDir, id))
		}
		if err := os.Rename(backup, filepath.Join(pluginsDir, id)); err != nil {
			t.Fatal(err)
		}
		if got := readInstalledTestFile(t, pluginsDir, id, "plugin.so"); got != "so v1" {
			t.Fatalf("manual recovery failed: %q", got)
		}
		assertNoInstallLeftovers(t, root, id)
	})
}

func TestInstallThemeRollsBackOnValidationFailure(t *testing.T) {
	pluginsDir, themesDir, resolveThemes := testInstallDirs(t)
	manifest := pluginapi.Manifest{
		APIVersion:      pluginapi.SupportedAPIVersion,
		APIMinorVersion: pluginapi.SupportedAPIMinorVersion,
		ID:              "demo-theme",
		Name:            "Demo Theme",
		Version:         "1.0.0",
		Kind:            pluginapi.KindTheme,
		Style:           "theme.css",
	}
	if err := installPackage(pluginsDir, installTestArchive(t, manifest, map[string]string{"theme.css": "body{color:red}"}), "demo-theme", "1.0.0", nil, resolveThemes, nil); err != nil {
		t.Fatalf("install theme v1: %v", err)
	}
	next := manifest
	next.Version = "2.0.0"
	if err := installPackage(pluginsDir, installTestArchive(t, next, map[string]string{"other.css": "body{color:blue}"}), "demo-theme", "2.0.0", nil, resolveThemes, nil); err == nil || !strings.Contains(err.Error(), "theme.css") {
		t.Fatalf("missing stylesheet error = %v", err)
	}
	if got := readInstalledTestFile(t, themesDir, "demo-theme", "theme.css"); got != "body{color:red}" {
		t.Fatalf("previous theme stylesheet was not preserved: %q", got)
	}
	withCode := map[string]string{"theme.css": "body{color:blue}", "plugin.so": "nope"}
	if err := installPackage(pluginsDir, installTestArchive(t, next, withCode), "demo-theme", "2.0.0", nil, resolveThemes, nil); err == nil || !strings.Contains(err.Error(), "ships code") {
		t.Fatalf("theme with code error = %v", err)
	}
	if got := readInstalledTestFile(t, themesDir, "demo-theme", "theme.css"); got != "body{color:red}" {
		t.Fatalf("previous theme changed after rejected code package: %q", got)
	}
}

func TestInstallPackageCleansUpOnPermissionFailure(t *testing.T) {
	pluginsDir, _, resolveThemes := testInstallDirs(t)
	root := filepath.Dir(pluginsDir)
	id := "demo-store"
	if err := installPackage(pluginsDir, installTestArchive(t, installTestManifest(id, "1.0.0"), installTestFiles("v1")), id, "1.0.0", nil, resolveThemes, nil); err != nil {
		t.Fatalf("install v1: %v", err)
	}
	if err := os.Chmod(pluginsDir, 0o500); err != nil {
		t.Fatal(err)
	}
	defer func() { _ = os.Chmod(pluginsDir, 0o700) }()
	err := installPackage(pluginsDir, installTestArchive(t, installTestManifest(id, "2.0.0"), installTestFiles("v2")), id, "2.0.0", nil, resolveThemes, nil)
	if err == nil {
		t.Skip("filesystem allows writing without directory permission (running as root?)")
	}
	if err := os.Chmod(pluginsDir, 0o700); err != nil {
		t.Fatal(err)
	}
	if got := readInstalledTestFile(t, pluginsDir, id, "plugin.so"); got != "so v1" {
		t.Fatalf("previous binary changed after permission failure: %q", got)
	}
	assertNoInstallLeftovers(t, root, id)
}
