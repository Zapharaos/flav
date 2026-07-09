package recipes

import (
	"testing"

	"github.com/google/uuid"
)

// TestRepoListCollectionsSearch checks the free-text search on the collection listing
// (case-insensitive, over name and description).
func TestRepoListCollectionsSearch(t *testing.T) {
	repo, owner := newTestRepo(t)

	if _, err := repo.CreateCollection(owner, CollectionInput{Name: "Weeknight dinners", Description: "quick"}); err != nil {
		t.Fatalf("create 1: %v", err)
	}
	if _, err := repo.CreateCollection(owner, CollectionInput{Name: "Desserts", Description: "sweet treats"}); err != nil {
		t.Fatalf("create 2: %v", err)
	}

	// Match on name, case-insensitively.
	got, err := repo.ListCollections(owner, CollectionListFilter{Search: "weeknight"})
	if err != nil || len(got) != 1 || got[0].Name != "Weeknight dinners" {
		t.Fatalf("search name = %+v (err %v), want just 'Weeknight dinners'", got, err)
	}
	// Match on description.
	got, err = repo.ListCollections(owner, CollectionListFilter{Search: "treats"})
	if err != nil || len(got) != 1 || got[0].Name != "Desserts" {
		t.Fatalf("search description = %+v (err %v), want just 'Desserts'", got, err)
	}
	// No match → empty.
	if got, err := repo.ListCollections(owner, CollectionListFilter{Search: "zzz-nope"}); err != nil || len(got) != 0 {
		t.Fatalf("search no-match = %+v (err %v), want empty", got, err)
	}
	// Empty search → all (both created here are present).
	if got, err := repo.ListCollections(owner, CollectionListFilter{Search: "  "}); err != nil || len(got) < 2 {
		t.Fatalf("blank search = %d (err %v), want all", len(got), err)
	}
}

// TestRepoCollectionCRUD covers create/list/get/update/delete of named collections,
// name-conflict handling and recipe count.
func TestRepoCollectionCRUD(t *testing.T) {
	repo, owner := newTestRepo(t)

	id, err := repo.CreateCollection(owner, CollectionInput{Name: "Desserts", Description: "sweet"})
	if err != nil {
		t.Fatalf("CreateCollection: %v", err)
	}

	// Duplicate name (case-insensitive) is rejected.
	if _, err := repo.CreateCollection(owner, CollectionInput{Name: "desserts"}); err != ErrCollectionNameConflict {
		t.Errorf("duplicate name = %v, want ErrCollectionNameConflict", err)
	}

	col, found, err := repo.GetCollection(owner, id)
	if err != nil || !found {
		t.Fatalf("GetCollection: found=%v err=%v", found, err)
	}
	if col.Name != "Desserts" || col.Description != "sweet" || col.RecipeCount != 0 {
		t.Errorf("collection = %+v", col)
	}

	// Rename.
	if err := repo.UpdateCollection(owner, id, CollectionInput{Name: "Puddings"}); err != nil {
		t.Fatalf("UpdateCollection: %v", err)
	}
	if col, _, _ := repo.GetCollection(owner, id); col.Name != "Puddings" {
		t.Errorf("after rename name = %q", col.Name)
	}

	// Add a recipe → count reflects it.
	rid, _ := repo.Create(owner, sampleInput())
	if err := repo.AddRecipeToCollection(owner, id, rid); err != nil {
		t.Fatalf("AddRecipeToCollection: %v", err)
	}
	// Idempotent re-add.
	if err := repo.AddRecipeToCollection(owner, id, rid); err != nil {
		t.Fatalf("AddRecipeToCollection (repeat): %v", err)
	}
	if col, _, _ := repo.GetCollection(owner, id); col.RecipeCount != 1 {
		t.Errorf("recipe count = %d, want 1", col.RecipeCount)
	}
	recs, total, err := repo.ListCollectionRecipes(owner, id, ListFilter{})
	if err != nil || total != 1 || len(recs) != 1 || recs[0].ID != rid {
		t.Fatalf("ListCollectionRecipes: recs=%d total=%d err=%v", len(recs), total, err)
	}

	// Remove → count back to 0.
	if err := repo.RemoveRecipeFromCollection(owner, id, rid); err != nil {
		t.Fatalf("RemoveRecipeFromCollection: %v", err)
	}
	if col, _, _ := repo.GetCollection(owner, id); col.RecipeCount != 0 {
		t.Errorf("recipe count after remove = %d, want 0", col.RecipeCount)
	}

	// Guards: another user's collection / a missing recipe.
	stranger := insertUser(t, repo.conn)
	if err := repo.AddRecipeToCollection(stranger, id, rid); err != ErrCollectionNotFound {
		t.Errorf("cross-user add = %v, want ErrCollectionNotFound", err)
	}
	if err := repo.AddRecipeToCollection(owner, id, uuid.New()); err != ErrNotFound {
		t.Errorf("add missing recipe = %v, want ErrNotFound", err)
	}

	// Delete.
	if err := repo.DeleteCollection(owner, id); err != nil {
		t.Fatalf("DeleteCollection: %v", err)
	}
	if _, found, _ := repo.GetCollection(owner, id); found {
		t.Error("collection still present after delete")
	}
	if err := repo.DeleteCollection(owner, id); err != ErrCollectionNotFound {
		t.Errorf("delete missing = %v, want ErrCollectionNotFound", err)
	}
}

// TestRepoCollectionRecipeFiltering checks that ListCollectionRecipes honours the
// shared recipe filters and pagination (scoped to the collection's members).
func TestRepoCollectionRecipeFiltering(t *testing.T) {
	repo, owner := newTestRepo(t)

	colID, _ := repo.CreateCollection(owner, CollectionInput{Name: "Mixed"})

	// One published + one draft recipe in the collection, plus one recipe left out.
	pubIn := sampleInput() // "Chocolate mousse", published
	pubID, _ := repo.Create(owner, pubIn)
	draftIn := sampleInput()
	draftIn.Title = "Tomato soup"
	draftIn.Status = StatusDraft
	draftID, _ := repo.Create(owner, draftIn)
	outID, _ := repo.Create(owner, sampleInput())

	for _, rid := range []uuid.UUID{pubID, draftID} {
		if err := repo.AddRecipeToCollection(owner, colID, rid); err != nil {
			t.Fatalf("AddRecipeToCollection: %v", err)
		}
	}

	// No filter → both members, not the outsider.
	all, total, err := repo.ListCollectionRecipes(owner, colID, ListFilter{})
	if err != nil || total != 2 || len(all) != 2 {
		t.Fatalf("unfiltered: total=%d n=%d err=%v", total, len(all), err)
	}
	for _, rec := range all {
		if rec.ID == outID {
			t.Error("outsider recipe leaked into collection listing")
		}
	}

	// Status filter → only the published member.
	pub, total, err := repo.ListCollectionRecipes(owner, colID, ListFilter{Statuses: []string{StatusPublished}})
	if err != nil || total != 1 || len(pub) != 1 || pub[0].ID != pubID {
		t.Fatalf("status filter: total=%d n=%d err=%v", total, len(pub), err)
	}

	// Free-text search scoped to the collection.
	soup, total, err := repo.ListCollectionRecipes(owner, colID, ListFilter{Search: "Tomato"})
	if err != nil || total != 1 || len(soup) != 1 || soup[0].ID != draftID {
		t.Fatalf("search filter: total=%d n=%d err=%v", total, len(soup), err)
	}

	// Pagination: limit 1 returns 1 item but the full total.
	page, total, err := repo.ListCollectionRecipes(owner, colID, ListFilter{Limit: 1})
	if err != nil || total != 2 || len(page) != 1 {
		t.Fatalf("pagination: total=%d n=%d err=%v", total, len(page), err)
	}
}

// TestRepoCollectionNotePrivacy verifies a collection share hides recipes' notes
// unless include_note is set, and that the flag is surfaced in the owner's share
// listing.
func TestRepoCollectionNotePrivacy(t *testing.T) {
	repo, owner := newTestRepo(t)
	viewer := insertUser(t, repo.conn)

	colID, _ := repo.CreateCollection(owner, CollectionInput{Name: "Secret"})
	in := sampleInput()
	in.Note = "add extra butter"
	rid, _ := repo.Create(owner, in)
	if err := repo.AddRecipeToCollection(owner, colID, rid); err != nil {
		t.Fatalf("AddRecipeToCollection: %v", err)
	}

	// Shared without notes → blanked in the collection recipes view.
	if _, err := repo.ShareCollection(owner, colID, viewer, SharePermRead, false); err != nil {
		t.Fatalf("ShareCollection: %v", err)
	}
	recs, _, err := repo.ListCollectionRecipes(viewer, colID, ListFilter{})
	if err != nil || len(recs) != 1 {
		t.Fatalf("ListCollectionRecipes: recs=%d err=%v", len(recs), err)
	}
	if recs[0].Note != "" {
		t.Errorf("collection note leaked: %q", recs[0].Note)
	}

	// The owner's share listing reflects include_note = false.
	shares, err := repo.ListCollectionShares(owner, colID)
	if err != nil || len(shares) != 1 || shares[0].IncludeNote {
		t.Fatalf("ListCollectionShares: shares=%+v err=%v", shares, err)
	}

	// Re-share with notes → visible and flag flips.
	if _, err := repo.ShareCollection(owner, colID, viewer, SharePermRead, true); err != nil {
		t.Fatalf("ShareCollection include-note: %v", err)
	}
	recs, _, _ = repo.ListCollectionRecipes(viewer, colID, ListFilter{})
	if len(recs) != 1 || recs[0].Note != "add extra butter" {
		t.Errorf("note not exposed after opt-in: %q", recs[0].Note)
	}
	if shares, _ := repo.ListCollectionShares(owner, colID); len(shares) != 1 || !shares[0].IncludeNote {
		t.Errorf("share listing did not reflect include_note: %+v", shares)
	}
}

// TestRepoCollectionShare covers sharing a named collection: the recipient gains
// access to its recipes (via the shared-recipe resolution and the dedicated
// shared-collection endpoints), edit grants win, and revocation cuts access.
func TestRepoCollectionShare(t *testing.T) {
	repo, owner := newTestRepo(t)
	viewer := insertUser(t, repo.conn)

	colID, err := repo.CreateCollection(owner, CollectionInput{Name: "Weeknight"})
	if err != nil {
		t.Fatalf("CreateCollection: %v", err)
	}
	inID, _ := repo.Create(owner, sampleInput())
	outID, _ := repo.Create(owner, sampleInput())
	if err := repo.AddRecipeToCollection(owner, colID, inID); err != nil {
		t.Fatalf("AddRecipeToCollection: %v", err)
	}

	// Not shared yet → no access to either recipe, no shared collection.
	if _, _, found, _ := repo.GetSharedRecipe(viewer, inID); found {
		t.Fatal("recipe accessible before share")
	}

	// Share the collection read-only (without exposing private notes) → created.
	if created, err := repo.ShareCollection(owner, colID, viewer, SharePermRead, false); err != nil || !created {
		t.Fatalf("ShareCollection: created=%v err=%v", created, err)
	}

	// The member recipe is now accessible; the non-member one is not.
	if _, perm, found, err := repo.GetSharedRecipe(viewer, inID); err != nil || !found || perm != SharePermRead {
		t.Fatalf("member access: found=%v perm=%q err=%v", found, perm, err)
	}
	if _, _, found, _ := repo.GetSharedRecipe(viewer, outID); found {
		t.Error("non-member recipe should be inaccessible")
	}

	// The unified collection listing shows it with owner + permission + count.
	sharedList, err := repo.ListCollections(viewer, CollectionListFilter{Sources: []string{SourceShared}})
	if err != nil || len(sharedList) != 1 {
		t.Fatalf("ListCollections(source=shared): n=%d err=%v", len(sharedList), err)
	}
	if sharedList[0].Permission != SharePermRead || sharedList[0].OwnerEmail == "" || sharedList[0].RecipeCount != 1 {
		t.Errorf("shared collection = %+v", sharedList[0])
	}

	sc, found, err := repo.GetCollection(viewer, colID)
	if err != nil || !found || sc.Permission != SharePermRead {
		t.Fatalf("GetCollection(viewer): found=%v perm=%q err=%v", found, sc.Permission, err)
	}
	recs, total, err := repo.ListCollectionRecipes(viewer, colID, ListFilter{})
	if err != nil || total != 1 || len(recs) != 1 || recs[0].ID != inID {
		t.Fatalf("ListCollectionRecipes(viewer): recs=%d total=%d err=%v", len(recs), total, err)
	}

	// Upgrade to edit → effective permission on the member recipe follows.
	// Re-share (upgrade to edit) updates the existing grant → created == false.
	if created, err := repo.ShareCollection(owner, colID, viewer, SharePermEdit, false); err != nil || created {
		t.Fatalf("ShareCollection edit (re-share): created=%v err=%v", created, err)
	}
	if _, perm, _, _ := repo.GetSharedRecipe(viewer, inID); perm != SharePermEdit {
		t.Errorf("effective perm after upgrade = %q, want edit", perm)
	}

	// Sharing guards: a non-owner cannot share the collection.
	if _, err := repo.ShareCollection(viewer, colID, owner, SharePermRead, false); err != ErrCollectionNotFound {
		t.Errorf("non-owner share = %v, want ErrCollectionNotFound", err)
	}

	// Revoke → access gone.
	if err := repo.UnshareCollection(owner, colID, viewer); err != nil {
		t.Fatalf("UnshareCollection: %v", err)
	}
	if _, _, found, _ := repo.GetSharedRecipe(viewer, inID); found {
		t.Error("member recipe accessible after revoke")
	}
	if _, found, _ := repo.GetCollection(viewer, colID); found {
		t.Error("shared collection accessible after revoke")
	}
}
