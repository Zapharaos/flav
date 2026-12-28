package router

import (
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

// Anyone can send a body to the login: it must not fill the memory. Files go elsewhere.
func TestBodyLimit(t *testing.T) {
	for path, limited := range map[string]bool{
		"/api/v1/auth/token":                true,
		"/api/v1/user/recipes":              true,
		"/api/v1/user/recipes/id/images/id": true,
		"/api/v1/user/recipes/id/images":    false,
		"/api/v1/user/recipes/id/images/":   false,
		"/api/v1/user/me/avatar":            false,
		"/api/v1/mcp":                       false,
	} {
		var err error
		h := limitBody(http.HandlerFunc(func(_ http.ResponseWriter, r *http.Request) { _, err = io.ReadAll(r.Body) }))
		h.ServeHTTP(httptest.NewRecorder(), httptest.NewRequest(http.MethodPost, path, strings.NewReader(strings.Repeat("x", maxBodyBytes+1))))
		if (err != nil) != limited {
			t.Errorf("%s: err=%v, want limited=%v", path, err, limited)
		}
	}
}
