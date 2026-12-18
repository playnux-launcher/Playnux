package app

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// TestCoreHasNoPluginIDBranches guards the contract boundary: Core code must
// not switch behavior on the ID of an installed plugin.
func TestCoreHasNoPluginIDBranches(t *testing.T) {
	ids := []string{"protondb", "anticheat", "steam", "epic", "gog", "xbox", "emulation", "igdb", "steamgriddb"}
	roots := []string{".", filepath.Join("..", "plugins")}
	for _, root := range roots {
		err := filepath.WalkDir(root, func(path string, entry os.DirEntry, err error) error {
			if err != nil {
				return err
			}
			if entry.IsDir() || !strings.HasSuffix(entry.Name(), ".go") || strings.HasSuffix(entry.Name(), "_test.go") {
				return nil
			}
			data, err := os.ReadFile(path)
			if err != nil {
				return err
			}
			text := string(data)
			for _, id := range ids {
				if strings.Contains(text, `"`+id+`"`) {
					t.Errorf("%s branches on plugin id %q", path, id)
				}
			}
			return nil
		})
		if err != nil {
			t.Fatal(err)
		}
	}
}
