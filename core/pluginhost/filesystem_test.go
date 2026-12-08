package pluginhost

import (
	"context"
	"os"
	"path/filepath"
	"testing"

	"github.com/playnux/core/pluginapi"
)

func TestFileSystemSearchHonoursExtensionDepthAndLimit(t *testing.T) {
	root := t.TempDir()
	if err := os.MkdirAll(filepath.Join(root, "nested"), 0o755); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"top.json", "top.txt", "nested/deep.json", "nested/other.txt"} {
		if err := os.WriteFile(filepath.Join(root, filepath.FromSlash(name)), []byte("x"), 0o644); err != nil {
			t.Fatal(err)
		}
	}

	fs := NewFileSystem()
	found, err := fs.Search(context.Background(), pluginapi.SearchRequest{
		Roots:      []string{root},
		Extensions: []string{"json"},
		MaxDepth:   1,
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(found) != 1 || found[0].Name != "top.json" {
		t.Fatalf("busca com profundidade 1 = %+v", found)
	}

	found, err = fs.Search(context.Background(), pluginapi.SearchRequest{
		Roots:    []string{root},
		Names:    []string{"DEEP.JSON"},
		MaxDepth: 2,
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(found) != 1 || found[0].Name != "deep.json" {
		t.Fatalf("search by name = %+v", found)
	}

	found, err = fs.Search(context.Background(), pluginapi.SearchRequest{
		Roots:    []string{root},
		MaxDepth: 2,
		Limit:    1,
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(found) != 1 {
		t.Fatalf("result limit ignored: %d", len(found))
	}
}

func TestFileSystemReadFileRespectsLimit(t *testing.T) {
	root := t.TempDir()
	path := filepath.Join(root, "config.json")
	if err := os.WriteFile(path, []byte(`{"ok":true}`), 0o644); err != nil {
		t.Fatal(err)
	}
	fs := NewFileSystem()
	data, err := fs.ReadFile(context.Background(), path, 0)
	if err != nil || string(data) != `{"ok":true}` {
		t.Fatalf("read = %q, error = %v", data, err)
	}
	if _, err := fs.ReadFile(context.Background(), path, 4); err == nil {
		t.Fatal("the read limit should fail")
	}
	if _, err := fs.ReadFile(context.Background(), root, 0); err == nil {
		t.Fatal("reading a folder should fail")
	}
	found, err := fs.Search(context.Background(), pluginapi.SearchRequest{
		Roots: []string{path},
	})
	if err != nil || len(found) != 0 {
		t.Fatalf("search in file = %+v, error = %v", found, err)
	}
}
