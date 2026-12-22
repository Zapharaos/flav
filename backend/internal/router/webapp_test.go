package router

import (
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestServeWebApp(t *testing.T) {
	dir := t.TempDir()
	index := filepath.Join(dir, "index.html")
	for name, content := range map[string]string{"index.html": "index", "main-ABCD1234.js": "js", "assets/en.json": "{}"} {
		p := filepath.Join(dir, name)
		if err := os.MkdirAll(filepath.Dir(p), 0o750); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(content), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	h := serveWebApp(dir)
	get := func(path string, headers http.Header) *httptest.ResponseRecorder {
		r := httptest.NewRequest(http.MethodGet, path, nil)
		r.Header = headers
		w := httptest.NewRecorder()
		h(w, r)
		return w
	}

	const cached, revalidated = "public, max-age=31536000, immutable", "no-cache"
	for _, tc := range []struct {
		path   string
		status int
		body   string
		cache  string
	}{
		{"/", 200, "index", revalidated},
		{"/index.html", 200, "index", revalidated},
		{"/recipes/42", 200, "index", revalidated},
		{"/assets", 200, "index", revalidated}, // never a directory listing
		{"/assets/en.json", 200, "{}", revalidated},
		{"/main-ABCD1234.js", 200, "js", cached},
		{"/main-ZZZZ9999.js", 404, "", ""}, // not index.html, and not cached
		{"/api/unknown", 404, "", ""},
		{"/../webapp.go", 200, "index", revalidated},
	} {
		w := get(tc.path, http.Header{})
		if w.Code != tc.status || (tc.status == 200 && w.Body.String() != tc.body) || w.Header().Get("Cache-Control") != tc.cache {
			t.Errorf("%s: got %d %q %q", tc.path, w.Code, w.Body.String(), w.Header().Get("Cache-Control"))
		}
	}

	// A rollback brings back an older index.html: the browser must not keep the newer one.
	first := get("/", http.Header{}).Header()
	cond := http.Header{"If-None-Match": {first.Get("ETag")}, "If-Modified-Since": {first.Get("Last-Modified")}}
	if w := get("/", cond); w.Code != http.StatusNotModified {
		t.Errorf("unchanged index.html: got %d, want 304", w.Code)
	}
	old := time.Now().Add(-24 * time.Hour)
	if err := os.Chtimes(index, old, old); err != nil {
		t.Fatal(err)
	}
	if w := get("/", cond); w.Code != http.StatusOK {
		t.Errorf("index.html after a rollback: got %d, want 200", w.Code)
	}
}
