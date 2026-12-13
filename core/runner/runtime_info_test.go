package runner

import (
	"os"
	"path/filepath"
	"testing"

	gamemodel "github.com/playnux/core/game"
)

func TestRunnerNameFromPath(t *testing.T) {
	cases := map[string]string{
		"/opt/GE-Proton9-1/files/bin/wine64": "GE-Proton9-1",
		"/opt/Proton 9/proton":               "Proton 9",
		"/usr/bin/wine":                      "Wine",
		"/usr/bin/game":                      "",
		"--runner":                           "",
	}
	for input, want := range cases {
		if got := RunnerNameFromPath(input); got != want {
			t.Errorf("RunnerNameFromPath(%q) = %q, want %q", input, got, want)
		}
	}
}

func TestInstalledPlatformScansShallowExecutables(t *testing.T) {
	root := t.TempDir()
	writeExecutable(t, filepath.Join(root, "game.exe"), []byte("MZ\x00\x00"))
	game := &gamemodel.Game{IsInstalled: true, InstallDirectory: root}
	if got := InstalledPlatform(game); got != "windows" {
		t.Fatalf("InstalledPlatform() = %q, want windows", got)
	}

	writeExecutable(t, filepath.Join(root, "game-linux"), []byte("\x7fELF\x02"))
	if got := InstalledPlatform(game); got != "" {
		t.Fatalf("mixed executable formats should be ambiguous, got %q", got)
	}
}

func TestInstalledPlatformIgnoresNestedAndInstallerFiles(t *testing.T) {
	root := t.TempDir()
	writeExecutable(t, filepath.Join(root, "setup.exe"), []byte("MZ\x00\x00"))
	writeExecutable(t, filepath.Join(root, "nested", "bin", "deep", "game"), []byte("\x7fELF\x02"))
	game := &gamemodel.Game{IsInstalled: true, InstallDirectory: root}
	if got := InstalledPlatform(game); got != "" {
		t.Fatalf("InstalledPlatform() = %q, want empty for ignored executables", got)
	}
}

func writeExecutable(t *testing.T, path string, data []byte) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, data, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(path, 0o755); err != nil {
		t.Fatal(err)
	}
}
