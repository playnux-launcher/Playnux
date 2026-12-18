package catalog

import (
	"context"
	"crypto/ed25519"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"
)

// MaxArtifactSize limits the downloaded package. Plugins and themes are small;
// a larger file is refused before it occupies memory.
const MaxArtifactSize = 64 << 20

// Verify checks the exact SHA-256 of the artifact and the release signature
// over identity, version, and hash using the embedded official public keys.
func Verify(entry RegistryEntry, artifact []byte) error {
	return VerifyWithKeys(entry, artifact, OfficialPublicKeys())
}

// VerifyWithKeys is Verify with explicit trusted keys (tests/key rotation).
func VerifyWithKeys(entry RegistryEntry, artifact []byte, keys map[string]ed25519.PublicKey) error {
	sum := sha256.Sum256(artifact)
	if !strings.EqualFold(hex.EncodeToString(sum[:]), entry.SHA256) {
		return fmt.Errorf("catalog: the artifact for %s does not match the approved SHA-256", entry.ID)
	}
	return VerifySignatureWithKeys(entry, keys)
}

// Download fetches the artifact and refuses any content that differs from the
// hash or signature. The URL must stay on HTTPS; the Core does not follow HTTP.
func Download(ctx context.Context, client *http.Client, entry RegistryEntry) ([]byte, error) {
	return DownloadWithKeys(ctx, client, entry, OfficialPublicKeys())
}

// DownloadWithKeys is Download with explicit trusted signing keys.
func DownloadWithKeys(ctx context.Context, client *http.Client, entry RegistryEntry, keys map[string]ed25519.PublicKey) ([]byte, error) {
	if err := entry.Validate(); err != nil {
		return nil, err
	}
	data, err := downloadBytes(ctx, client, entry)
	if err != nil {
		return nil, err
	}
	if err := VerifyWithKeys(entry, data, keys); err != nil {
		return nil, err
	}
	return data, nil
}

// DownloadUnsigned fetches and SHA-256-verifies an unsigned local dev entry.
func DownloadUnsigned(ctx context.Context, client *http.Client, entry RegistryEntry) ([]byte, error) {
	if err := entry.ValidateUnsigned(); err != nil {
		return nil, err
	}
	data, err := downloadBytes(ctx, client, entry)
	if err != nil {
		return nil, err
	}
	sum := sha256.Sum256(data)
	if !strings.EqualFold(hex.EncodeToString(sum[:]), entry.SHA256) {
		return nil, fmt.Errorf("catalog: the artifact for %s does not match the approved SHA-256", entry.ID)
	}
	return data, nil
}

func downloadBytes(ctx context.Context, client *http.Client, entry RegistryEntry) ([]byte, error) {
	if client == nil {
		client = &http.Client{Timeout: 2 * time.Minute}
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, entry.DownloadURL, nil)
	if err != nil {
		return nil, err
	}
	resp, err := client.Do(req)
	if err != nil {
		return nil, fmt.Errorf("catalog: download %s: %w", entry.ID, err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("catalog: download of %s returned HTTP %d", entry.ID, resp.StatusCode)
	}
	if resp.ContentLength > MaxArtifactSize {
		return nil, fmt.Errorf("catalog: the artifact for %s exceeds %d bytes", entry.ID, MaxArtifactSize)
	}
	data, err := io.ReadAll(io.LimitReader(resp.Body, MaxArtifactSize+1))
	if err != nil {
		return nil, err
	}
	if len(data) > MaxArtifactSize {
		return nil, fmt.Errorf("catalog: the artifact for %s exceeds %d bytes", entry.ID, MaxArtifactSize)
	}
	return data, nil
}
