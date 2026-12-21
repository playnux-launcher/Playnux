package catalog

import (
	"archive/zip"
	"bytes"
	"crypto/ed25519"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
)

// SignatureFormat versions the canonical payload signed in the release process.
const SignatureFormat = "playnux-package-v1"
const InstalledSignatureFormat = "playnux-installed-v2"
const maxInstalledArtifactSize = 128 << 20

// OfficialKeyID is the public key used for new official release signatures.
// Keep prior public keys here while catalog entries signed by them remain live.
const OfficialKeyID = "official-2026-2"

// officialPublicKeys embeds only public keys. The private release key lives
// outside the repository (CI secret / offline storage).
var officialPublicKeys = map[string]ed25519.PublicKey{
	"official-2026": mustDecodePublicKey("EDfpLq1uKfGZsXDpm1s6LKpIYy8B7G/3JBSleEEGA2k="),
	OfficialKeyID:    mustDecodePublicKey("gtLCMbUc6816+NtnXeK0znQgHkhScDQCBu2eBTHPyYQ="),
}

func mustDecodePublicKey(value string) ed25519.PublicKey {
	raw, err := base64.StdEncoding.DecodeString(value)
	if err != nil || len(raw) != ed25519.PublicKeySize {
		panic("catalog: invalid embedded official public key")
	}
	return ed25519.PublicKey(raw)
}

// OfficialPublicKeys returns a copy of the trusted public keys keyed by key ID.
func OfficialPublicKeys() map[string]ed25519.PublicKey {
	keys := make(map[string]ed25519.PublicKey, len(officialPublicKeys))
	for id, key := range officialPublicKeys {
		keys[id] = append(ed25519.PublicKey(nil), key...)
	}
	return keys
}

// SignaturePayload returns the canonical bytes covered by the release signature:
// format, plugin/theme id, exact version, and exact artifact SHA-256.
func SignaturePayload(entry RegistryEntry) []byte {
	return []byte(strings.Join([]string{
		SignatureFormat,
		entry.ID,
		entry.Version,
		entry.SHA256,
	}, "\n"))
}

// SignEntry returns a copy of entry signed with the given private key.
func SignEntry(entry RegistryEntry, keyID string, privateKey ed25519.PrivateKey) (RegistryEntry, error) {
	if len(privateKey) != ed25519.PrivateKeySize {
		return RegistryEntry{}, fmt.Errorf("catalog: invalid signing key")
	}
	if strings.TrimSpace(keyID) == "" {
		keyID = OfficialKeyID
	}
	entry.KeyID = keyID
	entry.Signature = base64.StdEncoding.EncodeToString(ed25519.Sign(privateKey, SignaturePayload(entry)))
	return entry, nil
}

// VerifySignatureWithKeys checks the entry signature against the supplied keys.
// Identity, version, and SHA-256 are all covered by the signature.
func VerifySignatureWithKeys(entry RegistryEntry, keys map[string]ed25519.PublicKey) error {
	if entry.Signature == "" {
		return fmt.Errorf("catalog: %s is not signed", entry.ID)
	}
	keyID := entry.KeyID
	if keyID == "" {
		keyID = OfficialKeyID
	}
	publicKey, ok := keys[keyID]
	if !ok || len(publicKey) != ed25519.PublicKeySize {
		return fmt.Errorf("catalog: %s uses an unknown signing key %q", entry.ID, keyID)
	}
	signature, err := base64.StdEncoding.DecodeString(entry.Signature)
	if err != nil || len(signature) != ed25519.SignatureSize {
		return fmt.Errorf("catalog: %s has an invalid signature encoding", entry.ID)
	}
	if !ed25519.Verify(publicKey, SignaturePayload(entry), signature) {
		return fmt.Errorf("catalog: the signature for %s does not match its identity, version, or SHA-256", entry.ID)
	}
	return nil
}

// VerifySignature checks the entry with the embedded official public keys.
func VerifySignature(entry RegistryEntry) error {
	return VerifySignatureWithKeys(entry, officialPublicKeys)
}

// InstalledSignatureFile is the sidecar written on catalog install so the
// loader can verify package identity/version/signature before opening a .so.
const InstalledSignatureFile = "playnux-signature.json"
const InstalledArtifactFile = "playnux-package.zip"

// PackageSignature is the installed sidecar content.
type PackageSignature struct {
	Format    string `json:"format"`
	ID        string `json:"id"`
	Version   string `json:"version"`
	SHA256    string `json:"sha256"`
	Signature string `json:"signature"`
	KeyID     string `json:"keyId,omitempty"`
}

// WriteInstalledSignature writes the sidecar for a catalog-installed package.
func WriteInstalledSignature(dir string, entry RegistryEntry, id, version string) error {
	sidecar := PackageSignature{
		Format: InstalledSignatureFormat, ID: id, Version: version,
		SHA256: entry.SHA256, Signature: entry.Signature, KeyID: entry.KeyID,
	}
	data, err := json.MarshalIndent(sidecar, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(filepath.Join(dir, InstalledSignatureFile), append(data, '\n'), 0o644)
}

// WriteInstalledArtifact retains the exact signed archive so the loader can
// verify that an installed native binary still matches the signed package.
func WriteInstalledArtifact(dir string, artifact []byte) error {
	return os.WriteFile(filepath.Join(dir, InstalledArtifactFile), artifact, 0o600)
}

// ReadInstalledSignature reads the sidecar. found=false means an unsigned
// local/development package (catalog packages always have a sidecar).
func ReadInstalledSignature(dir string) (PackageSignature, bool, error) {
	data, err := os.ReadFile(filepath.Join(dir, InstalledSignatureFile))
	if os.IsNotExist(err) {
		return PackageSignature{}, false, nil
	}
	if err != nil {
		return PackageSignature{}, false, err
	}
	var sidecar PackageSignature
	if err := json.Unmarshal(data, &sidecar); err != nil {
		return PackageSignature{}, false, fmt.Errorf("invalid %s: %w", InstalledSignatureFile, err)
	}
	if sidecar.Format != SignatureFormat && sidecar.Format != InstalledSignatureFormat {
		return PackageSignature{}, false, fmt.Errorf("unsupported package signature format %q", sidecar.Format)
	}
	return sidecar, true, nil
}

// VerifyInstalledSignature checks an installed package signature sidecar with
// the supplied trusted keys. A missing sidecar is accepted for local/dev
// packages; a present but invalid sidecar is always rejected.
func VerifyInstalledSignatureWithKeys(dir, id, version string, keys map[string]ed25519.PublicKey) error {
	sidecar, found, err := ReadInstalledSignature(dir)
	if err != nil || !found {
		return err
	}
	if sidecar.ID != id || sidecar.Version != version {
		return fmt.Errorf("catalog: installed signature is for %s@%s, package declares %s@%s", sidecar.ID, sidecar.Version, id, version)
	}
	entry := RegistryEntry{ID: sidecar.ID, Version: sidecar.Version, SHA256: sidecar.SHA256, Signature: sidecar.Signature, KeyID: sidecar.KeyID}
	return VerifySignatureWithKeys(entry, keys)
}

// VerifyInstalledSignature checks an installed package with official keys.
func VerifyInstalledSignature(dir, id, version string) error {
	return VerifyInstalledSignatureWithKeys(dir, id, version, officialPublicKeys)
}

// VerifyInstalledArtifactFile verifies an installed file against the exact
// signed archive. The sidecar authenticates the archive digest; comparing the
// extracted file prevents a replaced plugin.so from passing on manifest ID
// and version alone. Unsigned local packages remain accepted when they have
// neither sidecar nor retained official archive.
func VerifyInstalledArtifactFile(dir, installedPath, relativePath string) error {
	return VerifyInstalledArtifactFileWithKeys(dir, installedPath, relativePath, officialPublicKeys)
}

func VerifyInstalledArtifactFileWithKeys(dir, installedPath, relativePath string, keys map[string]ed25519.PublicKey) error {
	sidecar, found, err := ReadInstalledSignature(dir)
	if err != nil {
		return err
	}
	archivePath := filepath.Join(dir, InstalledArtifactFile)
	if !found {
		if _, archiveErr := os.Stat(archivePath); archiveErr == nil {
			return fmt.Errorf("catalog: signed package archive exists but its signature sidecar is missing")
		} else if !os.IsNotExist(archiveErr) {
			return archiveErr
		}
		return nil
	}
	entry := RegistryEntry{ID: sidecar.ID, Version: sidecar.Version, SHA256: sidecar.SHA256, Signature: sidecar.Signature, KeyID: sidecar.KeyID}
	if err := VerifySignatureWithKeys(entry, keys); err != nil {
		return err
	}
	info, err := os.Stat(archivePath)
	if err != nil {
		if os.IsNotExist(err) && sidecar.Format == SignatureFormat {
			// Existing installs predate retained archives. Keep them loadable;
			// catalog reinstalls use v2 and receive file-level verification.
			return nil
		}
		return fmt.Errorf("catalog: inspect retained signed archive: %w", err)
	}
	if info.Size() < 0 || info.Size() > maxInstalledArtifactSize {
		return fmt.Errorf("catalog: retained package archive exceeds size limit")
	}
	archive, err := os.ReadFile(archivePath)
	if err != nil {
		return fmt.Errorf("catalog: read retained signed archive: %w", err)
	}
	archiveHash := fmt.Sprintf("%x", sha256.Sum256(archive))
	if !strings.EqualFold(archiveHash, sidecar.SHA256) {
		return fmt.Errorf("catalog: retained package archive hash does not match its signature")
	}
	cleanPath := filepath.ToSlash(filepath.Clean(relativePath))
	if cleanPath == "." || strings.HasPrefix(cleanPath, "../") || filepath.IsAbs(relativePath) {
		return fmt.Errorf("catalog: invalid signed package path %q", relativePath)
	}
	zipReader, err := zip.NewReader(bytes.NewReader(archive), int64(len(archive)))
	if err != nil {
		return fmt.Errorf("catalog: open retained package archive: %w", err)
	}
	var signedFile []byte
	for _, file := range zipReader.File {
		if filepath.ToSlash(filepath.Clean(file.Name)) != cleanPath || file.FileInfo().IsDir() {
			continue
		}
		if file.UncompressedSize64 > 128<<20 {
			return fmt.Errorf("catalog: signed file %s exceeds size limit", cleanPath)
		}
		r, err := file.Open()
		if err != nil {
			return err
		}
		signedFile, err = io.ReadAll(io.LimitReader(r, (128<<20)+1))
		_ = r.Close()
		if err != nil {
			return err
		}
		if len(signedFile) > 128<<20 {
			return fmt.Errorf("catalog: signed file %s exceeds size limit", cleanPath)
		}
		break
	}
	if signedFile == nil {
		return fmt.Errorf("catalog: signed package does not contain %s", cleanPath)
	}
	installed, err := os.ReadFile(installedPath)
	if err != nil {
		return fmt.Errorf("catalog: read installed file: %w", err)
	}
	if sha256.Sum256(installed) != sha256.Sum256(signedFile) {
		return fmt.Errorf("catalog: installed file %s differs from the signed package", cleanPath)
	}
	return nil
}
