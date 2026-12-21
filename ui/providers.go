package main

import (
	"log"

	"github.com/playnux/core/plugins/api"
	pluginhost "github.com/playnux/core/plugins/host"
	builtinemulation "github.com/playnux/core/sources/builtin/emulation"
	local "github.com/playnux/core/sources/builtin/linux"
	"github.com/playnux/core/sources/contracts"
)

// defaultProviders builds the built-in plugins compiled with the Core: local
// system games and emulation. Stores and metadata are external plugins loaded
// from ~/.local/share/playnux/plugins.
func defaultProviders() []store.StoreProvider {
	return []store.StoreProvider{local.NewProvider(), builtinemulation.NewProvider()}
}

func builtinPluginID(id string) bool {
	return id == "linux" || id == "emulation"
}

// loadExternalPlugins opens the installed .so files and separates the ones that
// are also stores.
func loadExternalPlugins() ([]store.StoreProvider, []pluginapi.Plugin, []pluginhost.LoadFailure) {
	dir, err := pluginhost.DefaultDir()
	if err != nil {
		log.Printf("resolve plugins folder: %v", err)
		return nil, nil, []pluginhost.LoadFailure{{Path: dir, Name: "Plugin directory", Err: err}}
	}
	loaded, failures := pluginhost.LoadDir(dir, pluginhost.NewFileSystem())
	for _, failure := range failures {
		log.Printf("plugin %s skipped: %v", failure.Path, failure.Err)
	}
	providers := make([]store.StoreProvider, 0, len(loaded))
	plugins := make([]pluginapi.Plugin, 0, len(loaded))
	for _, item := range loaded {
		if builtinPluginID(item.Plugin.Manifest().ID) {
			log.Printf("external plugin %s ignored: built into Playnux", item.Plugin.Manifest().ID)
			continue
		}
		plugins = append(plugins, item.Plugin)
		if item.Provider != nil {
			providers = append(providers, item.Provider)
		}
	}
	if len(loaded) > 0 {
		log.Printf("%d external plugin(s) loaded from %s", len(loaded), dir)
	}
	return providers, plugins, failures
}
