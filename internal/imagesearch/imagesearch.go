// Package imagesearch looks up an illustrative image for a free-text term (a shared
// ingredient or utensil name) from a web provider. It only resolves a candidate
// image URL and its attribution; downloading and storing the bytes is the caller's
// job (see imagesvc), which applies the SSRF/size/type guards.
package imagesearch

import (
	"context"
	"sync"
)

// Result is a candidate image found for a query.
type Result struct {
	// ImageURL is the direct URL of the image bytes (to be fetched by the caller).
	ImageURL string
	// PageURL is the human-facing source page (for attribution / provenance).
	PageURL string
	// Attribution is a short, human-readable credit line for the source.
	Attribution string
	// Score is the [0,1] confidence that the image matches the query.
	Score float64
}

// Provider resolves the best image match for a query.
type Provider interface {
	// Search returns the best image for query, biased toward category to resolve
	// ambiguous names. found is false (with a nil error) when the provider has no
	// match confident enough (or none at all).
	Search(ctx context.Context, query string, category Category) (Result, bool, error)
}

var (
	_mu       sync.RWMutex
	_provider Provider
)

// R returns the global provider, or nil when image search is not configured.
func R() Provider {
	_mu.RLock()
	defer _mu.RUnlock()
	return _provider
}

// ReplaceGlobals sets the global provider and returns a function restoring the
// previous one (handy in tests).
func ReplaceGlobals(p Provider) func() {
	_mu.Lock()
	defer _mu.Unlock()
	prev := _provider
	_provider = p
	return func() { ReplaceGlobals(prev) }
}
