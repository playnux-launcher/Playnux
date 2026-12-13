package host

import (
	"go/ast"
	"go/parser"
	"go/token"
	"io/fs"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
)

// TestCoreDoesNotImportPlugins guards the direction of the dependency: the
// Core defines the contracts and hosts plugins, but never imports the plugins
// module. Moving Heroic/Epic/GOG to plugins/ is only useful if this boundary
// stays locked.
// TestCoreDoesNotHardcodeStoreIDs prevents a store from regaining special
// treatment hidden in ifs. The Core may only mention generic IDs; any store
// rule must live in the plugin and arrive through the contract.
func TestCoreDoesNotHardcodeStoreIDs(t *testing.T) {
	forbidden := map[string]bool{
		"steam": true, "gog": true, "epic": true, "xbox": true, "emulation": true,
	}
	root := filepath.Join("..", "..")
	checked := 0
	err := filepath.WalkDir(root, func(path string, entry fs.DirEntry, walkErr error) error {
		if walkErr != nil {
			return walkErr
		}
		if entry.IsDir() {
			name := entry.Name()
			// cmd/ holds manual debugging tools, not the Core.
			if name == "plugins" || name == ".git" || name == "cmd" {
				return filepath.SkipDir
			}
			// Platform built-ins may recognize platform-specific application
			// directories (for example, Steam runtime folders) while scanning
			// local games. They are not external store implementations.
			if filepath.Clean(path) == filepath.Join(root, "sources", "builtin") {
				return filepath.SkipDir
			}
			return nil
		}
		if !strings.HasSuffix(entry.Name(), ".go") || strings.HasSuffix(entry.Name(), "_test.go") {
			return nil
		}
		parsed, err := parser.ParseFile(token.NewFileSet(), path, nil, 0)
		if err != nil {
			return err
		}
		checked++
		ast.Inspect(parsed, func(node ast.Node) bool {
			literal, ok := node.(*ast.BasicLit)
			if !ok || literal.Kind != token.STRING {
				return true
			}
			value, err := strconv.Unquote(literal.Value)
			if err == nil && forbidden[strings.ToLower(strings.TrimSpace(value))] {
				t.Errorf("%s references store %q directly; use a store capability", path, value)
			}
			return true
		})
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	if checked == 0 {
		t.Fatal("no Go files found in the Core")
	}
}

func TestCoreDoesNotImportPlugins(t *testing.T) {
	root := filepath.Join("..", "..")
	checked := 0
	err := filepath.WalkDir(root, func(path string, entry fs.DirEntry, walkErr error) error {
		if walkErr != nil {
			return walkErr
		}
		if entry.IsDir() {
			if entry.Name() == "plugins" || entry.Name() == ".git" {
				return filepath.SkipDir
			}
			return nil
		}
		if !strings.HasSuffix(entry.Name(), ".go") {
			return nil
		}
		parsed, err := parser.ParseFile(token.NewFileSet(), path, nil, parser.ImportsOnly)
		if err != nil {
			return err
		}
		checked++
		for _, imported := range parsed.Imports {
			value, err := strconv.Unquote(imported.Path.Value)
			if err != nil {
				return err
			}
			if strings.HasPrefix(value, "github.com/playnux/plugins") {
				t.Errorf("%s imports %s: the Core must not depend on the plugins module", path, value)
			}
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	if checked == 0 {
		t.Fatal("no Go files found in the Core")
	}
}
