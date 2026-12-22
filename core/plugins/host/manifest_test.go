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
	if err := verifyPackageManifest(pluginPath, otherID); err == nil || !strings.Contains(err.Error(), "id") || !strings.Contains(err.Error(), "restart") {
		t.Fatalf("mismatched id = %v", err)
	}

	otherVersion := testManifest("demo")
	otherVersion.Version = "2.0.0"
	err := verifyPackageManifest(pluginPath, otherVersion)
	if err == nil || !strings.Contains(err.Error(), "version") {
		t.Fatalf("mismatched version = %v", err)
	}
	for _, want := range []string{"plugin \"demo\"", "1.0.0", "2.0.0", "restart", "reinstall demo 1.0.0"} {
		if !strings.Contains(err.Error(), want) {
			t.Fatalf("mismatched version error %q should mention %q", err.Error(), want)
		}
	}

	otherMinor := testManifest("demo")
	otherMinor.APIMinorVersion = pluginapi.SupportedAPIMinorVersion
	if err := verifyPackageManifest(pluginPath, otherMinor); err == nil || !strings.Contains(err.Error(), "API") || !strings.Contains(err.Error(), "restart") {
		t.Fatalf("mismatched API minor = %v", err)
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

	if _, err := ReadManifestFile(path); err == nil || !strings.Contains(err.Error(), "API") {
		t.Fatalf("future apiVersion = %v", err)
	}
}

func TestReadManifestFileAcceptsAPIMinorAndRejectsFutureOrNegative(t *testing.T) {
	path := filepath.Join(t.TempDir(), "plugin.json")
	for _, test := range []struct {
		name         string
		major, minor int
		wantErr      bool
	}{
		{"3.0", 3, 0, false},
		{"3.1", 3, 1, false},
		{"3.2", 3, 2, true},
		{"4.0", 4, 0, true},
		{"negative minor", 3, -1, true},
	} {
		t.Run(test.name, func(t *testing.T) {
			manifest := testManifest("demo")
			manifest.APIVersion, manifest.APIMinorVersion = test.major, test.minor
			writeManifest(t, path, manifest)
			_, err := ReadManifestFile(path)
			if (err != nil) != test.wantErr {
				t.Fatalf("ReadManifestFile error = %v, wantErr %v", err, test.wantErr)
			}
		})
	}
}

func TestReadInstalledManifestKeepsFutureMinorVisibleAsIncompatible(t *testing.T) {
	path := filepath.Join(t.TempDir(), "plugin.json")
	manifest := testManifest("demo")
	manifest.APIMinorVersion = pluginapi.SupportedAPIMinorVersion + 1
	writeManifest(t, path, manifest)
	installed, err := ReadInstalledManifest(path)
	if err != nil {
		t.Fatalf("ReadInstalledManifest rejected structurally valid future minor: %v", err)
	}
	if installed.Compatible() {
		t.Fatal("future minor was marked compatible")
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
