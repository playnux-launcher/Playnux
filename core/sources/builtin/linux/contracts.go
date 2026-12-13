package linux

import (
	"github.com/playnux/core/plugins/api"
	"github.com/playnux/core/sources/contracts"
)

var (
	_ store.StoreProvider     = (*Provider)(nil)
	_ pluginapi.Plugin        = (*Provider)(nil)
	_ store.LocalProvider     = (*Provider)(nil)
	_ store.LocalLibrary      = (*Provider)(nil)
	_ store.LibraryClassifier = (*Provider)(nil)
)
