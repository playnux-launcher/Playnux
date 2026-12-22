package plugins

import (
	"archive/zip"
	"bytes"
	"os"
	"strings"
	"testing"
)

func TestExtractPackageRejectsDuplicateAndSymlink(t *testing.T) {
	t.Run("duplicate entry", func(t *testing.T) {
		var buffer bytes.Buffer
		writer := zip.NewWriter(&buffer)
		for _, content := range []string{"one", "two"} {
			file, err := writer.Create("plugin.json")
			if err != nil {
				t.Fatal(err)
			}
			if _, err := file.Write([]byte(content)); err != nil {
				t.Fatal(err)
			}
		}
		if err := writer.Close(); err != nil {
			t.Fatal(err)
		}
		if err := extractPackage(buffer.Bytes(), t.TempDir()); err == nil || !strings.Contains(err.Error(), "duplicate") {
			t.Fatalf("duplicate entry error = %v", err)
		}
	})

	t.Run("symlink entry", func(t *testing.T) {
		var buffer bytes.Buffer
		writer := zip.NewWriter(&buffer)
		header := &zip.FileHeader{Name: "link"}
		header.SetMode(os.ModeSymlink | 0o777)
		file, err := writer.CreateHeader(header)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := file.Write([]byte("../../etc/passwd")); err != nil {
			t.Fatal(err)
		}
		if err := writer.Close(); err != nil {
			t.Fatal(err)
		}
		if err := extractPackage(buffer.Bytes(), t.TempDir()); err == nil || !strings.Contains(err.Error(), "symbolic link") {
			t.Fatalf("symlink entry error = %v", err)
		}
	})
}
