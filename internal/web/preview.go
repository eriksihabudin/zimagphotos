package web

import (
	"bytes"
	"image"
	"image/color"
	_ "image/gif"
	"image/jpeg"
	_ "image/png"
	"net/http"
	"os"
	"path/filepath"
	"strings"
)

const (
	previewThumbMaxDim      = 160
	previewResizeThreshold  = 128 * 1024 // 128 KB
	previewCacheControlHdr  = "private, max-age=300"
)

var thumbDecodableExt = map[string]bool{
	".jpg":  true,
	".jpeg": true,
	".png":  true,
	".gif":  true,
}

func (s *Server) isPreviewPathAllowed(abs string) bool {
	if IsPathAllowed(abs, s.cfg.BrowseRoots) {
		return true
	}
	snap := s.reporter.Snapshot()
	if snap.RunContext.TempDir != "" {
		return IsPathAllowed(abs, []RootInfo{{Name: "temp", Path: snap.RunContext.TempDir}})
	}
	return false
}

func (s *Server) handleFSPreview(w http.ResponseWriter, r *http.Request) {
	rawPath := strings.TrimSpace(r.URL.Query().Get("path"))
	if rawPath == "" {
		writeError(w, http.StatusBadRequest, "path is required")
		return
	}

	abs, err := filepath.Abs(filepath.Clean(rawPath))
	if err != nil {
		writeError(w, http.StatusBadRequest, "invalid path")
		return
	}
	if !s.isPreviewPathAllowed(abs) {
		writeError(w, http.StatusForbidden, "path is outside allowed browse roots")
		return
	}

	info, err := os.Stat(abs)
	if err != nil {
		writeError(w, http.StatusNotFound, "file not found")
		return
	}
	if info.IsDir() {
		writeError(w, http.StatusBadRequest, "cannot preview directory")
		return
	}

	ext := strings.ToLower(filepath.Ext(abs))
	if !mediaExtensions[ext] {
		writeError(w, http.StatusBadRequest, "unsupported media type")
		return
	}

	w.Header().Set("Cache-Control", previewCacheControlHdr)

	wantThumb := r.URL.Query().Get("thumb") == "1" || r.URL.Query().Get("thumb") == "true"
	if wantThumb && thumbDecodableExt[ext] && info.Size() > previewResizeThreshold {
		if thumbBytes, err := buildJPEGThumbnail(abs, previewThumbMaxDim); err == nil {
			w.Header().Set("Content-Type", "image/jpeg")
			_, _ = w.Write(thumbBytes)
			return
		}
	}

	http.ServeFile(w, r, abs)
}

func buildJPEGThumbnail(path string, maxDim int) ([]byte, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer func() { _ = f.Close() }()

	src, _, err := image.Decode(f)
	if err != nil {
		return nil, err
	}

	resized := scaleImageBilinear(src, maxDim)
	var buf bytes.Buffer
	if err := jpeg.Encode(&buf, resized, &jpeg.Options{Quality: 75}); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}

func scaleImageBilinear(src image.Image, maxDim int) image.Image {
	b := src.Bounds()
	srcW := b.Dx()
	srcH := b.Dy()
	if srcW <= 0 || srcH <= 0 || (srcW <= maxDim && srcH <= maxDim) {
		return src
	}

	var dstW, dstH int
	if srcW >= srcH {
		dstW = maxDim
		dstH = max(1, srcH*maxDim/srcW)
	} else {
		dstH = maxDim
		dstW = max(1, srcW*maxDim/srcH)
	}

	dst := image.NewRGBA(image.Rect(0, 0, dstW, dstH))
	for y := 0; y < dstH; y++ {
		sy := b.Min.Y + y*srcH/dstH
		for x := 0; x < dstW; x++ {
			sx := b.Min.X + x*srcW/dstW
			c := color.RGBAModel.Convert(src.At(sx, sy)).(color.RGBA)
			dst.SetRGBA(x, y, c)
		}
	}
	return dst
}
