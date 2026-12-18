package runner

import (
	"context"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func TestRunCommandUsesWorkingDirectoryAndReturnsOutput(t *testing.T) {
	sh, err := exec.LookPath("sh")
	if err != nil {
		t.Skip("sh is not available")
	}
	directory := t.TempDir()
	output, err := RunCommand(context.Background(), sh, directory, "-c", "pwd")
	if err != nil {
		t.Fatal(err)
	}
	if strings.TrimSpace(output) != filepath.Clean(directory) {
		t.Fatalf("command output = %q, want working directory %q", output, directory)
	}
}
