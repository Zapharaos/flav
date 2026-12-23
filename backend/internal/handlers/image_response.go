package handlers

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"io"
	"net/http"
	"strconv"

	"github.com/Zapharaos/flav/backend/internal/handlers/render"
	"github.com/Zapharaos/flav/backend/internal/imagesvc"
)

// writeImage streams an image the caller was already allowed to read, reduced when
// ?size= asks for it. Storage keys are never reused, so the key makes the ETag; browsers
// must still revalidate, which runs the access checks again.
func writeImage(w http.ResponseWriter, r *http.Request, original io.Reader, key, fileName, mimeType string, length int64) {
	want, _ := strconv.Atoi(r.URL.Query().Get("size"))
	size := imagesvc.ThumbSize(want)

	sum := sha256.Sum256([]byte(key + "|" + strconv.Itoa(size)))
	etag := `"` + hex.EncodeToString(sum[:16]) + `"`
	w.Header().Set("ETag", etag)
	w.Header().Set("Cache-Control", "private, no-cache")
	if r.Header.Get("If-None-Match") == etag {
		w.WriteHeader(http.StatusNotModified)
		return
	}

	if size > 0 {
		if thumb, err := imagesvc.OpenThumbnail(key, size); err == nil {
			defer thumb.Close()
			head := make([]byte, 512)
			n, _ := io.ReadFull(thumb, head)
			render.StreamReader(w, r, io.MultiReader(bytes.NewReader(head[:n]), thumb), fileName, http.DetectContentType(head[:n]), -1)
			return
		}
	}
	render.StreamReader(w, r, original, fileName, mimeType, length)
}
