package library

import (
	"os"
	"path/filepath"
	"testing"
)

func TestNormalizeFolder(t *testing.T) {
	t.Parallel()

	root := t.TempDir()
	folder := filepath.Join(root, "Games Folder")
	if err := os.Mkdir(folder, 0o755); err != nil {
		t.Fatal(err)
	}
	got, err := normalizeFolder(folder)
	if err != nil {
		t.Fatal(err)
	}
	if got != folder {
		t.Fatalf("normalizeFolder() = %q, want %q", got, folder)
	}

	file := filepath.Join(root, "not-a-folder")
	if err := os.WriteFile(file, []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := normalizeFolder(file); err == nil {
		t.Fatal("normalizeFolder() accepted a regular file")
	}
}

func TestNormalizeFolderPathRejectsEmptyPath(t *testing.T) {
	t.Parallel()
	if _, err := normalizeFolderPath("  "); err == nil {
		t.Fatal("normalizeFolderPath() accepted an empty path")
	}
}
