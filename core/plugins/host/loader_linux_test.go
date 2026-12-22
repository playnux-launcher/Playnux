//go:build linux

package host

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func TestLoadDirExcludingSkipsStaleBuiltinBeforeOpeningPlugin(t *testing.T) {
	dir := t.TempDir()
	pluginDir := filepath.Join(dir, "emulation")
	if err := os.MkdirAll(pluginDir, 0o700); err != nil {
		t.Fatal(err)
	}
	writeManifest(t, filepath.Join(pluginDir, "plugin.json"), testManifest("emulation"))
	if err := os.WriteFile(filepath.Join(pluginDir, "plugin.so"), []byte("not a Go plugin"), 0o600); err != nil {
		t.Fatal(err)
	}

	loaded, failures := LoadDirExcluding(dir, nil, map[string]struct{}{"emulation": {}})
	if len(loaded) != 0 || len(failures) != 0 {
		t.Fatalf("stale built-in package was processed: loaded=%d failures=%v", len(loaded), failures)
	}
}

func buildLoaderTestPlugin(t *testing.T, name, id, version string, panicFactory bool) string {
	t.Helper()
	coreRoot, err := filepath.Abs(filepath.Join("..", ".."))
	if err != nil {
		t.Fatal(err)
	}
	return buildLoaderTestPluginAt(t, name, id, version, panicFactory, coreRoot)
}

func buildLoaderTestPluginAt(t *testing.T, name, id, version string, panicFactory bool, coreRoot string) string {
	t.Helper()
	moduleDir := t.TempDir()
	goMod := fmt.Sprintf("module example.com/loadertest/%s\n\ngo 1.21\n\nrequire github.com/playnux/core v0.0.0\n\nreplace github.com/playnux/core => %s\n", name, coreRoot)
	if err := os.WriteFile(filepath.Join(moduleDir, "go.mod"), []byte(goMod), 0o600); err != nil {
		t.Fatal(err)
	}
	factory := "return plug{}"
	if panicFactory {
		factory = `panic("factory boom")`
	}
	source := fmt.Sprintf(`package main

import pluginapi "github.com/playnux/core/plugins/api"

type plug struct{}

func (plug) Manifest() pluginapi.Manifest {
	return pluginapi.Manifest{APIVersion: pluginapi.SupportedAPIVersion, ID: %q, Name: %q, Version: %q, Kind: pluginapi.KindStore}
}

func NewPlugin() pluginapi.Plugin {
	%s
}
`, id, strings.ToUpper(id), version, factory)
	if err := os.WriteFile(filepath.Join(moduleDir, "main.go"), []byte(source), 0o600); err != nil {
		t.Fatal(err)
	}
	binary := filepath.Join(moduleDir, "plugin.so")
	command := exec.Command("go", "build", "-buildmode=plugin", "-o", binary, ".")
	command.Dir = moduleDir
	if output, err := command.CombinedOutput(); err != nil {
		t.Fatalf("build test plugin %s: %v\n%s", name, err, output)
	}
	return binary
}

func TestLoadDirLoadsCompatiblePluginAndReportsBrokenNeighbours(t *testing.T) {
	dir := t.TempDir()
	install := func(id, version, manifestVersion string, panicFactory bool) {
		folder := filepath.Join(dir, id)
		if err := os.MkdirAll(folder, 0o700); err != nil {
			t.Fatal(err)
		}
		binary := buildLoaderTestPlugin(t, id, id, version, panicFactory)
		data, err := os.ReadFile(binary)
		if err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(folder, "plugin.so"), data, 0o700); err != nil {
			t.Fatal(err)
		}
		manifest := testManifest(id)
		manifest.Version = manifestVersion
		writeManifest(t, filepath.Join(folder, "plugin.json"), manifest)
	}
	install("good-store", "1.0.0", "1.0.0", false)
	install("crash-store", "1.0.0", "1.0.0", true)
	install("mismatch-store", "1.0.0", "2.0.0", false)

	loaded, failures := LoadDir(dir, nil)
	if len(loaded) != 1 || loaded[0].Plugin.Manifest().ID != "good-store" {
		t.Fatalf("loaded = %+v", loaded)
	}
	if len(failures) != 2 {
		t.Fatalf("failures = %+v", failures)
	}
	byID := make(map[string]LoadFailure, len(failures))
	for _, failure := range failures {
		byID[failure.PluginID] = failure
	}
	crash, ok := byID["crash-store"]
	if !ok || !strings.Contains(crash.Err.Error(), "crashed while loading") {
		t.Fatalf("crash failure = %+v", crash)
	}
	mismatch, ok := byID["mismatch-store"]
	if !ok || !strings.Contains(mismatch.Err.Error(), "1.0.0") || !strings.Contains(mismatch.Err.Error(), "2.0.0") || !strings.Contains(mismatch.Err.Error(), "restart") {
		t.Fatalf("mismatch failure = %+v", mismatch)
	}
}

func TestLoadDirReportsPluginBuiltAgainstDifferentCoreAPI(t *testing.T) {
	realCore, err := filepath.Abs(filepath.Join("..", ".."))
	if err != nil {
		t.Fatal(err)
	}
	manifestSource, err := os.ReadFile(filepath.Join(realCore, "plugins", "api", "manifest.go"))
	if err != nil {
		t.Fatal(err)
	}
	fakeCore := t.TempDir()
	if err := os.WriteFile(filepath.Join(fakeCore, "go.mod"), []byte("module github.com/playnux/core\n\ngo 1.21\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	apiDir := filepath.Join(fakeCore, "plugins", "api")
	if err := os.MkdirAll(apiDir, 0o700); err != nil {
		t.Fatal(err)
	}
	drifted := append(append([]byte{}, manifestSource...), []byte("\n// simulated ABI drift for loader test\nconst testABIDrift = 1\n")...)
	if err := os.WriteFile(filepath.Join(apiDir, "manifest.go"), drifted, 0o600); err != nil {
		t.Fatal(err)
	}

	dir := t.TempDir()
	install := func(id string, binary string, manifestVersion string) {
		folder := filepath.Join(dir, id)
		if err := os.MkdirAll(folder, 0o700); err != nil {
			t.Fatal(err)
		}
		data, err := os.ReadFile(binary)
		if err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(folder, "plugin.so"), data, 0o700); err != nil {
			t.Fatal(err)
		}
		manifest := testManifest(id)
		manifest.Version = manifestVersion
		writeManifest(t, filepath.Join(folder, "plugin.json"), manifest)
	}
	oldBinary := buildLoaderTestPluginAt(t, "oldabi-store", "oldabi-store", "1.0.0", false, fakeCore)
	freshBinary := buildLoaderTestPlugin(t, "fresh-oldabi", "fresh-oldabi", "1.0.0", false)
	install("oldabi-store", oldBinary, "1.0.0")
	install("fresh-oldabi", freshBinary, "1.0.0")

	loaded, failures := LoadDir(dir, nil)
	if len(loaded) != 1 || loaded[0].Plugin.Manifest().ID != "fresh-oldabi" {
		t.Fatalf("loaded = %+v", loaded)
	}
	if len(failures) != 1 || failures[0].PluginID != "oldabi-store" {
		t.Fatalf("failures = %+v", failures)
	}
	message := strings.ToLower(failures[0].Err.Error())
	if !strings.Contains(message, "different version") && !strings.Contains(message, "mismatch") {
		t.Fatalf("ABI mismatch failure should explain the plugin/Core mismatch: %v", failures[0].Err)
	}
}

func TestLoadDirReportsBrokenPluginAndKeepsScanning(t *testing.T) {
	dir := t.TempDir()
	brokenDir := filepath.Join(dir, "broken")
	if err := os.MkdirAll(brokenDir, 0o700); err != nil {
		t.Fatal(err)
	}
	writeManifest(t, filepath.Join(brokenDir, "plugin.json"), testManifest("broken"))
	if err := os.WriteFile(filepath.Join(brokenDir, "plugin.so"), []byte("not a Go plugin"), 0o600); err != nil {
		t.Fatal(err)
	}
	// A folder without a binary is ignored, and scanning continues after the
	// broken package instead of aborting the whole plugin folder.
	emptyDir := filepath.Join(dir, "empty")
	if err := os.MkdirAll(emptyDir, 0o700); err != nil {
		t.Fatal(err)
	}
	writeManifest(t, filepath.Join(emptyDir, "plugin.json"), testManifest("empty"))

	loaded, failures := LoadDir(dir, nil)
	if len(loaded) != 0 {
		t.Fatalf("broken packages must not load: %+v", loaded)
	}
	if len(failures) != 1 {
		t.Fatalf("failures = %+v, want only the broken package", failures)
	}
	failure := failures[0]
	if failure.PluginID != "broken" || failure.Name != "broken" {
		t.Fatalf("failure should identify the broken plugin: %+v", failure)
	}
	if !strings.Contains(failure.Err.Error(), "not a valid Go plugin") {
		t.Fatalf("unexpected failure error: %v", failure.Err)
	}
}
