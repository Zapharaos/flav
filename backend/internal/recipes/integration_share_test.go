package recipes

import (
	"errors"
	"testing"

	"github.com/google/uuid"
)

// TestRepoCountAccessibleBySource checks the dashboard KPI counts: owned recipes count
// as mine, an explicitly shared one as shared, and Total is their sum (no family group).
func TestRepoCountAccessibleBySource(t *testing.T) {
	repo, owner := newTestRepo(t)
	other := insertUser(t, repo.conn)

	// Owner has two own recipes.
	if _, err := repo.Create(owner, sampleInput()); err != nil {
		t.Fatalf("Create own 1: %v", err)
	}
	if _, err := repo.Create(owner, sampleInput()); err != nil {
		t.Fatalf("Create own 2: %v", err)
	}
	// Another user shares one recipe with the owner.
	sharedID, err := repo.Create(other, sampleInput())
	if err != nil {
		t.Fatalf("Create other: %v", err)
	}
	if _, err := repo.ShareRecipe(other, sharedID, owner, SharePermRead); err != nil {
		t.Fatalf("ShareRecipe: %v", err)
	}

	c, err := repo.CountAccessibleBySource(owner)
	if err != nil {
		t.Fatalf("CountAccessibleBySource: %v", err)
	}
	if c.Mine != 2 || c.Family != 0 || c.Shared != 1 || c.Total != 3 {
		t.Errorf("counts = %+v, want mine=2 family=0 shared=1 total=3", c)
	}
}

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

	// Share read-only (a brand-new grant → created == true).
	if created, err := repo.ShareRecipe(owner, id, viewer, SharePermRead); err != nil || !created {
		t.Fatalf("ShareRecipe read: created=%v err=%v", created, err)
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
	// Re-sharing the same recipe updates the grant → created == false.
	if created, err := repo.ShareRecipe(owner, id, viewer, SharePermEdit); err != nil || created {
		t.Fatalf("ShareRecipe edit (re-share): created=%v err=%v", created, err)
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
	copyID, err := repo.CopyRecipe(viewer, id, false)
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

// TestRepoListAccessibleRecipes verifies the discovery listing returns the viewer's own
// recipes plus the ones shared with them (deduplicated), honors excludeIDs and filters,
// supports the random sort, and blanks other owners' private notes.
func TestRepoListAccessibleRecipes(t *testing.T) {
	repo, viewer := newTestRepo(t)
	owner := insertUser(t, repo.conn)

	// The viewer's own recipe.
	own, err := repo.Create(viewer, sampleInput())
	if err != nil {
		t.Fatalf("Create own: %v", err)
	}

	// A recipe owned by someone else, carrying a private note, shared with the viewer.
	in := sampleInput()
	in.Title = "Shared tart"
	in.Note = "secret"
	shared, err := repo.Create(owner, in)
	if err != nil {
		t.Fatalf("Create shared: %v", err)
	}
	if _, err := repo.ShareRecipe(owner, shared, viewer, SharePermRead); err != nil {
		t.Fatalf("ShareRecipe: %v", err)
	}

	// A recipe owned by someone else and NOT shared → not accessible.
	if _, err := repo.Create(owner, sampleInput()); err != nil {
		t.Fatalf("Create unshared: %v", err)
	}

	items, total, err := repo.ListAccessibleRecipes(viewer, ListFilter{}, nil)
	if err != nil {
		t.Fatalf("ListAccessibleRecipes: %v", err)
	}
	if total != 2 || len(items) != 2 {
		t.Fatalf("accessible total=%d len=%d, want 2 (own + shared)", total, len(items))
	}
	got := map[uuid.UUID]RecipeWithRelations{}
	for _, it := range items {
		got[it.ID] = it
	}
	if _, ok := got[own]; !ok {
		t.Error("own recipe missing from accessible list")
	}
	// The feed no longer blanks another owner's note: whoever can read the recipe reads
	// its note (the include_note opt-in was dropped 2026-07-10), and the feed only ever
	// contains recipes the viewer can read.
	if s, ok := got[shared]; !ok {
		t.Error("shared recipe missing from accessible list")
	} else if s.Note != "secret" {
		t.Errorf("shared recipe note = %q, want it exposed", s.Note)
	}

	// excludeIDs drops the shared recipe.
	items, total, err = repo.ListAccessibleRecipes(viewer, ListFilter{}, []uuid.UUID{shared})
	if err != nil {
		t.Fatalf("ListAccessibleRecipes exclude: %v", err)
	}
	if total != 1 || len(items) != 1 || items[0].ID != own {
		t.Fatalf("with exclude: total=%d items=%+v", total, items)
	}

	// The random sort still returns the accessible set (order unspecified).
	items, _, err = repo.ListAccessibleRecipes(viewer, ListFilter{SortBy: SortRandom}, nil)
	if err != nil {
		t.Fatalf("ListAccessibleRecipes random: %v", err)
	}
	if len(items) != 2 {
		t.Fatalf("random sort len=%d, want 2", len(items))
	}
}

// TestRepoShareNoteFollowsAccess pins the rule that replaced the per-grant include_note
// opt-in (dropped 2026-07-10): the note is part of the recipe, so any recipient who can
// read the recipe reads its note — through GetSharedRecipe, ListSharedWithMe and a copy.
// A user with no grant reaches neither.
func TestRepoShareNoteFollowsAccess(t *testing.T) {
	repo, owner := newTestRepo(t)
	viewer := insertUser(t, repo.conn)
	stranger := insertUser(t, repo.conn)

	in := sampleInput()
	in.Note = "grandma's secret"
	id, err := repo.Create(owner, in)
	if err != nil {
		t.Fatalf("Create: %v", err)
	}

	// A stranger reaches nothing: access is the only gate.
	if _, _, found, _ := repo.GetSharedRecipe(stranger, id); found {
		t.Error("stranger must not reach the recipe")
	}

	// A plain read share is enough — the recipient sees the note.
	if _, err := repo.ShareRecipe(owner, id, viewer, SharePermRead); err != nil {
		t.Fatalf("ShareRecipe: %v", err)
	}
	rec, _, found, err := repo.GetSharedRecipe(viewer, id)
	if err != nil || !found {
		t.Fatalf("GetSharedRecipe: found=%v err=%v", found, err)
	}
	if rec.Note != "grandma's secret" {
		t.Errorf("recipient must see the note, got %q", rec.Note)
	}

	// It travels with a copy the recipient makes: the recipe is theirs now.
	cpID, err := repo.CopyRecipe(viewer, id, false)
	if err != nil {
		t.Fatalf("CopyRecipe: %v", err)
	}
	if cp, _, _ := repo.Get(viewer, cpID); cp.Note != "grandma's secret" {
		t.Errorf("note missing from copy: %q", cp.Note)
	}

	// The owner always keeps their own note.
	if own, _, _ := repo.Get(owner, id); own.Note != "grandma's secret" {
		t.Errorf("owner lost their note: %q", own.Note)
	}

	// Re-sharing is an update, not a new grant.
	if created, err := repo.ShareRecipe(owner, id, viewer, SharePermRead); err != nil || created {
		t.Fatalf("re-share: created=%v err=%v", created, err)
	}

	shared, _, err := repo.ListSharedWithMe(viewer, ListFilter{})
	if err != nil {
		t.Fatalf("ListSharedWithMe: %v", err)
	}
	var seen bool
	for _, s := range shared {
		if s.ID == id {
			seen = true
			if s.Note != "grandma's secret" {
				t.Errorf("list note = %q, want exposed", s.Note)
			}
		}
	}
	if !seen {
		t.Error("shared recipe missing from ListSharedWithMe")
	}
}

// TestRepoShareGuards covers ownership and self-share guards at the repo level.
func TestRepoShareGuards(t *testing.T) {
	repo, owner := newTestRepo(t)
	stranger := insertUser(t, repo.conn)

	id, _ := repo.Create(owner, sampleInput())

	// A non-owner cannot share someone else's recipe.
	if _, err := repo.ShareRecipe(stranger, id, owner, SharePermRead); err != ErrNotFound {
		t.Errorf("non-owner share = %v, want ErrNotFound", err)
	}
	// Self-share is rejected by the DB CHECK constraint.
	if _, err := repo.ShareRecipe(owner, id, owner, SharePermRead); err == nil {
		t.Error("self-share should error")
	}
	// Sharing a missing recipe → not found.
	if _, err := repo.ShareRecipe(owner, uuid.New(), stranger, SharePermRead); err != ErrNotFound {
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
	if created, err := repo.ShareNotebook(owner, viewer, SharePermRead); err != nil || !created {
		t.Fatalf("ShareNotebook: created=%v err=%v", created, err)
	}

	// A recipe created AFTER the grant is included.
	second, _ := repo.Create(owner, sampleInput())
	for _, rid := range []uuid.UUID{first, second} {
		if _, perm, found, err := repo.GetSharedRecipe(viewer, rid); err != nil || !found || perm != SharePermRead {
			t.Fatalf("notebook access %s: found=%v perm=%q err=%v", rid, found, perm, err)
		}
	}

	// A recipe-level edit grant must win over the notebook read grant.
	if _, err := repo.ShareRecipe(owner, first, viewer, SharePermEdit); err != nil {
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

// A family reads the recipes and collections of its members; editing takes a user share.
func TestFamilyGrantIsReadOnly(t *testing.T) {
	repo, owner := newTestRepo(t)
	member := insertUser(t, repo.conn)
	familyIDs := []uuid.UUID{makeFamilyWith(t, repo, owner, member)}

	input := sampleInput()
	input.Status, input.FamilyIDs = StatusPublished, &familyIDs
	id, err := repo.Create(owner, input)
	if err != nil {
		t.Fatalf("Create: %v", err)
	}
	colID, err := repo.CreateCollection(owner, CollectionInput{Name: "Tarts " + uuid.NewString()[:8], FamilyIDs: &familyIDs})
	if err != nil {
		t.Fatalf("CreateCollection: %v", err)
	}
	patch := RecipePatch{}
	patch.Title.Present, patch.Title.Value = true, "Less sugar"

	check := func(want string, wantErr error) {
		t.Helper()
		if _, perm, found, err := repo.GetSharedRecipe(member, id); err != nil || !found || perm != want {
			t.Errorf("recipe permission = %q (found %v, %v), want %q", perm, found, err, want)
		}
		if col, found, err := repo.GetCollection(member, colID); err != nil || !found || col.Permission != want {
			t.Errorf("collection permission = %q (found %v, %v), want %q", col.Permission, found, err, want)
		}
		if err := repo.PatchShared(member, id, patch); !errors.Is(err, wantErr) {
			t.Errorf("PatchShared = %v, want %v", err, wantErr)
		}
	}
	check(SharePermRead, ErrShareForbidden)

	// The strongest grant wins.
	if _, err := repo.ShareNotebook(owner, member, SharePermEdit); err != nil {
		t.Fatalf("ShareNotebook: %v", err)
	}
	if _, err := repo.ShareCollection(owner, colID, member, SharePermEdit); err != nil {
		t.Fatalf("ShareCollection: %v", err)
	}
	check(SharePermEdit, nil)
}
