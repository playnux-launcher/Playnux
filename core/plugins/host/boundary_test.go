package host

import (
	"go/parser"
	"go/token"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
)

// TestPluginLayerDoesNotImportCoreImplementation guards the direction of the
// dependency: plugins/api is public; this plugin host implementation must not
// depend on the Core implementation (app), the database, the built-in stores,
// metadata, or Wails. Without that, an external plugin would drag all of
// Playnux into compiling again.
func TestPluginLayerDoesNotImportCoreImplementation(t *testing.T) {
	forbidden := []string{
		"github.com/playnux/core/app",
		"github.com/playnux/core/database",
		"github.com/playnux/core/metadata",
		"github.com/playnux/core/sources/contracts/builtins",
		"github.com/wailsapp",
	}
	for _, dir := range []string{".", filepath.Join("..", "api")} {
		checkImports(t, dir, "", forbidden)
	}
}

// TestAppDoesNotImportConcretePlugins ensures the Core orchestrates metadata
// and compatibility through the contracts alone. Wiring IGDB, SteamGridDB,
// ProtonDB, or AntiCheat is the composition point's job, not the app's.
func TestAppDoesNotImportConcretePlugins(t *testing.T) {
	forbidden := []string{
		"github.com/playnux/plugins/metadata/factory",
		"github.com/playnux/plugins/metadata/igdb",
		"github.com/playnux/plugins/metadata/steamgriddb",
		"github.com/playnux/plugins/metadata/protondb",
		"github.com/playnux/plugins/metadata/anticheat",
		"github.com/playnux/core/sources/contracts/builtins",
	}
	checkImports(t, filepath.Join("..", "..", "app"), "_test.go", forbidden)
}

func checkImports(t *testing.T, dir, skipSuffix string, forbidden []string) {
	t.Helper()
	files, err := filepath.Glob(filepath.Join(dir, "*.go"))
	if err != nil {
		t.Fatalf("list %s: %v", dir, err)
	}
	checked := 0
	for _, file := range files {
		if skipSuffix != "" && strings.HasSuffix(file, skipSuffix) {
			continue
		}
		checked++
		parsed, err := parser.ParseFile(token.NewFileSet(), file, nil, parser.ImportsOnly)
		if err != nil {
			t.Fatalf("read imports from %s: %v", file, err)
		}
		for _, imported := range parsed.Imports {
			path, err := strconv.Unquote(imported.Path.Value)
			if err != nil {
				t.Fatalf("invalid import in %s: %v", file, err)
			}
			for _, prefix := range forbidden {
				if path == prefix || strings.HasPrefix(path, prefix+"/") {
					t.Errorf("%s imports %s: the plugin layer must not depend on the Core implementation", file, path)
				}
			}
		}
	}
	if checked == 0 {
		t.Fatalf("no Go files found in %s", dir)
	}
}
