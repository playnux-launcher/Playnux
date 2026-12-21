package plugins

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/playnux/core/plugins/api"
)

func TestValidatePluginPagesRequiresDeclaredFiles(t *testing.T) {
	stage := t.TempDir()
	manifest := pluginapi.Manifest{ID: "demo", Screens: []pluginapi.PluginScreen{{ID: "status", Title: "Status", Page: "pages/status.html"}}}
	if err := validatePluginPages(stage, manifest); err == nil || !strings.Contains(err.Error(), "pages/status.html") {
		t.Fatalf("missing page error = %v", err)
	}
	if err := os.MkdirAll(filepath.Join(stage, "pages"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(stage, "pages", "status.html"), []byte("ok"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := validatePluginPages(stage, manifest); err != nil {
		t.Fatalf("present page rejected: %v", err)
	}
	manifest.Screens[0].Page = "../escape.html"
	if err := validatePluginPages(stage, manifest); err == nil {
		t.Fatal("unsafe page path accepted")
	}
}

func TestValidatePluginPagesRequiresDeclaredIconAsset(t *testing.T) {
	stage := t.TempDir()
	manifest := pluginapi.Manifest{ID: "demo", Icon: "assets/icon.png"}
	if err := validatePluginPages(stage, manifest); err == nil || !strings.Contains(err.Error(), "icon assets/icon.png") {
		t.Fatalf("missing icon error = %v", err)
	}
	if err := os.MkdirAll(filepath.Join(stage, "assets"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(stage, "assets", "icon.png"), []byte("png"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := validatePluginPages(stage, manifest); err != nil {
		t.Fatalf("present icon rejected: %v", err)
	}
}
