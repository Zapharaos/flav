package imagesearch

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"sort"
	"time"
)

// WikimediaImageHost is the fixed CDN host that serves Wikimedia image bytes. The
// downloader allowlists it to bound SSRF exposure.
const WikimediaImageHost = "upload.wikimedia.org"

// wikimediaUserAgent identifies the client. Wikimedia APIs reject requests without
// a descriptive User-Agent, so this must stay non-empty.
const wikimediaUserAgent = "flav-backend/1.0 (https://github.com/Zapharaos/flav-backend; recipe image lookup)"

// Wikimedia resolves images from Wikipedia articles (via the MediaWiki action API,
// generator=search + pageimages). Generic nouns like "tomato" or "whisk" map well
// to article lead images; the returned image bytes live on upload.wikimedia.org.
type Wikimedia struct {
	apiURL   string // MediaWiki action API endpoint (overridable in tests)
	thumb    int    // requested thumbnail width in pixels
	minMatch float64
	client   *http.Client
}

// DefaultMinMatch is the confidence threshold applied when none is configured.
const DefaultMinMatch = 0.6

// NewWikimedia builds a Wikimedia provider for the given language edition. A zero
// timeout defaults to 8s; a non-positive minMatch defaults to DefaultMinMatch.
func NewWikimedia(lang string, timeout time.Duration, minMatch float64) *Wikimedia {
	if lang == "" {
		lang = "en"
	}
	if timeout <= 0 {
		timeout = 8 * time.Second
	}
	if minMatch <= 0 {
		minMatch = DefaultMinMatch
	}
	return &Wikimedia{
		apiURL:   fmt.Sprintf("https://%s.wikipedia.org/w/api.php", lang),
		thumb:    800,
		minMatch: minMatch,
		client:   &http.Client{Timeout: timeout},
	}
}

// wmResponse is the subset of the MediaWiki query response we consume.
type wmResponse struct {
	Query struct {
		Pages map[string]struct {
			Index       int    `json:"index"`
			Title       string `json:"title"`
			FullURL     string `json:"fullurl"`
			Description string `json:"description"`
			Thumbnail   *struct {
				Source string `json:"source"`
			} `json:"thumbnail"`
			Original *struct {
				Source string `json:"source"`
			} `json:"original"`
			PageProps *struct {
				// Present (possibly empty string) when the page is a disambiguation.
				Disambiguation *string `json:"disambiguation"`
			} `json:"pageprops"`
		} `json:"pages"`
	} `json:"query"`
}

// Search queries the Wikipedia API for the article best matching query and returns
// its lead image (preferring a rasterized thumbnail so SVG originals still yield a
// usable JPEG/PNG). It scores every candidate by title/name similarity plus a
// domain bonus (from the Wikidata description and title qualifier), skips
// disambiguation pages, and returns found=false when the best score is below the
// configured threshold — so an ambiguous name yields no image rather than a wrong one.
func (w *Wikimedia) Search(ctx context.Context, query string, category Category) (Result, bool, error) {
	endpoint := w.apiURL
	q := url.Values{}
	q.Set("action", "query")
	q.Set("format", "json")
	q.Set("generator", "search")
	q.Set("gsrsearch", query)
	q.Set("gsrnamespace", "0") // articles only
	q.Set("gsrlimit", "5")
	q.Set("prop", "pageimages|info|description|pageprops")
	q.Set("inprop", "url")
	q.Set("ppprop", "disambiguation")
	q.Set("piprop", "thumbnail|original")
	q.Set("pithumbsize", fmt.Sprintf("%d", w.thumb))

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, endpoint+"?"+q.Encode(), nil)
	if err != nil {
		return Result{}, false, err
	}
	req.Header.Set("User-Agent", wikimediaUserAgent)
	req.Header.Set("Accept", "application/json")

	resp, err := w.client.Do(req)
	if err != nil {
		return Result{}, false, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return Result{}, false, fmt.Errorf("wikimedia: unexpected status %d", resp.StatusCode)
	}

	var parsed wmResponse
	if err := json.NewDecoder(resp.Body).Decode(&parsed); err != nil {
		return Result{}, false, err
	}

	type candidate struct {
		index                    int
		score                    float64
		title, fullURL, imageURL string
	}
	var candidates []candidate
	for _, p := range parsed.Query.Pages {
		// Skip disambiguation pages outright (never a specific ingredient/utensil).
		if p.PageProps != nil && p.PageProps.Disambiguation != nil {
			continue
		}
		img := ""
		if p.Thumbnail != nil {
			img = p.Thumbnail.Source
		} else if p.Original != nil {
			img = p.Original.Source
		}
		if img == "" {
			continue
		}
		candidates = append(candidates, candidate{
			index:    p.Index,
			score:    matchScore(query, category, p.Title, p.Description),
			title:    p.Title,
			fullURL:  p.FullURL,
			imageURL: img,
		})
	}
	if len(candidates) == 0 {
		return Result{}, false, nil
	}

	// Pick the highest score; break ties by the original search rank (index).
	sort.Slice(candidates, func(i, j int) bool {
		if candidates[i].score != candidates[j].score {
			return candidates[i].score > candidates[j].score
		}
		return candidates[i].index < candidates[j].index
	})

	best := candidates[0]
	if best.score < w.minMatch {
		return Result{}, false, nil
	}
	return Result{
		ImageURL:    best.imageURL,
		PageURL:     best.fullURL,
		Attribution: "Wikipedia / Wikimedia Commons — " + best.title,
		Score:       best.score,
	}, true, nil
}
