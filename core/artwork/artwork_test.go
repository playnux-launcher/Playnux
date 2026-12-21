package artwork

import (
	"bytes"
	"context"
	"encoding/base64"
	"errors"
	"image"
	"image/color"
	"image/draw"
	"image/jpeg"
	"image/png"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	pluginapi "github.com/playnux/core/plugins/api"
)

func TestArtworkCacheServesOnlyValidatedImagePaths(t *testing.T) {
	core := &Manager{Dir: t.TempDir()}
	var data bytes.Buffer
	if err := png.Encode(&data, image.NewRGBA(image.Rect(0, 0, 2, 2))); err != nil {
		t.Fatal(err)
	}
	path, err := core.StoreArtwork(data.Bytes(), "manual")
	if err != nil {
		t.Fatal(err)
	}
	handler := core.ServeArtwork(http.NotFoundHandler())
	response := httptest.NewRecorder()
	handler.ServeHTTP(response, httptest.NewRequest(http.MethodGet, path, nil))
	if response.Code != http.StatusOK || !bytes.Equal(response.Body.Bytes(), data.Bytes()) {
		t.Fatalf("image response: %d", response.Code)
	}

	response = httptest.NewRecorder()
	handler.ServeHTTP(response, httptest.NewRequest(http.MethodGet, "/artwork/../playnux.db", nil))
	if response.Code != http.StatusNotFound {
		t.Fatalf("unexpected path response: %d", response.Code)
	}
}

func TestArtworkCacheServesWebP(t *testing.T) {
	manager := &Manager{Dir: t.TempDir()}
	data, err := base64.StdEncoding.DecodeString("UklGRjwAAABXRUJQVlA4IDAAAADQAQCdASoCAAIAAgA0JaACdLoB+AADsAD+8Oj3/yC5YXXI1/8gP+QH/ID/+PIAAAA=")
	if err != nil {
		t.Fatal(err)
	}
	path, err := manager.StoreArtwork(data, "manual")
	if err != nil {
		t.Fatal(err)
	}
	response := httptest.NewRecorder()
	manager.ServeArtwork(http.NotFoundHandler()).ServeHTTP(response, httptest.NewRequest(http.MethodGet, path, nil))
	if response.Code != http.StatusOK || response.Header().Get("Content-Type") != "image/webp" || !bytes.Equal(response.Body.Bytes(), data) {
		t.Fatalf("WebP image response: %d %s", response.Code, response.Header().Get("Content-Type"))
	}
}

func TestOptimizedArtworkTrimsTransparentBordersAndFitsWidth(t *testing.T) {
	manager := &Manager{Dir: t.TempDir()}
	original := image.NewNRGBA(image.Rect(0, 0, 400, 300))
	content := image.Rect(50, 100, 350, 200)
	draw.Draw(original, content, image.NewUniform(color.White), image.Point{}, draw.Src)
	var encoded bytes.Buffer
	if err := png.Encode(&encoded, original); err != nil {
		t.Fatal(err)
	}
	source, err := manager.StoreArtwork(encoded.Bytes(), "manual")
	if err != nil {
		t.Fatal(err)
	}
	optimized, err := manager.OptimizedArtwork(source, 150, ArtworkFitWidth)
	if err != nil {
		t.Fatal(err)
	}
	response := httptest.NewRecorder()
	manager.ServeArtwork(http.NotFoundHandler()).ServeHTTP(response, httptest.NewRequest(http.MethodGet, optimized, nil))
	config, _, decodeErr := image.DecodeConfig(response.Body)
	if response.Code != http.StatusOK || decodeErr != nil || config.Width != 150 || config.Height != 50 {
		t.Fatalf("optimized image: status=%d dimensions=%dx%d err=%v", response.Code, config.Width, config.Height, decodeErr)
	}
}

func TestOptimizedArtworkPreservesOpaqueBordersAndFitsHeight(t *testing.T) {
	manager := &Manager{Dir: t.TempDir()}
	original := image.NewRGBA(image.Rect(0, 0, 200, 100))
	draw.Draw(original, original.Bounds(), image.NewUniform(color.White), image.Point{}, draw.Src)
	var encoded bytes.Buffer
	if err := png.Encode(&encoded, original); err != nil {
		t.Fatal(err)
	}
	source, err := manager.StoreArtwork(encoded.Bytes(), "manual")
	if err != nil {
		t.Fatal(err)
	}
	optimized, err := manager.OptimizedArtwork(source, 50, ArtworkFitHeight)
	if err != nil {
		t.Fatal(err)
	}
	response := httptest.NewRecorder()
	manager.ServeArtwork(http.NotFoundHandler()).ServeHTTP(response, httptest.NewRequest(http.MethodGet, optimized, nil))
	config, _, decodeErr := image.DecodeConfig(response.Body)
	if response.Code != http.StatusOK || decodeErr != nil || config.Width != 100 || config.Height != 50 {
		t.Fatalf("optimized image: status=%d dimensions=%dx%d err=%v", response.Code, config.Width, config.Height, decodeErr)
	}
}

func TestOptimizedArtworkCacheReusedAcrossManagers(t *testing.T) {
	dir := t.TempDir()
	name := "manual-" + strings.Repeat("a", 64) + ".png"
	source := "/artwork/" + name
	original := image.NewNRGBA(image.Rect(0, 0, 100, 60))
	draw.Draw(original, original.Bounds(), image.NewUniform(color.RGBA{R: 220, A: 255}), image.Point{}, draw.Src)
	var firstPNG bytes.Buffer
	if err := png.Encode(&firstPNG, original); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, name), firstPNG.Bytes(), 0o600); err != nil {
		t.Fatal(err)
	}

	firstManager := &Manager{Dir: dir}
	firstURL, err := firstManager.OptimizedArtwork(source, 50, ArtworkFitWidth)
	if err != nil {
		t.Fatal(err)
	}
	firstResponse := httptest.NewRecorder()
	firstManager.ServeArtwork(http.NotFoundHandler()).ServeHTTP(firstResponse, httptest.NewRequest(http.MethodGet, firstURL, nil))
	if firstResponse.Code != http.StatusOK {
		t.Fatalf("first optimized response status = %d", firstResponse.Code)
	}
	want := append([]byte(nil), firstResponse.Body.Bytes()...)

	// A second caller with its own Manager but the same artwork store should
	// reuse the existing optimization instead of processing the source again.
	changed := image.NewNRGBA(image.Rect(0, 0, 100, 60))
	draw.Draw(changed, changed.Bounds(), image.NewUniform(color.RGBA{B: 220, A: 255}), image.Point{}, draw.Src)
	var changedPNG bytes.Buffer
	if err := png.Encode(&changedPNG, changed); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, name), changedPNG.Bytes(), 0o600); err != nil {
		t.Fatal(err)
	}

	secondManager := &Manager{Dir: dir}
	secondURL, err := secondManager.OptimizedArtwork(source, 50, ArtworkFitWidth)
	if err != nil {
		t.Fatal(err)
	}
	if secondURL != firstURL {
		t.Fatalf("same source, fit, and size produced different URLs: %q != %q", secondURL, firstURL)
	}
	secondResponse := httptest.NewRecorder()
	secondManager.ServeArtwork(http.NotFoundHandler()).ServeHTTP(secondResponse, httptest.NewRequest(http.MethodGet, secondURL, nil))
	if secondResponse.Code != http.StatusOK || !bytes.Equal(secondResponse.Body.Bytes(), want) {
		t.Fatalf("second caller did not reuse disk cache: status=%d", secondResponse.Code)
	}
	entries, err := os.ReadDir(filepath.Join(dir, "thumbnails"))
	if err != nil {
		t.Fatal(err)
	}
	if len(entries) != 1 {
		t.Fatalf("expected one shared optimized file, found %d", len(entries))
	}
}

func TestOptimizedArtworkRejectsUntrustedSourcesAndFitTypes(t *testing.T) {
	manager := &Manager{Dir: t.TempDir()}
	if _, err := manager.OptimizedArtwork("http://127.0.0.1/private.png", 300, ArtworkFitWidth); err == nil {
		t.Fatal("accepted a private artwork source")
	}
	if _, err := manager.OptimizedArtwork("/artwork/manual-"+strings.Repeat("a", 64)+".png", 300, ArtworkFit("contain")); err == nil {
		t.Fatal("accepted an unsupported fit type")
	}
}

func TestBigPictureBannerPreservesOriginalJPEG(t *testing.T) {
	manager := &Manager{Dir: t.TempDir()}
	var original bytes.Buffer
	if err := jpeg.Encode(&original, image.NewRGBA(image.Rect(0, 2560, 2560, 3840)), &jpeg.Options{Quality: 96}); err != nil {
		t.Fatal(err)
	}
	source, err := manager.StoreArtwork(original.Bytes(), "manual")
	if err != nil {
		t.Fatal(err)
	}
	optimized, err := manager.OptimizedArtwork(source, 2560, ArtworkFitWidth)
	if err != nil {
		t.Fatal(err)
	}
	handler := manager.ServeArtwork(http.NotFoundHandler())
	response := httptest.NewRecorder()
	handler.ServeHTTP(response, httptest.NewRequest(http.MethodGet, optimized, nil))
	if response.Code != http.StatusOK || !bytes.Equal(response.Body.Bytes(), original.Bytes()) {
		t.Fatalf("banner original do Big Picture: status %d", response.Code)
	}
}

func TestOptimizedArtworkAllowsGoogleImageThumbnails(t *testing.T) {
	if !validArtworkSource("https://encrypted-tbn0.gstatic.com/images?q=tbn:example") {
		t.Fatal("Google image thumbnail should be accepted for the picker preview")
	}
}

type roundTripFunc func(*http.Request) (*http.Response, error)

func (f roundTripFunc) RoundTrip(req *http.Request) (*http.Response, error) { return f(req) }

func TestDownloadArtworkHTTPStoresOriginalAndCachesDifferentSizes(t *testing.T) {
	manager := &Manager{Dir: t.TempDir()}
	original := image.NewRGBA(image.Rect(0, 0, 400, 200))
	draw.Draw(original, original.Bounds(), image.NewUniform(color.White), image.Point{}, draw.Src)
	var encoded bytes.Buffer
	if err := png.Encode(&encoded, original); err != nil {
		t.Fatal(err)
	}
	previous := webImageClient
	webImageClient = &http.Client{Transport: roundTripFunc(func(req *http.Request) (*http.Response, error) {
		if req.URL.String() != "https://example.com/cover.png" {
			return nil, os.ErrNotExist
		}
		return &http.Response{
			StatusCode: http.StatusOK,
			Header:     http.Header{"Content-Type": []string{"image/png"}},
			Body:       io.NopCloser(bytes.NewReader(encoded.Bytes())),
			Request:    req,
		}, nil
	})}
	defer func() { webImageClient = previous }()

	path, err := manager.DownloadArtwork(context.Background(), "https://example.com/cover.png")
	if err != nil {
		t.Fatalf("DownloadArtwork HTTP: %v", err)
	}
	if !strings.HasPrefix(path, "/artwork/provider-") {
		t.Fatalf("stored path = %q", path)
	}
	handler := manager.ServeArtwork(http.NotFoundHandler())
	for _, tc := range []struct {
		pixels int
		fit    ArtworkFit
		width  int
		height int
	}{
		{100, ArtworkFitWidth, 100, 50},
		{80, ArtworkFitHeight, 160, 80},
	} {
		optimized, err := manager.OptimizedArtwork(path, tc.pixels, tc.fit)
		if err != nil {
			t.Fatal(err)
		}
		response := httptest.NewRecorder()
		handler.ServeHTTP(response, httptest.NewRequest(http.MethodGet, optimized, nil))
		firstBody := append([]byte(nil), response.Body.Bytes()...)
		config, _, decodeErr := image.DecodeConfig(bytes.NewReader(firstBody))
		if response.Code != http.StatusOK || decodeErr != nil || config.Width != tc.width || config.Height != tc.height {
			t.Fatalf("optimized %s/%d: status=%d dimensions=%dx%d err=%v", tc.fit, tc.pixels, response.Code, config.Width, config.Height, decodeErr)
		}
		// A second request for the same size reuses the cached file.
		again := httptest.NewRecorder()
		handler.ServeHTTP(again, httptest.NewRequest(http.MethodGet, optimized, nil))
		if again.Code != http.StatusOK || !bytes.Equal(again.Body.Bytes(), firstBody) {
			t.Fatalf("cache reused response mismatch for %s/%d", tc.fit, tc.pixels)
		}
	}
	entries, err := os.ReadDir(filepath.Join(manager.Dir, "thumbnails"))
	if err != nil {
		t.Fatal(err)
	}
	if len(entries) != 2 {
		t.Fatalf("expected two cached sizes, found %d", len(entries))
	}
	if _, err := manager.DownloadArtwork(context.Background(), "http://127.0.0.1/private.png"); err == nil {
		t.Fatal("accepted an invalid artwork URL")
	}
}

func TestDownloadArtworkRejectsUnreadableAndOversizedCandidates(t *testing.T) {
	manager := &Manager{Dir: t.TempDir()}
	previous := webImageClient
	defer func() { webImageClient = previous }()

	for _, test := range []struct {
		name string
		body []byte
		want string
	}{
		{name: "unreadable response", body: []byte("not an image"), want: "use a PNG, JPG, GIF, or WebP"},
		{name: "over 3 MB", body: bytes.Repeat([]byte{'x'}, (3<<20)+1), want: "larger than 3 MB"},
	} {
		t.Run(test.name, func(t *testing.T) {
			webImageClient = &http.Client{Transport: roundTripFunc(func(req *http.Request) (*http.Response, error) {
				return &http.Response{StatusCode: http.StatusOK, Body: io.NopCloser(bytes.NewReader(test.body)), Request: req}, nil
			})}
			_, err := manager.DownloadArtwork(context.Background(), "https://example.test/candidate")
			if !errors.Is(err, pluginapi.ErrArtworkRejected) || !strings.Contains(err.Error(), test.want) {
				t.Fatalf("DownloadArtwork error = %v", err)
			}
		})
	}
}
