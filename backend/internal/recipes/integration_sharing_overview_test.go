package recipes

import (
	"testing"
)

// TestSharingOverview exercises the recipient-axis supervision view: an owner sharing one
// recipe (read) and their whole notebook (edit) with the same user rolls up into a single
// recipient row with the strongest permission and the notebook flag; the drill-down lists
// the directly-shared recipe but not the notebook-only ones.
func TestSharingOverview(t *testing.T) {
	repo, owner := newTestRepo(t)
	viewer := insertUser(t, repo.conn)

	shared, err := repo.Create(owner, sampleInput())
	if err != nil {
		t.Fatalf("Create shared: %v", err)
	}
	// A second recipe reached ONLY via the notebook grant — must not appear in Recipes.
	if _, err := repo.Create(owner, sampleInput()); err != nil {
		t.Fatalf("Create notebook-only: %v", err)
	}

	if _, err := repo.ShareRecipe(owner, shared, viewer, SharePermRead); err != nil {
		t.Fatalf("ShareRecipe: %v", err)
	}
	if _, err := repo.ShareNotebook(owner, viewer, SharePermEdit); err != nil {
		t.Fatalf("ShareNotebook: %v", err)
	}

	ov, err := repo.SharingOverview(owner)
	if err != nil {
		t.Fatalf("SharingOverview: %v", err)
	}
	if len(ov.Recipients) != 1 {
		t.Fatalf("recipients = %d, want 1", len(ov.Recipients))
	}
	rcp := ov.Recipients[0]
	if rcp.UserID != viewer {
		t.Errorf("recipient = %v, want %v", rcp.UserID, viewer)
	}
	if rcp.RecipeCount != 1 {
		t.Errorf("recipeCount = %d, want 1 (direct grant only)", rcp.RecipeCount)
	}
	if !rcp.NotebookShared {
		t.Error("notebookShared = false, want true")
	}
	// Strongest of read (recipe) and edit (notebook) is edit.
	if rcp.Permission != SharePermEdit {
		t.Errorf("permission = %q, want %q", rcp.Permission, SharePermEdit)
	}

	detail, err := repo.SharingWithUser(owner, viewer)
	if err != nil {
		t.Fatalf("SharingWithUser: %v", err)
	}
	if !detail.NotebookShared || detail.NotebookPermission != SharePermEdit {
		t.Errorf("detail notebook = %v/%q", detail.NotebookShared, detail.NotebookPermission)
	}
	if len(detail.Recipes) != 1 || detail.Recipes[0].ID != shared {
		t.Errorf("detail recipes = %+v, want only the directly-shared one", detail.Recipes)
	}
	if detail.Recipes[0].Permission != SharePermRead {
		t.Errorf("detail recipe permission = %q, want read", detail.Recipes[0].Permission)
	}
}
