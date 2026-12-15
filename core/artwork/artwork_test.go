package artwork

import (
	"bytes"
	"encoding/base64"
	"image"
	"image/color"
	"image/draw"
	"image/jpeg"
	"image/png"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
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
