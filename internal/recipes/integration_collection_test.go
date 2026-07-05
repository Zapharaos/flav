package recipes

import (
	"testing"

	"github.com/google/uuid"
)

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
	recs, err := repo.ListCollectionRecipes(owner, id)
	if err != nil || len(recs) != 1 || recs[0].ID != rid {
		t.Fatalf("ListCollectionRecipes: recs=%d err=%v", len(recs), err)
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

	// Share the collection read-only.
	if err := repo.ShareCollection(owner, colID, viewer, SharePermRead); err != nil {
		t.Fatalf("ShareCollection: %v", err)
	}

	// The member recipe is now accessible; the non-member one is not.
	if _, perm, found, err := repo.GetSharedRecipe(viewer, inID); err != nil || !found || perm != SharePermRead {
		t.Fatalf("member access: found=%v perm=%q err=%v", found, perm, err)
	}
	if _, _, found, _ := repo.GetSharedRecipe(viewer, outID); found {
		t.Error("non-member recipe should be inaccessible")
	}

	// The shared-collection listing shows it with owner + permission + count.
	shared, err := repo.ListSharedCollections(viewer)
	if err != nil || len(shared) != 1 {
		t.Fatalf("ListSharedCollections: n=%d err=%v", len(shared), err)
	}
	if shared[0].Permission != SharePermRead || shared[0].OwnerEmail == "" || shared[0].RecipeCount != 1 {
		t.Errorf("shared collection = %+v", shared[0])
	}

	sc, recs, found, err := repo.GetSharedCollection(viewer, colID)
	if err != nil || !found || sc.Permission != SharePermRead || len(recs) != 1 || recs[0].ID != inID {
		t.Fatalf("GetSharedCollection: found=%v perm=%q recs=%d err=%v", found, sc.Permission, len(recs), err)
	}

	// Upgrade to edit → effective permission on the member recipe follows.
	if err := repo.ShareCollection(owner, colID, viewer, SharePermEdit); err != nil {
		t.Fatalf("ShareCollection edit: %v", err)
	}
	if _, perm, _, _ := repo.GetSharedRecipe(viewer, inID); perm != SharePermEdit {
		t.Errorf("effective perm after upgrade = %q, want edit", perm)
	}

	// Sharing guards: a non-owner cannot share the collection.
	if err := repo.ShareCollection(viewer, colID, owner, SharePermRead); err != ErrCollectionNotFound {
		t.Errorf("non-owner share = %v, want ErrCollectionNotFound", err)
	}

	// Revoke → access gone.
	if err := repo.UnshareCollection(owner, colID, viewer); err != nil {
		t.Fatalf("UnshareCollection: %v", err)
	}
	if _, _, found, _ := repo.GetSharedRecipe(viewer, inID); found {
		t.Error("member recipe accessible after revoke")
	}
	if _, _, found, _ := repo.GetSharedCollection(viewer, colID); found {
		t.Error("shared collection accessible after revoke")
	}
}
