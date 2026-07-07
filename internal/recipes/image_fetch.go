package recipes

// ImageFetch* enumerate the lifecycle of the best-effort Wikimedia image autofetch
// for a shared library entry (ingredient/utensil). These constants are the single
// source of truth: the CHECK constraint in
// migrations/20260707000000_add_library_image_fetch_status.sql mirrors them, as does
// the enums:"…" swagger tag on Ingredient.ImageFetchStatus / Utensil.ImageFetchStatus.
//
// The frontend treats Pending and Running as "still working" (show a spinner) and
// every other value as a settled outcome (NoMatch/Failed/Unavailable are retryable
// by an admin via the /image/refetch endpoint).
const (
	ImageFetchIdle        = "idle"        // no autofetch scheduled (autofetch off, or a pre-existing entry)
	ImageFetchPending     = "pending"     // queued, awaiting a worker
	ImageFetchRunning     = "running"     // a worker is fetching now
	ImageFetchSucceeded   = "succeeded"   // an image was fetched and stored
	ImageFetchNoMatch     = "no_match"    // the provider had no suitable image
	ImageFetchFailed      = "failed"      // the fetch errored (retryable)
	ImageFetchUnavailable = "unavailable" // image lookup or storage is not configured
)

// ImageFetchStatuses is the ordered list of valid statuses; it mirrors the DB CHECK
// constraint and the swagger enums tag.
var ImageFetchStatuses = []string{
	ImageFetchIdle, ImageFetchPending, ImageFetchRunning, ImageFetchSucceeded,
	ImageFetchNoMatch, ImageFetchFailed, ImageFetchUnavailable,
}
