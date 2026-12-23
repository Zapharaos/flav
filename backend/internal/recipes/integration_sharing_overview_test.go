package recipes

import (
	"testing"

	"github.com/google/uuid"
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

// TestSharingOverviewPlanning checks that a family or a person reached only through a meal
// plan, a shopping list or a wish shows up, and that archived entities do not count.
func TestSharingOverviewPlanning(t *testing.T) {
	repo, owner := newTestRepo(t)
	viewer := insertUser(t, repo.conn)
	fam := makeFamilyWith(t, repo, owner, viewer)

	exec := func(query string, args ...any) {
		t.Helper()
		if _, err := repo.conn.Exec(query, args...); err != nil {
			t.Fatalf("%s: %v", query, err)
		}
	}
	plan, old, list, wish := uuid.New(), uuid.New(), uuid.New(), uuid.New()
	exec(`INSERT INTO meal_plans (id, user_id, name, updated_at) VALUES ($1, $2, 'Week', now())`, plan, owner)
	exec(`INSERT INTO meal_plans (id, user_id, name, updated_at, archived_at) VALUES ($1, $2, 'Old', now(), now())`, old, owner)
	exec(`INSERT INTO shopping_lists (id, user_id, name, updated_at) VALUES ($1, $2, 'Market', now())`, list, owner)
	exec(`INSERT INTO wishes (id, user_id, label, updated_at) VALUES ($1, $2, 'Pizza', now())`, wish, owner)
	for _, p := range []uuid.UUID{plan, old} {
		exec(`INSERT INTO meal_plan_family_shares (id, meal_plan_id, family_group_id, created_at) VALUES ($1, $2, $3, now())`, uuid.New(), p, fam)
	}
	exec(`INSERT INTO shopping_list_family_shares (id, shopping_list_id, family_group_id, created_at) VALUES ($1, $2, $3, now())`, uuid.New(), list, fam)
	exec(`INSERT INTO wish_family_shares (id, wish_id, family_group_id, created_at) VALUES ($1, $2, $3, now())`, uuid.New(), wish, fam)
	exec(`INSERT INTO shopping_list_shares (shopping_list_id, owner_id, shared_with_id, permission, updated_at) VALUES ($1, $2, $3, 'edit', now())`, list, owner, viewer)

	ov, err := repo.SharingOverview(owner)
	if err != nil || len(ov.Families) != 1 || len(ov.Recipients) != 1 {
		t.Fatalf("overview = %+v, %v", ov, err)
	}
	if f := ov.Families[0]; f.MealPlanCount != 1 || f.ShoppingCount != 1 || f.WishCount != 1 || f.RecipeCount != 0 {
		t.Errorf("family = %+v", f)
	}
	if u := ov.Recipients[0]; u.ShoppingCount != 1 || u.MealPlanCount != 0 || u.Permission != SharePermEdit {
		t.Errorf("recipient = %+v", u)
	}

	fd, err := repo.SharingWithFamily(owner, fam)
	if err != nil || len(fd.MealPlans) != 1 || fd.MealPlans[0].ID != plan || len(fd.ShoppingLists) != 1 ||
		len(fd.Wishes) != 1 || fd.Wishes[0].Title != "Pizza" {
		t.Errorf("family detail = %+v, %v", fd, err)
	}
	ud, err := repo.SharingWithUser(owner, viewer)
	if err != nil || len(ud.ShoppingLists) != 1 || len(ud.MealPlans) != 0 {
		t.Errorf("user detail = %+v, %v", ud, err)
	}
}
