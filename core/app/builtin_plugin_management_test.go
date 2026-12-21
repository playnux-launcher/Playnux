package app

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"testing"

	"github.com/playnux/core/api/system"
	pluginapi "github.com/playnux/core/plugins/api"
	builtinemulation "github.com/playnux/core/sources/builtin/emulation"
	builtinlinux "github.com/playnux/core/sources/builtin/linux"
	"github.com/playnux/core/sources/contracts"
)

type externalLocalConsumer struct{ *builtinlinux.Provider }

func (p *externalLocalConsumer) ID() string { return "external-local" }
func (p *externalLocalConsumer) Manifest() pluginapi.Manifest {
	manifest := p.Provider.Manifest()
	manifest.ID = "external-local"
	manifest.Actions = nil
	manifest.Screens = nil
	manifest.MenuActions = nil
	return manifest
}

func newBuiltinPluginTestApp(t *testing.T, pluginDir string) *App {
	t.Helper()
	t.Setenv("PLAYNUX_PLUGIN_DIR", pluginDir)
	core, err := New(":memory:", nil, nil,
		[]store.StoreProvider{builtinlinux.NewProvider(), builtinemulation.NewProvider()}, nil)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = core.Close() })
	return core
}

func TestBuiltinPluginsCannotBeManagedAsExternalPackages(t *testing.T) {
	pluginDir := t.TempDir()
	core := newBuiltinPluginTestApp(t, pluginDir)
	ctx := context.Background()

	for _, id := range []string{"linux", "emulation"} {
		if err := core.InstallPlugin(ctx, PluginInstallRequest{Origin: system.PluginOriginCatalog, ID: id}); err == nil {
			t.Errorf("catalog install of built-in %q succeeded", id)
		}
		if err := core.RemovePlugin(ctx, id); err == nil {
			t.Errorf("removal of built-in %q succeeded", id)
		}
		if err := core.SetPluginEnabled(ctx, id, false); err == nil {
			t.Errorf("disabling built-in %q succeeded", id)
		}
		if err := core.SetPluginEnabled(ctx, id, true); err == nil {
			t.Errorf("re-enabling built-in %q through external-plugin controls succeeded", id)
		}
		status, err := core.GetPluginStatus(ctx, id)
		if err != nil || !status.Installed || !status.Loaded {
			t.Errorf("built-in %q status = %+v, %v; want installed and loaded", id, status, err)
		}
	}

	manifest := builtinemulation.NewProvider().Manifest()
	archive := pluginArchive(t, manifest, []byte("old external binary"))
	packagePath := filepath.Join(t.TempDir(), "old-emulation.zip")
	if err := os.WriteFile(packagePath, archive, 0o600); err != nil {
		t.Fatal(err)
	}
	if err := core.InstallPlugin(ctx, PluginInstallRequest{Origin: system.PluginOriginPackage, Path: packagePath}); err == nil {
		t.Fatal("local package that shadows a built-in was installed")
	}
	if _, err := os.Stat(filepath.Join(pluginDir, "emulation")); !os.IsNotExist(err) {
		t.Fatalf("shadow package was written to disk: %v", err)
	}
}

func TestExternalPluginCannotClaimBuiltinStatusByImplementingCapability(t *testing.T) {
	plugin := &externalLocalConsumer{Provider: builtinlinux.NewProvider()}
	core, err := New(":memory:", nil, nil, []store.StoreProvider{plugin}, []pluginapi.Plugin{plugin})
	if err != nil {
		t.Fatal(err)
	}
	defer core.Close()
	if core.isBuiltinPlugin("external-local") {
		t.Fatal("external plugin was classified as built-in based on its capability interface")
	}
}

func TestOldBuiltinPackagesAreHiddenFromCatalogAndReportedAsBuiltin(t *testing.T) {
	pluginDir := t.TempDir()
	for _, provider := range []*builtinlinux.Provider{builtinlinux.NewProvider()} {
		manifest := provider.Manifest()
		manifest.Version = "0.1.0-alpha"
		writeOldBuiltinManifest(t, pluginDir, manifest)
	}
	manifest := builtinemulation.NewProvider().Manifest()
	manifest.Version = "0.1.0-alpha"
	writeOldBuiltinManifest(t, pluginDir, manifest)

	core := newBuiltinPluginTestApp(t, pluginDir)
	ctx := context.Background()
	catalog, err := core.GetPluginCatalog(ctx)
	if err != nil {
		t.Fatal(err)
	}
	for _, item := range catalog.Items {
		if item.ID == "linux" || item.ID == "emulation" {
			t.Errorf("obsolete built-in package appeared in catalog: %+v", item)
		}
	}
	plugins, err := core.GetPlugins(ctx, "")
	if err != nil {
		t.Fatal(err)
	}
	for _, item := range plugins {
		if item.ID == "linux" || item.ID == "emulation" {
			if !item.Builtin || item.Version == "0.1.0-alpha" {
				t.Errorf("built-in status used stale package metadata: %+v", item)
			}
		}
	}
}

func writeOldBuiltinManifest(t *testing.T, dir string, manifest pluginapi.Manifest) {
	t.Helper()
	target := filepath.Join(dir, manifest.ID)
	if err := os.MkdirAll(target, 0o700); err != nil {
		t.Fatal(err)
	}
	data, err := json.Marshal(manifest)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(target, "plugin.json"), data, 0o600); err != nil {
		t.Fatal(err)
	}
}
