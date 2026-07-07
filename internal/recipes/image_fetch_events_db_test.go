package recipes

import (
	"testing"

	"github.com/google/uuid"
)

// TestImageFetchEventLog exercises RecordImageFetchEvent + ListImageFetchEvents:
// recording, most-recent-first ordering, and the entry/status/trigger filters. It
// scopes every assertion to freshly-generated entry ids so it is safe against the
// shared, non-truncated integration database. Skips without FLAV_TEST_DB_DSN.
func TestImageFetchEventLog(t *testing.T) {
	repo, _ := newTestRepo(t)

	ingID := uuid.New()
	utID := uuid.New()

	events := []ImageFetchEvent{
		{EntryKind: LibraryIngredient, EntryID: &ingID, EntryName: "tomato",
			Status: ImageFetchNoMatch, Trigger: ImageFetchTriggerAuto},
		{EntryKind: LibraryIngredient, EntryID: &ingID, EntryName: "tomato",
			Status: ImageFetchSucceeded, Trigger: ImageFetchTriggerAdmin,
			SourcePageURL: "https://en.wikipedia.org/wiki/Tomato"},
		{EntryKind: LibraryUtensil, EntryID: &utID, EntryName: "whisk",
			Status: ImageFetchFailed, Trigger: ImageFetchTriggerAuto, Error: "boom"},
	}
	for _, ev := range events {
		if err := repo.RecordImageFetchEvent(ev); err != nil {
			t.Fatalf("record event: %v", err)
		}
	}

	// History of the ingredient entry: two events, newest first (succeeded recorded last).
	page, err := repo.ListImageFetchEvents(ImageFetchEventFilter{EntryID: &ingID})
	if err != nil {
		t.Fatalf("list by entry: %v", err)
	}
	if page.Total != 2 || len(page.Items) != 2 {
		t.Fatalf("entry history: got total=%d items=%d, want 2/2", page.Total, len(page.Items))
	}
	if page.Items[0].Status != ImageFetchSucceeded {
		t.Errorf("newest-first: got %q, want succeeded", page.Items[0].Status)
	}
	if page.Items[0].TriggeredBy != nil {
		t.Errorf("triggeredBy should be nil when unset")
	}

	// Status filter on the utensil entry captures the error text.
	page, err = repo.ListImageFetchEvents(ImageFetchEventFilter{
		EntryID: &utID, Statuses: []string{ImageFetchFailed},
	})
	if err != nil {
		t.Fatalf("list by status: %v", err)
	}
	if len(page.Items) != 1 || page.Items[0].Error != "boom" {
		t.Fatalf("status filter: got %+v", page.Items)
	}

	// Trigger filter narrows the ingredient history to the manual refetch.
	page, err = repo.ListImageFetchEvents(ImageFetchEventFilter{
		EntryID: &ingID, Trigger: ImageFetchTriggerAdmin,
	})
	if err != nil {
		t.Fatalf("list by trigger: %v", err)
	}
	if len(page.Items) != 1 || page.Items[0].Status != ImageFetchSucceeded {
		t.Fatalf("trigger filter: got %+v", page.Items)
	}
}
