package web

import (
	"image"
	"image/color"
	"image/png"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"testing"
)

func TestHandleFSPreview(t *testing.T) {
	rootDir := t.TempDir()
	outsideDir := t.TempDir()

	// Create a valid PNG inside rootDir.
	imgPath := filepath.Join(rootDir, "photo.png")
	img := image.NewRGBA(image.Rect(0, 0, 10, 10))
	img.Set(0, 0, color.RGBA{R: 255, A: 255})
	f, err := os.Create(imgPath)
	if err != nil {
		t.Fatal(err)
	}
	if err := png.Encode(f, img); err != nil {
		t.Fatal(err)
	}
	_ = f.Close()

	// Create a non-media text file inside rootDir.
	txtPath := filepath.Join(rootDir, "notes.txt")
	if err := os.WriteFile(txtPath, []byte("hello"), 0644); err != nil {
		t.Fatal(err)
	}

	// Create an image outside BrowseRoots.
	outsideImg := filepath.Join(outsideDir, "secret.png")
	if err := os.WriteFile(outsideImg, []byte("fake"), 0644); err != nil {
		t.Fatal(err)
	}

	srv, err := NewServer(ServerConfig{
		Version:     "test",
		DataDir:     t.TempDir(),
		BrowseRoots: []RootInfo{{Name: "photos", Path: rootDir}},
	})
	if err != nil {
		t.Fatal(err)
	}

	t.Run("valid image", func(t *testing.T) {
		req := httptest.NewRequest(http.MethodGet, "/api/fs/preview?thumb=1&path="+url.QueryEscape(imgPath), nil)
		rec := httptest.NewRecorder()
		srv.Handler().ServeHTTP(rec, req)
		if rec.Code != http.StatusOK {
			t.Fatalf("expected 200, got %d: %s", rec.Code, rec.Body.String())
		}
	})

	t.Run("outside browse roots", func(t *testing.T) {
		req := httptest.NewRequest(http.MethodGet, "/api/fs/preview?path="+url.QueryEscape(outsideImg), nil)
		rec := httptest.NewRecorder()
		srv.Handler().ServeHTTP(rec, req)
		if rec.Code != http.StatusForbidden {
			t.Fatalf("expected 403, got %d", rec.Code)
		}
	})

	t.Run("non-media file", func(t *testing.T) {
		req := httptest.NewRequest(http.MethodGet, "/api/fs/preview?path="+url.QueryEscape(txtPath), nil)
		rec := httptest.NewRecorder()
		srv.Handler().ServeHTTP(rec, req)
		if rec.Code != http.StatusBadRequest {
			t.Fatalf("expected 400, got %d", rec.Code)
		}
	})
}
