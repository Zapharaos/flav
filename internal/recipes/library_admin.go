package recipes

import (
	"errors"

	"github.com/Zapharaos/flav-backend/internal/utils/dbutils"
	"github.com/google/uuid"
)

var (
	// ErrLibraryMergeSelf is returned when a merge source and target are the same.
	ErrLibraryMergeSelf = errors.New("library-merge-self")
	// ErrLibraryMergeTargetNotFound is returned when the merge target does not exist.
	ErrLibraryMergeTargetNotFound = errors.New("library-merge-target-not-found")
)

// LibraryStat is a shared-library entry (ingredient or utensil) enriched with
// supervision metrics: how many distinct recipes reference it and how many images
// it carries (always 0 for utensils, which have no images). Used by the admin
// supervision endpoints to spot duplicates and orphans.
type LibraryStat struct {
	ID         uuid.UUID  `json:"id" db:"id"`
	Name       string     `json:"name" db:"name"`
	CreatedBy  *uuid.UUID `json:"createdBy,omitempty" db:"created_by"`
	UsageCount int64      `json:"usageCount" db:"usage_count"`
	ImageCount int64      `json:"imageCount" db:"image_count"`
	// ImageFetchStatus surfaces the autofetch outcome so admins can spot entries that
	// found no image or errored and trigger a manual refetch (see the ImageFetch*
	// constants).
	ImageFetchStatus string `json:"imageFetchStatus" db:"image_fetch_status" enums:"idle,pending,running,succeeded,no_match,failed,unavailable"`
	dbutils.ModelTimes
}

// LibraryStatList is a paginated page of LibraryStat plus the total match count.
type LibraryStatList struct {
	Items  []LibraryStat `json:"items"`
	Total  int64         `json:"total"`
	Limit  uint64        `json:"limit"`
	Offset uint64        `json:"offset"`
}

// LibraryFilter is the admin listing filter for a shared library.
type LibraryFilter struct {
	Search     string // case-insensitive name match
	UnusedOnly bool   // keep only entries referenced by no recipe
	SortBy     string // name (default), usage, created
	SortDir    string // asc | desc
	Limit      uint64
	Offset     uint64
}

// Normalize clamps the page size and applies default sorting.
func (f *LibraryFilter) Normalize() {
	if f.Limit == 0 || f.Limit > MaxLimit {
		f.Limit = MaxLimit
	}
	switch f.SortBy {
	case "name", "usage", "created": // ok
	default:
		f.SortBy = "name"
	}
	if f.SortDir != "asc" && f.SortDir != "desc" {
		// Most-used first is the useful default when sorting by usage.
		if f.SortBy == "usage" {
			f.SortDir = "desc"
		} else {
			f.SortDir = "asc"
		}
	}
}

// orderBy maps the (normalized) sort onto a safe SQL ORDER BY clause. The columns
// are fixed identifiers / output aliases, never user input.
func (f LibraryFilter) orderBy() string {
	col := "lower(name)"
	switch f.SortBy {
	case "usage":
		col = "usage_count"
	case "created":
		col = "created_at"
	}
	return col + " " + f.SortDir
}
