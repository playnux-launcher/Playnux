package main

import (
	"testing"

	"github.com/playnux/core/plugins/api"
)

func TestBuiltinProvidersAndExternalIDs(t *testing.T) {
	providers := defaultProviders()
	if len(providers) != 2 {
		t.Fatalf("builtin providers = %d", len(providers))
	}
	ids := map[string]bool{}
	for _, provider := range providers {
		plugin, ok := provider.(pluginapi.Plugin)
		if !ok {
			t.Fatalf("provider %T does not implement pluginapi.Plugin", provider)
		}
		ids[plugin.Manifest().ID] = true
	}
	if !ids["linux"] || !ids["emulation"] {
		t.Fatalf("builtin provider ids = %v", ids)
	}
	if !builtinPluginID("linux") || !builtinPluginID("emulation") || builtinPluginID("steam") {
		t.Fatal("builtinPluginID should ignore only compiled-in plugins")
	}
}
