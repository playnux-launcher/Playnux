package emulation

import (
	"embed"
	"fmt"
)

//go:embed plugin.json pages/emulation.html
var embeddedAssets embed.FS

// Asset serves the plugin's own HTML page and manifest from the Core binary.
func (p *Provider) Asset(name string) ([]byte, bool) {
	if name != "pages/emulation.html" {
		return nil, false
	}
	data, err := embeddedAssets.ReadFile(name)
	if err != nil {
		return nil, false
	}
	return data, true
}

// EmbeddedManifestJSON exposes the declarative manifest shipped with the
// built-in plugin for validation tests.
func EmbeddedManifestJSON() []byte {
	data, err := embeddedAssets.ReadFile("plugin.json")
	if err != nil {
		panic(fmt.Sprintf("builtin emulation manifest: %v", err))
	}
	return data
}
