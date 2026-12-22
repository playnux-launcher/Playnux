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
	builtins := builtinPluginIDs()
	if _, ok := builtins["linux"]; !ok {
		t.Fatal("local games provider should be excluded from external plugin loading")
	}
	if _, ok := builtins["emulation"]; !ok {
		t.Fatal("emulation provider should be excluded from external plugin loading")
	}
	if _, ok := builtins["steam"]; ok {
		t.Fatal("external Steam plugin should not be excluded")
	}
}
