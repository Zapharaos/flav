package handlers

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
)

// The web app asks for the photos with an extension, other clients without.
func TestParseImageID(t *testing.T) {
	want := uuid.New()
	var got uuid.UUID
	var ok bool
	router := chi.NewRouter()
	router.Get("/images/{imageId}", func(w http.ResponseWriter, r *http.Request) { got, ok = parseImageID(w, r) })
	for name, valid := range map[string]bool{want.String(): true, want.String() + ".jpg": true, want.String() + ".exe": false, ".jpg": false} {
		got, ok = uuid.Nil, false
		rec := httptest.NewRecorder()
		router.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/images/"+name, nil))
		if ok != valid || (valid && got != want) || (!valid && rec.Code != http.StatusBadRequest) {
			t.Errorf("%s: id %s, ok %v, status %d", name, got, ok, rec.Code)
		}
	}
}
