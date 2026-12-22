//go:build linux

package host

import (
	"os"
	"path/filepath"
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
