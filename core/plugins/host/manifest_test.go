package host

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/playnux/core/plugins/api"
)

func testManifest(id string) pluginapi.Manifest {
	return pluginapi.Manifest{
		APIVersion: pluginapi.SupportedAPIVersion,
		ID:         id,
		Name:       id,
		Version:    "1.0.0",
		Kind:       pluginapi.KindUtility,
	}
}

func writeManifest(t *testing.T, path string, manifest pluginapi.Manifest) {
	t.Helper()
	data, err := json.Marshal(manifest)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, data, 0o600); err != nil {
		t.Fatal(err)
	}
}

func TestVerifyPackageManifestAcceptsMatchingPackage(t *testing.T) {
	dir := t.TempDir()
	pluginPath := filepath.Join(dir, "plugin.so")
	writeManifest(t, filepath.Join(dir, "plugin.json"), testManifest("demo"))
	if err := verifyPackageManifest(pluginPath, testManifest("demo")); err != nil {
		t.Fatalf("valid package rejected: %v", err)
	}
}

func TestVerifyPackageManifestRejectsMismatches(t *testing.T) {
	dir := t.TempDir()
	pluginPath := filepath.Join(dir, "plugin.so")
	writeManifest(t, filepath.Join(dir, "plugin.json"), testManifest("demo"))

	otherID := testManifest("another")
	if err := verifyPackageManifest(pluginPath, otherID); err == nil || !strings.Contains(err.Error(), "id") {
		t.Fatalf("mismatched id = %v", err)
	}

	otherVersion := testManifest("demo")
	otherVersion.Version = "2.0.0"
	if err := verifyPackageManifest(pluginPath, otherVersion); err == nil || !strings.Contains(err.Error(), "version") {
		t.Fatalf("mismatched version = %v", err)
	}
}

func TestVerifyPackageManifestRejectsMissingFile(t *testing.T) {
	err := verifyPackageManifest(filepath.Join(t.TempDir(), "plugin.so"), testManifest("demo"))
	if err == nil || !strings.Contains(err.Error(), "missing") {
		t.Fatalf("missing plugin.json = %v", err)
	}
}

func TestReadManifestFileRejectsUnsupportedAPIVersion(t *testing.T) {
	path := filepath.Join(t.TempDir(), "plugin.json")
	manifest := testManifest("demo")
	manifest.APIVersion = pluginapi.SupportedAPIVersion + 1
	writeManifest(t, path, manifest)

	if _, err := ReadManifestFile(path); err == nil || !strings.Contains(err.Error(), "apiVersion") {
		t.Fatalf("future apiVersion = %v", err)
	}
}

func TestScanInstalledIgnoresFoldersWithoutManifest(t *testing.T) {
	dir := t.TempDir()
	writeManifest(t, filepath.Join(dir, "demo", "plugin.json"), testManifest("demo"))
	if err := os.MkdirAll(filepath.Join(dir, "empty"), 0o700); err != nil {
		t.Fatal(err)
	}

	installed, failures := ScanInstalled(dir)
	if len(installed) != 1 || installed[0].Manifest.ID != "demo" {
		t.Fatalf("ScanInstalled = %v", installed)
	}
	if len(failures) != 0 {
		t.Fatalf("unexpected failures: %v", failures)
	}
}

func TestVerifyInstalledSignatureRejectsTamperedSidecarBeforeOpen(t *testing.T) {
	dir := t.TempDir()
	pluginPath := filepath.Join(dir, "plugin.so")
	manifest := testManifest("demo")
	writeManifest(t, filepath.Join(dir, "plugin.json"), manifest)

	// No sidecar: unsigned local/development package is accepted.
	if err := verifyInstalledSignature(pluginPath); err != nil {
		t.Fatalf("unsigned package rejected: %v", err)
	}

	// A sidecar for another identity/version is rejected.
	if err := os.WriteFile(filepath.Join(dir, "playnux-signature.json"), []byte(`{
		"format": "playnux-package-v1",
		"id": "other",
		"version": "1.0.0",
		"sha256": "aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa",
		"signature": "AAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAA==",
		"keyId": "official-2026"
	}`), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := loadPlugin(pluginPath, nil); err == nil || !strings.Contains(err.Error(), "signature") {
		t.Fatalf("tampered signature sidecar was not rejected before open: %v", err)
	}
}
