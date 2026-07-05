package recipes

import (
	"testing"

	"github.com/google/uuid"
)

// TestRepoRecipeShareFlow exercises single-recipe sharing: read vs edit grants,
// forbidden edits, effective-permission resolution, copy and revocation.
func TestRepoRecipeShareFlow(t *testing.T) {
	repo, owner := newTestRepo(t)
	viewer := insertUser(t, repo.conn)

	id, err := repo.Create(owner, sampleInput())
	if err != nil {
		t.Fatalf("Create: %v", err)
	}

	// Not shared yet → no access.
	if _, _, found, err := repo.GetSharedRecipe(viewer, id); err != nil || found {
		t.Fatalf("unshared access: found=%v err=%v", found, err)
	}

	// Share read-only.
	if err := repo.ShareRecipe(owner, id, viewer, SharePermRead); err != nil {
		t.Fatalf("ShareRecipe read: %v", err)
	}
	rec, perm, found, err := repo.GetSharedRecipe(viewer, id)
	if err != nil || !found || perm != SharePermRead {
		t.Fatalf("read access: found=%v perm=%q err=%v", found, perm, err)
	}
	if rec.Title != "Chocolate mousse" {
		t.Errorf("shared recipe title = %q", rec.Title)
	}

	// A read-only recipient cannot edit.
	var patch RecipePatch
	patch.Note.Present, patch.Note.Value = true, "hacked"
	if err := repo.PatchShared(viewer, id, patch); err != ErrShareForbidden {
		t.Fatalf("PatchShared read-only = %v, want ErrShareForbidden", err)
	}

	// Upgrade to edit and patch successfully; the change lands on the owner's row.
	if err := repo.ShareRecipe(owner, id, viewer, SharePermEdit); err != nil {
		t.Fatalf("ShareRecipe edit: %v", err)
	}
	if _, perm, _, _ := repo.GetSharedRecipe(viewer, id); perm != SharePermEdit {
		t.Errorf("effective perm after upgrade = %q, want edit", perm)
	}
	patch.Note.Value = "edited by viewer"
	if err := repo.PatchShared(viewer, id, patch); err != nil {
		t.Fatalf("PatchShared edit: %v", err)
	}
	if ownerView, _, _ := repo.Get(owner, id); ownerView.Note != "edited by viewer" {
		t.Errorf("owner note = %q, want edited by viewer", ownerView.Note)
	}

	// Copy into the viewer's own collection → independent, owned recipe.
	copyID, err := repo.CopyRecipe(viewer, id)
	if err != nil {
		t.Fatalf("CopyRecipe: %v", err)
	}
	if copyID == id {
		t.Fatal("copy must have a new id")
	}
	cp, found, err := repo.Get(viewer, copyID)
	if err != nil || !found {
		t.Fatalf("Get copy: found=%v err=%v", found, err)
	}
	if cp.UserID != viewer || cp.Title != "Chocolate mousse" || cp.Cuisine == nil || cp.Cuisine.Name != "French" {
		t.Errorf("copy not independent/complete: %+v cuisine=%+v", cp.Recipe, cp.Cuisine)
	}
	if len(cp.Ingredients) != 2 || len(cp.Steps) != 2 {
		t.Errorf("copy relations: ingredients=%d steps=%d", len(cp.Ingredients), len(cp.Steps))
	}

	// Revoke → access gone.
	if err := repo.UnshareRecipe(owner, id, viewer); err != nil {
		t.Fatalf("UnshareRecipe: %v", err)
	}
	if _, _, found, _ := repo.GetSharedRecipe(viewer, id); found {
		t.Error("access remained after unshare")
	}
}

// TestRepoShareGuards covers ownership and self-share guards at the repo level.
func TestRepoShareGuards(t *testing.T) {
	repo, owner := newTestRepo(t)
	stranger := insertUser(t, repo.conn)

	id, _ := repo.Create(owner, sampleInput())

	// A non-owner cannot share someone else's recipe.
	if err := repo.ShareRecipe(stranger, id, owner, SharePermRead); err != ErrNotFound {
		t.Errorf("non-owner share = %v, want ErrNotFound", err)
	}
	// Self-share is rejected by the DB CHECK constraint.
	if err := repo.ShareRecipe(owner, id, owner, SharePermRead); err == nil {
		t.Error("self-share should error")
	}
	// Sharing a missing recipe → not found.
	if err := repo.ShareRecipe(owner, uuid.New(), stranger, SharePermRead); err != ErrNotFound {
		t.Errorf("share missing recipe = %v, want ErrNotFound", err)
	}
}

// TestRepoNotebookShare covers whole-notebook sharing, including recipes
// created after the grant, and the max() of recipe- and notebook-level perms.
func TestRepoNotebookShare(t *testing.T) {
	repo, owner := newTestRepo(t)
	viewer := insertUser(t, repo.conn)

	first, _ := repo.Create(owner, sampleInput())

	// Share the whole notebook read-only.
	if err := repo.ShareNotebook(owner, viewer, SharePermRead); err != nil {
		t.Fatalf("ShareNotebook: %v", err)
	}

	// A recipe created AFTER the grant is included.
	second, _ := repo.Create(owner, sampleInput())
	for _, rid := range []uuid.UUID{first, second} {
		if _, perm, found, err := repo.GetSharedRecipe(viewer, rid); err != nil || !found || perm != SharePermRead {
			t.Fatalf("notebook access %s: found=%v perm=%q err=%v", rid, found, perm, err)
		}
	}

	// A recipe-level edit grant must win over the notebook read grant.
	if err := repo.ShareRecipe(owner, first, viewer, SharePermEdit); err != nil {
		t.Fatalf("ShareRecipe edit: %v", err)
	}
	if _, perm, _, _ := repo.GetSharedRecipe(viewer, first); perm != SharePermEdit {
		t.Errorf("effective perm = %q, want edit (max of read+edit)", perm)
	}

	// ListSharedWithMe returns both recipes for the viewer.
	shared, total, err := repo.ListSharedWithMe(viewer, ListFilter{})
	if err != nil {
		t.Fatalf("ListSharedWithMe: %v", err)
	}
	if total != 2 {
		t.Errorf("ListSharedWithMe total = %d, want 2", total)
	}
	seen := map[uuid.UUID]string{}
	for _, s := range shared {
		seen[s.ID] = s.Permission
		if s.OwnerEmail == "" {
			t.Errorf("shared recipe %s missing owner email", s.ID)
		}
	}
	if seen[first] != SharePermEdit || seen[second] != SharePermRead {
		t.Errorf("ListSharedWithMe perms: first=%q second=%q", seen[first], seen[second])
	}

	// Revoking the notebook share leaves the recipe-level edit grant intact.
	if err := repo.UnshareNotebook(owner, viewer); err != nil {
		t.Fatalf("UnshareNotebook: %v", err)
	}
	if _, perm, found, _ := repo.GetSharedRecipe(viewer, first); !found || perm != SharePermEdit {
		t.Errorf("first after notebook revoke: found=%v perm=%q", found, perm)
	}
	if _, _, found, _ := repo.GetSharedRecipe(viewer, second); found {
		t.Error("second should be inaccessible after notebook revoke")
	}
}
