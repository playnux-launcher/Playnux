package pluginapi

// AssetProvider lets a compiled-in plugin serve its own HTML pages and static
// assets through the same /plugin-page route used by packaged plugins.
type AssetProvider interface {
	Asset(name string) ([]byte, bool)
}
