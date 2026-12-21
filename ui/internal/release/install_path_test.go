package release

import (
	"path/filepath"
	"testing"
)

func TestIsManagedInstallPath(t *testing.T) {
	home := filepath.Join(string(filepath.Separator), "home", "gamer")
	tests := []struct {
		name string
		path string
		want bool
	}{
		{"system tar install", "/opt/playnux/playnux", true},
		{"user tar install", filepath.Join(home, ".local", "opt", "playnux", "playnux"), true},
		{"package-managed install", "/usr/bin/playnux", false},
		{"unrelated local binary", filepath.Join(home, "bin", "playnux"), false},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			if got := isManagedInstallPath(test.path, home); got != test.want {
				t.Fatalf("isManagedInstallPath(%q, %q) = %t, want %t", test.path, home, got, test.want)
			}
		})
	}
}
