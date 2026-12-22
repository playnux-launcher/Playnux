//go:build !linux

package host

import (
	"errors"

	"github.com/playnux/core/plugins/api"
)

// LoadDir does not load plugins outside Linux. The Playnux desktop is
// distributed for Linux; this stub keeps the package building on other targets.
func LoadDir(string, pluginapi.FileSystem) ([]LoadedPlugin, []LoadFailure) {
	return nil, []LoadFailure{{Err: errors.New("external plugins are only supported on Linux")}}
}

// LoadDirExcluding mirrors LoadDir on unsupported platforms.
func LoadDirExcluding(string, pluginapi.FileSystem, map[string]struct{}) ([]LoadedPlugin, []LoadFailure) {
	return nil, []LoadFailure{{Err: errors.New("external plugins are only supported on Linux")}}
}
