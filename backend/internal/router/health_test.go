package router

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/Zapharaos/flav/backend/internal/auth"
	"github.com/go-chi/chi/v5"
)

// A deployment waits for this answer: it must not succeed without the database.
func TestHealthWithoutDatabase(t *testing.T) {
	r := chi.NewRouter()
	r.Group((&Router{}).buildPublic(auth.NewAuth(auth.CheckHeader)))
	rec := httptest.NewRecorder()
	r.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/health", nil))
	if rec.Code != http.StatusServiceUnavailable {
		t.Errorf("got %d, want 503", rec.Code)
	}
}
