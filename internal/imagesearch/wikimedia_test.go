package imagesearch

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"
)

func serveJSON(t *testing.T, body string) (*Wikimedia, func()) {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("User-Agent") == "" {
			t.Error("User-Agent header must be set (Wikimedia rejects empty UA)")
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(body))
	}))
	wm := NewWikimedia("en", 5*time.Second, 0.6)
	wm.apiURL = srv.URL
	return wm, srv.Close
}

// The disambiguation page ranks first but must be skipped; the exact-title match
// wins even at a worse search rank, and its thumbnail is preferred.
const tomatoResponse = `{
  "query": {
    "pages": {
      "999": {
        "index": 1,
        "title": "Tomato (disambiguation)",
        "fullurl": "https://en.wikipedia.org/wiki/Tomato_(disambiguation)",
        "thumbnail": {"source": "https://upload.wikimedia.org/disambig.jpg"},
        "pageprops": {"disambiguation": ""}
      },
      "111": {
        "index": 2,
        "title": "Tomato",
        "description": "edible fruit / vegetable",
        "fullurl": "https://en.wikipedia.org/wiki/Tomato",
        "thumbnail": {"source": "https://upload.wikimedia.org/800px-Tomato.jpg"},
        "original": {"source": "https://upload.wikimedia.org/Tomato_full.jpg"}
      }
    }
  }
}`

func TestWikimediaSearchPicksExactAndSkipsDisambiguation(t *testing.T) {
	wm, closeFn := serveJSON(t, tomatoResponse)
	defer closeFn()

	res, found, err := wm.Search(context.Background(), "tomato", CategoryIngredient)
	if err != nil || !found {
		t.Fatalf("Search: found=%v err=%v", found, err)
	}
	if res.ImageURL != "https://upload.wikimedia.org/800px-Tomato.jpg" {
		t.Errorf("picked wrong image: %q", res.ImageURL)
	}
	if res.Score < 1.0 {
		t.Errorf("exact title match should score >= 1.0, got %v", res.Score)
	}
}

func TestWikimediaSearchNoMatch(t *testing.T) {
	wm, closeFn := serveJSON(t, `{"query":{"pages":{}}}`)
	defer closeFn()
	_, found, err := wm.Search(context.Background(), "zzzznope", CategoryIngredient)
	if err != nil || found {
		t.Fatalf("expected no match, got found=%v err=%v", found, err)
	}
}

// A weakly-related, wrong-domain top result must fall below the threshold → no image.
const weakResponse = `{
  "query": {
    "pages": {
      "1": {
        "index": 1,
        "title": "Something Unrelated Entirely",
        "description": "a 1998 rock album",
        "fullurl": "https://en.wikipedia.org/wiki/x",
        "thumbnail": {"source": "https://upload.wikimedia.org/x.jpg"}
      }
    }
  }
}`

func TestWikimediaSearchBelowThresholdYieldsNothing(t *testing.T) {
	wm, closeFn := serveJSON(t, weakResponse)
	defer closeFn()
	_, found, err := wm.Search(context.Background(), "saffron", CategoryIngredient)
	if err != nil {
		t.Fatalf("Search: %v", err)
	}
	if found {
		t.Error("a weak, wrong-domain match should be rejected (no image)")
	}
}
