package artwork

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/base64"
	"fmt"
	"image"
	_ "image/gif"
	_ "image/jpeg"
	_ "image/png"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"

	pluginapi "github.com/playnux/core/plugins/api"

	_ "golang.org/x/image/webp"
)

const maxArtworkBytes = 3 << 20
const maxArtworkPixels = 24_000_000
const artworkPrefix = "/artwork/"

var artworkFilename = regexp.MustCompile(`^(manual|provider)-[a-f0-9]{64}\.(png|jpeg|gif|webp)$`)

// Manager validates, downloads, stores, and serves original and optimized
// images. Provider clients only supply URLs.
type Manager struct {
	Dir string
}

func (m *Manager) StoreArtwork(data []byte, origin string) (string, error) {
	config, format, err := image.DecodeConfig(bytes.NewReader(data))
	if err != nil || config.Width > 8192 || config.Height > 8192 || config.Width <= 0 || config.Height <= 0 ||
		int64(config.Width)*int64(config.Height) > maxArtworkPixels {
		return "", fmt.Errorf("%w: use a PNG, JPG, GIF, or WebP image up to 8192 pixels per side", pluginapi.ErrArtworkRejected)
	}
	if m.Dir == "" {
		return "data:image/" + format + ";base64," + base64.StdEncoding.EncodeToString(data), nil
	}
	if err := os.MkdirAll(m.Dir, 0o700); err != nil {
		return "", err
	}
	name := fmt.Sprintf("%s-%x.%s", origin, sha256.Sum256(data), format)
	target := filepath.Join(m.Dir, name)
	if _, err := os.Stat(target); err == nil {
		return artworkPrefix + name, nil
	}
	tmp, err := os.CreateTemp(m.Dir, ".image-*")
	if err != nil {
		return "", err
	}
	defer os.Remove(tmp.Name())
	_, writeErr := tmp.Write(data)
	closeErr := tmp.Close()
	if writeErr != nil {
		return "", writeErr
	}
	if closeErr != nil {
		return "", closeErr
	}
	if err := os.Rename(tmp.Name(), target); err != nil {
		return "", err
	}
	return artworkPrefix + name, nil
}

// ServeArtwork exposes validated image filenames from Playnux's private cache.
func (m *Manager) ServeArtwork(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if route, ok := strings.CutPrefix(r.URL.Path, optimizedArtworkPrefix); ok {
			parts := strings.Split(route, "/")
			if len(parts) != 2 {
				http.NotFound(w, r)
				return
			}
			pixels, err := strconv.Atoi(parts[1])
			if err != nil {
				http.NotFound(w, r)
				return
			}
			m.serveOptimizedArtwork(w, r, ArtworkFit(parts[0]), pixels)
			return
		}
		name, ok := strings.CutPrefix(r.URL.Path, artworkPrefix)
		if !ok {
			next.ServeHTTP(w, r)
			return
		}
		if m.Dir == "" || !artworkFilename.MatchString(name) {
			http.NotFound(w, r)
			return
		}
		w.Header().Set("X-Content-Type-Options", "nosniff")
		http.ServeFile(w, r, filepath.Join(m.Dir, name))
	})
}

// DownloadArtwork validates and stores an image from a public HTTP(S) URL or a
// base64 data URL into the Core's content-addressed artwork store and returns
// its local path. URL images use the provider origin; uploads use manual.
func (m *Manager) DownloadArtwork(ctx context.Context, source string) (string, error) {
	if strings.HasPrefix(source, "data:image/") {
		header, encoded, ok := strings.Cut(source, ",")
		if !ok || !strings.HasSuffix(header, ";base64") || len(encoded) > base64.StdEncoding.EncodedLen(maxArtworkBytes) {
			return "", fmt.Errorf("%w: invalid image or larger than 3 MB", pluginapi.ErrArtworkRejected)
		}
		data, err := base64.StdEncoding.DecodeString(encoded)
		if err != nil || len(data) > maxArtworkBytes {
			return "", fmt.Errorf("%w: invalid image or larger than 3 MB", pluginapi.ErrArtworkRejected)
		}
		return m.StoreArtwork(data, "manual")
	}
	return m.importArtwork(ctx, source, "provider")
}

func (m *Manager) importArtwork(ctx context.Context, source, origin string) (string, error) {
	if !publicImageURL(source) {
		return "", fmt.Errorf("invalid artwork URL")
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, source, nil)
	if err != nil {
		return "", err
	}
	req.Header.Set("Accept", "image/*")
	resp, err := webImageClient.Do(req)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return "", fmt.Errorf("artwork source returned status %d", resp.StatusCode)
	}
	data, err := io.ReadAll(io.LimitReader(resp.Body, maxArtworkBytes+1))
	if err != nil {
		return "", fmt.Errorf("%w: unreadable image response: %v", pluginapi.ErrArtworkRejected, err)
	}
	if len(data) > maxArtworkBytes {
		return "", fmt.Errorf("%w: image response is larger than 3 MB", pluginapi.ErrArtworkRejected)
	}
	return m.StoreArtwork(data, origin)
}
