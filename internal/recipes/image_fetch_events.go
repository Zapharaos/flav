package recipes

import (
	"time"

	"github.com/google/uuid"
)

// Image-fetch triggers identify what initiated a fetch attempt recorded in the log.
const (
	ImageFetchTriggerAuto  = "autofetch"     // the background worker on library-entry creation
	ImageFetchTriggerAdmin = "admin_refetch" // a manual admin refetch
)

// ImageFetchEvent is one row of the image-autofetch trace: a single completed fetch
// attempt for a shared library entry (ingredient/utensil), with its outcome, the
// error text on failure, the matched Wikimedia source, timing and who/what triggered
// it. It is an append-only audit log (mirror of the auth_events idea, but for image
// fetching) that the admin observability screen reads. EntryID is deliberately NOT a
// foreign key (it is polymorphic — ingredient or utensil); EntryName is snapshotted
// so the log stays readable even after the entry is deleted or renamed.
type ImageFetchEvent struct {
	ID        uuid.UUID  `json:"id" db:"id"`
	EntryKind string     `json:"entryKind" db:"entry_kind"`
	EntryID   *uuid.UUID `json:"entryId,omitempty" db:"entry_id"`
	EntryName string     `json:"entryName" db:"entry_name"`
	// Status is the terminal outcome (ImageFetchSucceeded/NoMatch/Failed/Unavailable).
	Status         string     `json:"status" db:"status" enums:"succeeded,no_match,failed,unavailable"`
	Error          string     `json:"error,omitempty" db:"error"`
	SourcePageURL  string     `json:"sourcePageUrl,omitempty" db:"source_page_url"`
	SourceImageURL string     `json:"sourceImageUrl,omitempty" db:"source_image_url"`
	ImageID        *uuid.UUID `json:"imageId,omitempty" db:"image_id"`
	DurationMs     int64      `json:"durationMs" db:"duration_ms"`
	Trigger        string     `json:"trigger" db:"trigger" enums:"autofetch,admin_refetch"`
	TriggeredBy    *uuid.UUID `json:"triggeredBy,omitempty" db:"triggered_by"`
	CreatedAt      time.Time  `json:"createdAt" db:"created_at"`
}

// ImageFetchEventFilter narrows a listing of the fetch log. Zero values mean "no
// filter". EntryID scopes to a single entry's history; the rest are cross-entry.
type ImageFetchEventFilter struct {
	EntryKind string     // "" | LibraryIngredient | LibraryUtensil
	EntryID   *uuid.UUID // scope to one entry (its history)
	Statuses  []string   // keep only these outcomes
	Trigger   string     // "" | ImageFetchTriggerAuto | ImageFetchTriggerAdmin
	From      *time.Time // inclusive lower bound on created_at
	To        *time.Time // inclusive upper bound on created_at
	Page      int        // 1-based
	PageSize  int
}

// ImageFetchEventPage is a paginated slice of the fetch log plus the total match count.
type ImageFetchEventPage struct {
	Items    []ImageFetchEvent `json:"items"`
	Total    int64             `json:"total"`
	Page     int               `json:"page"`
	PageSize int               `json:"pageSize"`
}

// Normalize clamps the pagination to sane defaults (1-based page, bounded size).
func (f *ImageFetchEventFilter) Normalize() {
	if f.Page < 1 {
		f.Page = 1
	}
	if f.PageSize <= 0 || f.PageSize > int(MaxLimit) {
		f.PageSize = 50
	}
}
