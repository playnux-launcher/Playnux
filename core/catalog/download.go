package catalog

import (
	"context"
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

// Verify checks the exact SHA-256 of the artifact approved in the catalog.
func Verify(entry RegistryEntry, artifact []byte) error {
	sum := sha256.Sum256(artifact)
	if !strings.EqualFold(hex.EncodeToString(sum[:]), entry.SHA256) {
		return fmt.Errorf("catalog: the artifact for %s does not match the approved SHA-256", entry.ID)
	}
	return nil
}

// Download fetches the artifact and refuses any content that differs from the
// hash. The redirect URL must stay on HTTPS; the Core does not follow HTTP.
func Download(ctx context.Context, client *http.Client, entry RegistryEntry) ([]byte, error) {
	if err := entry.Validate(); err != nil {
		return nil, err
	}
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
	if err := Verify(entry, data); err != nil {
		return nil, err
	}
	return data, nil
}
