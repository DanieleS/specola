package server

import (
	"bytes"
	"errors"
	"image"
	"image/jpeg"
	_ "image/png" // decoded from uploads
	"io"
	"net/http"
	"strconv"

	"github.com/go-chi/chi/v5"
	"golang.org/x/image/draw"
	_ "golang.org/x/image/webp" // decoded from uploads
)

// Thumbnails (migration 0018): an owner or editor's viewer asks the page SDK
// to draw the page as it first renders, and uploads the picture here. The
// server never trusts what it gets: it decodes it, scales it to thumbWidth
// (cropping what is taller than thumbHeight from the bottom: the top of a
// page is what tells it apart), and stores a JPEG it encoded itself.

const (
	thumbWidth  = 640
	thumbHeight = 400
	// maxThumbUpload bounds what a viewer may upload: a PNG of a large window
	// at twice its size fits well within it.
	maxThumbUpload = 8 << 20
	// maxThumbPixels bounds the decoded picture, which a small file can
	// otherwise claim to be huge.
	maxThumbPixels = 4096 * 4096
)

var errBadThumb = errors.New("not an image Specola can read (PNG, JPEG or WebP, at most 4096×4096)")

// makeThumbnail turns an uploaded picture into the stored JPEG.
func makeThumbnail(r io.Reader) ([]byte, int, int, error) {
	data, err := io.ReadAll(r)
	if err != nil {
		return nil, 0, 0, err
	}
	cfg, _, err := image.DecodeConfig(bytes.NewReader(data))
	if err != nil || cfg.Width < 1 || cfg.Height < 1 || cfg.Width*cfg.Height > maxThumbPixels {
		return nil, 0, 0, errBadThumb
	}
	src, _, err := image.Decode(bytes.NewReader(data))
	if err != nil {
		return nil, 0, 0, errBadThumb
	}
	b := src.Bounds()
	w := min(thumbWidth, b.Dx())
	h := b.Dy() * w / b.Dx()
	full := image.NewRGBA(image.Rect(0, 0, w, max(h, 1)))
	// Transparent areas are white, as a page's background is by default.
	draw.Draw(full, full.Bounds(), image.White, image.Point{}, draw.Src)
	draw.CatmullRom.Scale(full, full.Bounds(), src, b, draw.Over, nil)
	out := full.SubImage(image.Rect(0, 0, w, min(max(h, 1), thumbHeight)))
	var buf bytes.Buffer
	if err := jpeg.Encode(&buf, out, &jpeg.Options{Quality: 80}); err != nil {
		return nil, 0, 0, err
	}
	ob := out.Bounds()
	return buf.Bytes(), ob.Dx(), ob.Dy(), nil
}

// handleSetThumbnail stores the thumbnail of a version (owners and editors).
func (s *Server) handleSetThumbnail(w http.ResponseWriter, r *http.Request) {
	v, err := strconv.Atoi(chi.URLParam(r, "v"))
	if err != nil || v < 1 {
		http.Error(w, "bad version", http.StatusBadRequest)
		return
	}
	img, width, height, err := makeThumbnail(http.MaxBytesReader(w, r.Body, maxThumbUpload))
	if err != nil {
		var tooBig *http.MaxBytesError
		switch {
		case errors.As(err, &tooBig):
			http.Error(w, "the picture is too large", http.StatusRequestEntityTooLarge)
		case errors.Is(err, errBadThumb):
			http.Error(w, err.Error(), http.StatusBadRequest)
		default:
			httpError(w, err)
		}
		return
	}
	hash, err := s.st.SetThumbnail(r.Context(), subOf(r.Context()), chi.URLParam(r, "id"), v, img, width, height)
	if err != nil {
		httpError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"thumb": hash})
}

// handleThumbnail serves the thumbnail the gallery shows for a page. Asked
// for by its hash (?h=, as the listings give it), the answer never changes,
// so it is cached for good; otherwise it is checked each time.
func (s *Server) handleThumbnail(w http.ResponseWriter, r *http.Request) {
	img, hash, err := s.st.Thumbnail(r.Context(), subOf(r.Context()), chi.URLParam(r, "id"))
	if err != nil {
		httpError(w, err)
		return
	}
	etag := `"` + hash + `"`
	h := w.Header()
	h.Set("ETag", etag)
	if r.URL.Query().Get("h") == hash {
		h.Set("Cache-Control", "private, max-age=31536000, immutable")
	} else {
		h.Set("Cache-Control", "private, no-cache")
	}
	if r.Header.Get("If-None-Match") == etag {
		w.WriteHeader(http.StatusNotModified)
		return
	}
	h.Set("Content-Type", "image/jpeg")
	h.Set("Content-Length", strconv.Itoa(len(img)))
	h.Set("X-Content-Type-Options", "nosniff")
	_, _ = w.Write(img)
}

// handleInheritedShares lists who sees an item through a folder above it
// (owners).
func (s *Server) handleInheritedShares(w http.ResponseWriter, r *http.Request) {
	shares, err := s.st.InheritedShares(r.Context(), subOf(r.Context()), itemKind(r), chi.URLParam(r, "id"))
	if err != nil {
		httpError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, shares)
}
