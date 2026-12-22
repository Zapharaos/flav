package recipes

import (
	"testing"

	"github.com/google/uuid"
)

// TestBulkShareRecipes checks that a bulk share grants every recipe to every user, reports
// applied vs skipped correctly (a re-share at the same level is skipped), skips recipes the
// caller does not own, and that the "?sharing=private/shared" filter reflects the result.
func TestBulkShareRecipes(t *testing.T) {
	repo, owner := newTestRepo(t)
	viewer := insertUser(t, repo.conn)
	stranger := insertUser(t, repo.conn)

	r1, err := repo.Create(owner, sampleInput())
	if err != nil {
		t.Fatalf("Create r1: %v", err)
	}
	r2, err := repo.Create(owner, sampleInput())
	if err != nil {
		t.Fatalf("Create r2: %v", err)
	}
	// A recipe the owner does NOT own → must be skipped, not shared.
	foreign, err := repo.Create(stranger, sampleInput())
	if err != nil {
		t.Fatalf("Create foreign: %v", err)
	}

	// Before sharing, both own recipes are private.
	if n := countSharing(t, repo, owner, SharingStatePrivate); n != 2 {
		t.Errorf("private before = %d, want 2", n)
	}

	res, err := repo.BulkShareRecipes(owner, []uuid.UUID{r1, r2, foreign}, []uuid.UUID{viewer}, nil, SharePermRead)
	if err != nil {
		t.Fatalf("BulkShareRecipes: %v", err)
	}
	// r1+viewer and r2+viewer applied; foreign+viewer skipped (not owned).
	if res.Applied != 2 || res.Skipped != 1 {
		t.Errorf("result = %+v, want applied=2 skipped=1", res)
	}

	// Now both own recipes are shared, none private.
	if n := countSharing(t, repo, owner, SharingStateShared); n != 2 {
		t.Errorf("shared after = %d, want 2", n)
	}
	if n := countSharing(t, repo, owner, SharingStatePrivate); n != 0 {
		t.Errorf("private after = %d, want 0", n)
	}

	// Re-sharing at the same level is a no-op → all skipped.
	res, err = repo.BulkShareRecipes(owner, []uuid.UUID{r1, r2}, []uuid.UUID{viewer}, nil, SharePermRead)
	if err != nil {
		t.Fatalf("re-share: %v", err)
	}
	if res.Applied != 0 || res.Skipped != 2 {
		t.Errorf("re-share result = %+v, want applied=0 skipped=2", res)
	}

	// Bulk unshare revokes both.
	if _, err := repo.BulkUnshareRecipes(owner, []uuid.UUID{r1, r2}, []uuid.UUID{viewer}, nil); err != nil {
		t.Fatalf("BulkUnshareRecipes: %v", err)
	}
	if n := countSharing(t, repo, owner, SharingStatePrivate); n != 2 {
		t.Errorf("private after unshare = %d, want 2", n)
	}
}

// countSharing returns how many of the owner's own recipes match the given ?sharing= state.
func countSharing(t *testing.T, repo *PostgresRepository, owner uuid.UUID, state string) int64 {
	t.Helper()
	_, total, err := repo.pageRecipesWhere(ListFilter{SharingState: state}.conditions(owner), ListFilter{})
	if err != nil {
		t.Fatalf("countSharing(%s): %v", state, err)
	}
	return total
}
