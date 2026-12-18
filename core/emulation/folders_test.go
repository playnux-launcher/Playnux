package emulation

import (
	"os"
	"path/filepath"
	"testing"
)

func TestNormalizeROMFolder(t *testing.T) {
	t.Parallel()

	root := t.TempDir()
	folder := filepath.Join(root, "ROMs Folder")
	if err := os.Mkdir(folder, 0o755); err != nil {
		t.Fatal(err)
	}
	got, err := normalizeROMFolder(folder)
	if err != nil {
		t.Fatal(err)
	}
	if got != folder {
		t.Fatalf("normalizeROMFolder() = %q, want %q", got, folder)
	}

	file := filepath.Join(root, "not-a-folder")
	if err := os.WriteFile(file, []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := normalizeROMFolder(file); err == nil {
		t.Fatal("normalizeROMFolder() accepted a regular file")
	}
}

func TestNormalizeROMFolderPathRejectsEmptyPath(t *testing.T) {
	t.Parallel()
	if _, err := normalizeROMFolderPath("  "); err == nil {
		t.Fatal("normalizeROMFolderPath() accepted an empty path")
	}
}
