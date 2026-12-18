package artwork

import (
	"bytes"
	"context"
	"crypto/sha256"
	"fmt"
	"image"
	"image/jpeg"
	"image/png"
	"io"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"time"

	"golang.org/x/image/draw"
)

const optimizedArtworkPrefix = "/artwork/optimized/"

// ArtworkFit is the single axis used to scale an image while preserving its
// aspect ratio.
type ArtworkFit string

const (
	ArtworkFitWidth  ArtworkFit = "width"
	ArtworkFitHeight ArtworkFit = "height"
)

// OptimizedArtwork returns the direct image URL handled by the Core's cache
// endpoint. Loading that URL generates the cached image on the first request.
func (m *Manager) OptimizedArtwork(originalPath string, pixels int, fit ArtworkFit) (string, error) {
	if m.Dir == "" || pixels < 1 || pixels > 8192 ||
		(fit != ArtworkFitWidth && fit != ArtworkFitHeight) || !validArtworkSource(originalPath) {
		return "", fmt.Errorf("invalid optimized artwork request")
	}
	return optimizedArtworkPrefix + string(fit) + "/" + strconv.Itoa(pixels) + "?src=" + url.QueryEscape(originalPath), nil
}

var thumbnailSlots = make(chan struct{}, 3)
var thumbnailLocks [32]sync.Mutex

func artworkCDN(u *url.URL) bool {
	if u.Scheme != "https" || u.User != nil || u.Port() != "" {
		return false
	}
	host := strings.ToLower(u.Hostname())
	switch host {
	case "steamcdn-a.akamaihd.net", "cdn.cloudflare.steamstatic.com", "images.igdb.com", "images.gog.com", "encrypted-tbn0.gstatic.com", "encrypted-tbn1.gstatic.com":
		return true
	}
	for _, domain := range []string{"steamstatic.com", "steamgriddb.com", "gog-statics.com", "epicgames.com", "unrealengine.com"} {
		if strings.HasSuffix(host, "."+domain) {
			return true
		}
	}
	return false
}

var thumbnailClient = &http.Client{
	Timeout: 8 * time.Second,
	CheckRedirect: func(req *http.Request, via []*http.Request) error {
		if len(via) >= 3 || !artworkCDN(req.URL) {
			return http.ErrUseLastResponse
		}
		return nil
	},
}

// serveOptimizedArtwork implements the public OptimizedArtwork image endpoint.
// The browser supplies the original path, a maximum pixel count, and the axis
// that should be fitted. The returned response is cached on disk.
func (m *Manager) serveOptimizedArtwork(w http.ResponseWriter, r *http.Request, fit ArtworkFit, pixels int) {
	source := r.URL.Query().Get("src")
	if r.Method != http.MethodGet || m.Dir == "" || pixels < 1 || pixels > 8192 ||
		(fit != ArtworkFitWidth && fit != ArtworkFitHeight) || !validArtworkSource(source) {
		http.NotFound(w, r)
		return
	}
	version := "v1"
	hash := sha256.Sum256([]byte(version + "\x00" + string(fit) + "\x00" + strconv.Itoa(pixels) + "\x00" + source))
	target := filepath.Join(m.Dir, "thumbnails", fmt.Sprintf("%x", hash))
	serve := func() {
		w.Header().Set("Cache-Control", "private, max-age=86400")
		w.Header().Set("X-Content-Type-Options", "nosniff")
		http.ServeFile(w, r, target)
	}
	if info, err := os.Stat(target); err == nil && info.Mode().IsRegular() {
		serve()
		return
	}
	lock := &thumbnailLocks[int(hash[0])%len(thumbnailLocks)]
	lock.Lock()
	defer lock.Unlock()
	if info, err := os.Stat(target); err == nil && info.Mode().IsRegular() {
		serve()
		return
	}
	select {
	case thumbnailSlots <- struct{}{}:
		defer func() { <-thumbnailSlots }()
	case <-r.Context().Done():
		return
	}
	data, err := m.readThumbnailSource(r.Context(), source, strings.TrimPrefix(source, artworkPrefix), strings.HasPrefix(source, artworkPrefix))
	if err == nil {
		err = writeOptimizedArtwork(target, data, pixels, fit)
	}
	if err != nil {
		http.NotFound(w, r)
		return
	}
	serve()
}

func validArtworkSource(source string) bool {
	if local, ok := strings.CutPrefix(source, artworkPrefix); ok {
		return artworkFilename.MatchString(local)
	}
	u, err := url.Parse(source)
	return err == nil && artworkCDN(u)
}

func writeOptimizedArtwork(target string, data []byte, pixels int, fit ArtworkFit) error {
	config, _, err := image.DecodeConfig(bytes.NewReader(data))
	if err != nil || config.Width <= 0 || config.Height <= 0 || config.Width > 8192 ||
		config.Height > 8192 || int64(config.Width)*int64(config.Height) > maxArtworkPixels {
		return fmt.Errorf("invalid image dimensions")
	}
	original, _, err := image.Decode(bytes.NewReader(data))
	if err != nil {
		return err
	}
	bounds := original.Bounds()
	visible := visibleLogoBounds(original) // only fully transparent borders are removed
	width, height := visible.Dx(), visible.Dy()
	if width <= 0 || height <= 0 {
		return fmt.Errorf("image has no visible pixels")
	}
	axis := width
	if fit == ArtworkFitHeight {
		axis = height
	}
	scale := 1.0
	if axis > pixels {
		scale = float64(pixels) / float64(axis)
	}
	if visible == bounds && scale == 1 {
		return writeArtworkCacheFile(target, data)
	}
	outWidth := max(1, int(float64(width)*scale))
	outHeight := max(1, int(float64(height)*scale))
	resized := image.NewNRGBA(image.Rect(0, 0, outWidth, outHeight))
	draw.CatmullRom.Scale(resized, resized.Bounds(), original, visible, draw.Src, nil)
	return writeArtworkImage(target, resized)
}

func writeArtworkCacheFile(target string, data []byte) error {
	if err := os.MkdirAll(filepath.Dir(target), 0o700); err != nil {
		return err
	}
	output, err := os.CreateTemp(filepath.Dir(target), ".optimized-")
	if err != nil {
		return err
	}
	defer os.Remove(output.Name())
	if _, err := output.Write(data); err != nil {
		_ = output.Close()
		return err
	}
	if err := output.Close(); err != nil {
		return err
	}
	return os.Rename(output.Name(), target)
}

func writeArtworkImage(target string, source image.Image) error {
	if err := os.MkdirAll(filepath.Dir(target), 0o700); err != nil {
		return err
	}
	output, err := os.CreateTemp(filepath.Dir(target), ".optimized-")
	if err != nil {
		return err
	}
	defer os.Remove(output.Name())
	if opaque, ok := source.(interface{ Opaque() bool }); ok && opaque.Opaque() {
		err = jpeg.Encode(output, source, &jpeg.Options{Quality: 90})
	} else {
		err = png.Encode(output, source)
	}
	closeErr := output.Close()
	if err != nil {
		return err
	}
	if closeErr != nil {
		return closeErr
	}
	return os.Rename(output.Name(), target)
}

func (m *Manager) readThumbnailSource(ctx context.Context, source, local string, isLocal bool) ([]byte, error) {
	var reader io.ReadCloser
	if isLocal {
		file, err := os.Open(filepath.Join(m.Dir, local))
		if err != nil {
			return nil, err
		}
		reader = file
	} else {
		req, err := http.NewRequestWithContext(ctx, http.MethodGet, source, nil)
		if err != nil {
			return nil, err
		}
		req.Header.Set("Accept", "image/*")
		response, err := thumbnailClient.Do(req)
		if err != nil {
			return nil, err
		}
		if response.StatusCode != http.StatusOK {
			response.Body.Close()
			return nil, fmt.Errorf("image unavailable")
		}
		reader = response.Body
	}
	defer reader.Close()
	const maxBytes = 12 << 20
	data, err := io.ReadAll(io.LimitReader(reader, maxBytes+1))
	if len(data) > maxBytes {
		return nil, fmt.Errorf("image exceeds the limit")
	}
	return data, err
}

func visibleLogoBounds(logo image.Image) image.Rectangle {
	bounds := logo.Bounds()
	if opaque, ok := logo.(interface{ Opaque() bool }); ok && opaque.Opaque() {
		return bounds
	}
	visible := image.Rectangle{Min: bounds.Max, Max: bounds.Min}
	for y := bounds.Min.Y; y < bounds.Max.Y; y++ {
		for x := bounds.Min.X; x < bounds.Max.X; x++ {
			_, _, _, alpha := logo.At(x, y).RGBA()
			if alpha != 0 {
				visible.Min.X = min(visible.Min.X, x)
				visible.Min.Y = min(visible.Min.Y, y)
				visible.Max.X = max(visible.Max.X, x+1)
				visible.Max.Y = max(visible.Max.Y, y+1)
			}
		}
	}
	if visible.Empty() {
		return bounds
	}
	return visible
}
