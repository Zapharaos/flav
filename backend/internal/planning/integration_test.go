package planning

import (
	"errors"
	"os"
	"testing"
	"time"

	"github.com/Zapharaos/flav/backend/internal/recipes"
	"github.com/Zapharaos/flav/backend/migrations"
	"github.com/google/uuid"
	"github.com/jmoiron/sqlx"
	_ "github.com/lib/pq"
)

// newTestRepo connects to the Postgres pointed to by FLAV_TEST_DB_DSN, ensures the
// schema is migrated and returns a planning repository plus a fresh user id. Tests
// skip cleanly when the DSN is not set. We deliberately do NOT truncate, so the suite
// is safe to run against a shared database in parallel with the other packages.
func newTestRepo(t *testing.T) (*PostgresRepository, *sqlx.DB, uuid.UUID) {
	t.Helper()
	dsn := os.Getenv("FLAV_TEST_DB_DSN")
	if dsn == "" {
		t.Skip("set FLAV_TEST_DB_DSN to run planning DB integration tests")
	}
	db, err := sqlx.Connect("postgres", dsn)
	if err != nil {
		t.Fatalf("connect: %v", err)
	}
	t.Cleanup(func() { _ = db.Close() })
	if err := migrations.Migrate(db.DB); err != nil {
		t.Fatalf("migrate: %v", err)
	}
	// The planning repo resolves recipe-entry access through recipes.R(); wire the global
	// singleton to a repository backed by the same DB so assertRecipeAccessible works.
	recipes.ReplaceGlobals(recipes.NewPostgresRepository(db))
	return &PostgresRepository{conn: db}, db, insertUser(t, db)
}

// shareRecipe grants sharedWith read access to a single recipe owned by owner, so the
// planning tests can reference a shared recipe from a meal-plan entry.
func shareRecipe(t *testing.T, db *sqlx.DB, owner, recipeID, sharedWith uuid.UUID) {
	t.Helper()
	rr := recipes.NewPostgresRepository(db)
	if _, err := rr.ShareRecipe(owner, recipeID, sharedWith, recipes.SharePermRead); err != nil {
		t.Fatalf("share recipe: %v", err)
	}
}

func insertUser(t *testing.T, db *sqlx.DB) uuid.UUID {
	t.Helper()
	id := uuid.New()
	db.MustExec(`INSERT INTO users (id, email, first_name, last_name, updated_at)
	             VALUES ($1, $2, 'T', 'U', now())`, id, id.String()+"@test.local")
	return id
}

// insertRecipe creates a minimal published recipe owned by userID and returns its id.
func insertRecipe(t *testing.T, db *sqlx.DB, userID uuid.UUID, title string) uuid.UUID {
	t.Helper()
	rr := recipes.NewPostgresRepository(db)
	in := recipes.RecipeInput{Title: title, Status: recipes.StatusPublished}
	in.Normalize()
	id, err := rr.Create(userID, in)
	if err != nil {
		t.Fatalf("create recipe: %v", err)
	}
	return id
}

func TestRepoMealPlanCRUDAndEntries(t *testing.T) {
	repo, db, owner := newTestRepo(t)

	id, err := repo.CreateMealPlan(owner, MealPlanInput{Name: "Week 1", Description: "spring"})
	if err != nil {
		t.Fatalf("CreateMealPlan: %v", err)
	}
	// Duplicate name (case-insensitive) is rejected.
	if _, err := repo.CreateMealPlan(owner, MealPlanInput{Name: "week 1"}); err != ErrMealPlanNameConflict {
		t.Errorf("duplicate name = %v, want ErrMealPlanNameConflict", err)
	}

	// A recipe entry (resolves title) + a free-text entry. Both undated → they keep
	// insertion order (by created_at).
	rid := insertRecipe(t, db, owner, "Ratatouille")
	if _, err := repo.AddMealPlanEntry(owner, id, MealPlanEntryInput{RecipeID: &rid}); err != nil {
		t.Fatalf("AddMealPlanEntry recipe: %v", err)
	}
	freeID, err := repo.AddMealPlanEntry(owner, id, MealPlanEntryInput{Label: "Leftovers"})
	if err != nil {
		t.Fatalf("AddMealPlanEntry free-text: %v", err)
	}

	detail, found, err := repo.GetMealPlan(owner, id)
	if err != nil || !found {
		t.Fatalf("GetMealPlan: found=%v err=%v", found, err)
	}
	if detail.Permission != permOwner || detail.EntryCount != 2 || len(detail.Entries) != 2 {
		t.Fatalf("detail = %+v", detail)
	}
	if detail.Entries[0].RecipeTitle != "Ratatouille" {
		t.Errorf("recipe title not resolved: %q", detail.Entries[0].RecipeTitle)
	}
	if detail.Entries[1].Label != "Leftovers" || detail.Entries[1].RecipeID != nil {
		t.Errorf("free-text entry = %+v", detail.Entries[1])
	}

	// A recipe entry must reference a recipe accessible to the plan owner: a foreign,
	// unshared recipe is rejected.
	stranger := insertUser(t, db)
	strangerRecipe := insertRecipe(t, db, stranger, "Not yours")
	if _, err := repo.AddMealPlanEntry(owner, id, MealPlanEntryInput{RecipeID: &strangerRecipe}); err != ErrMealPlanEntryNotFound {
		t.Errorf("foreign recipe entry = %v, want ErrMealPlanEntryNotFound", err)
	}

	// Update + remove entries.
	if err := repo.UpdateMealPlanEntry(owner, id, freeID, MealPlanEntryInput{Label: "Salad"}); err != nil {
		t.Fatalf("UpdateMealPlanEntry: %v", err)
	}
	if err := repo.RemoveMealPlanEntry(owner, id, freeID); err != nil {
		t.Fatalf("RemoveMealPlanEntry: %v", err)
	}
	if err := repo.RemoveMealPlanEntry(owner, id, freeID); err != ErrMealPlanEntryNotFound {
		t.Errorf("remove missing entry = %v, want ErrMealPlanEntryNotFound", err)
	}
	if d, _, _ := repo.GetMealPlan(owner, id); d.EntryCount != 1 {
		t.Errorf("entry count after remove = %d, want 1", d.EntryCount)
	}

	// Rename + delete.
	if err := repo.UpdateMealPlan(owner, id, MealPlanInput{Name: "Week One"}); err != nil {
		t.Fatalf("UpdateMealPlan: %v", err)
	}
	if err := repo.DeleteMealPlan(owner, id); err != nil {
		t.Fatalf("DeleteMealPlan: %v", err)
	}
	if err := repo.DeleteMealPlan(owner, id); err != ErrMealPlanNotFound {
		t.Errorf("delete missing = %v, want ErrMealPlanNotFound", err)
	}
}

// TestRepoMealPlanEntrySharedRecipeAndServings verifies a plan entry can reference a
// recipe shared with the owner (not just their own), that a nonexistent recipe is
// rejected, and that the per-entry servings override round-trips and clears on update.
func TestRepoMealPlanEntrySharedRecipeAndServings(t *testing.T) {
	repo, db, owner := newTestRepo(t)

	planID, err := repo.CreateMealPlan(owner, MealPlanInput{Name: "Shared week"})
	if err != nil {
		t.Fatalf("CreateMealPlan: %v", err)
	}

	// A recipe owned by someone else but shared with the owner is accepted, with a
	// servings override.
	other := insertUser(t, db)
	sharedRecipe := insertRecipe(t, db, other, "Shared curry")
	shareRecipe(t, db, other, sharedRecipe, owner)

	if _, err := repo.AddMealPlanEntry(owner, planID, MealPlanEntryInput{RecipeID: &sharedRecipe, Servings: intPtr(6)}); err != nil {
		t.Fatalf("AddMealPlanEntry shared recipe: %v", err)
	}

	detail, found, err := repo.GetMealPlan(owner, planID)
	if err != nil || !found {
		t.Fatalf("GetMealPlan: found=%v err=%v", found, err)
	}
	if len(detail.Entries) != 1 {
		t.Fatalf("entries = %+v", detail.Entries)
	}
	e := detail.Entries[0]
	if e.RecipeTitle != "Shared curry" {
		t.Errorf("shared recipe title not resolved: %q", e.RecipeTitle)
	}
	if e.Servings == nil || *e.Servings != 6 {
		t.Errorf("servings override = %v, want 6", e.Servings)
	}

	// A nonexistent recipe id is rejected.
	missing := uuid.New()
	if _, err := repo.AddMealPlanEntry(owner, planID, MealPlanEntryInput{RecipeID: &missing}); err != ErrMealPlanEntryNotFound {
		t.Errorf("missing recipe entry = %v, want ErrMealPlanEntryNotFound", err)
	}

	// A full update with a nil Servings clears the override.
	if err := repo.UpdateMealPlanEntry(owner, planID, e.ID, MealPlanEntryInput{RecipeID: &sharedRecipe}); err != nil {
		t.Fatalf("UpdateMealPlanEntry clear servings: %v", err)
	}
	d2, _, _ := repo.GetMealPlan(owner, planID)
	if d2.Entries[0].Servings != nil {
		t.Errorf("servings after clear = %v, want nil", d2.Entries[0].Servings)
	}
}

// TestRepoLastCookedByRecipe verifies the novelty signal: only entries marked cooked
// count, the most recent date wins, and never-cooked recipes are absent from the map.
func TestRepoLastCookedByRecipe(t *testing.T) {
	repo, db, owner := newTestRepo(t)

	planID, err := repo.CreateMealPlan(owner, MealPlanInput{Name: "Cooking log"})
	if err != nil {
		t.Fatalf("CreateMealPlan: %v", err)
	}
	cooked := insertRecipe(t, db, owner, "Cooked dish")
	neverCooked := insertRecipe(t, db, owner, "Fresh dish")

	older := time.Date(2026, 6, 1, 18, 0, 0, 0, time.UTC)
	newer := time.Date(2026, 7, 1, 18, 0, 0, 0, time.UTC)

	// Two cooked entries for the same recipe (older + newer) → the newer date wins.
	e1, err := repo.AddMealPlanEntry(owner, planID, MealPlanEntryInput{RecipeID: &cooked, ScheduledAt: &older})
	if err != nil {
		t.Fatalf("AddMealPlanEntry older: %v", err)
	}
	e2, err := repo.AddMealPlanEntry(owner, planID, MealPlanEntryInput{RecipeID: &cooked, ScheduledAt: &newer})
	if err != nil {
		t.Fatalf("AddMealPlanEntry newer: %v", err)
	}
	yes := true
	if err := repo.PatchMealPlanEntry(owner, planID, e1, MealPlanEntryPatch{Cooked: &yes}); err != nil {
		t.Fatalf("Patch cooked e1: %v", err)
	}
	if err := repo.PatchMealPlanEntry(owner, planID, e2, MealPlanEntryPatch{Cooked: &yes}); err != nil {
		t.Fatalf("Patch cooked e2: %v", err)
	}
	// An uncooked entry for the never-cooked recipe must NOT count.
	if _, err := repo.AddMealPlanEntry(owner, planID, MealPlanEntryInput{RecipeID: &neverCooked, ScheduledAt: &newer}); err != nil {
		t.Fatalf("AddMealPlanEntry uncooked: %v", err)
	}

	got, err := repo.LastCookedByRecipe(owner, []uuid.UUID{cooked, neverCooked})
	if err != nil {
		t.Fatalf("LastCookedByRecipe: %v", err)
	}
	if _, ok := got[neverCooked]; ok {
		t.Errorf("never-cooked recipe should be absent from the map")
	}
	last, ok := got[cooked]
	if !ok {
		t.Fatalf("cooked recipe missing from the map")
	}
	if !last.Equal(newer) {
		t.Errorf("last cooked = %v, want %v (most recent)", last, newer)
	}

	// A different user sees nothing (scoped to their own plans).
	stranger := insertUser(t, db)
	if m, err := repo.LastCookedByRecipe(stranger, []uuid.UUID{cooked}); err != nil || len(m) != 0 {
		t.Errorf("stranger last-cooked = %v err=%v, want empty", m, err)
	}
	// Empty ids → empty map, no query.
	// Cooked outside any plan: recorded now, for this user only, and only with access.
	if err := repo.MarkRecipeCooked(owner, neverCooked); err != nil {
		t.Fatalf("MarkRecipeCooked: %v", err)
	}
	if m, err := repo.LastCookedByRecipe(owner, []uuid.UUID{neverCooked}); err != nil || time.Since(m[neverCooked]) > time.Minute {
		t.Errorf("after MarkRecipeCooked: %v %v", m, err)
	}
	if err := repo.MarkRecipeCooked(stranger, neverCooked); !errors.Is(err, recipes.ErrNotFound) {
		t.Errorf("MarkRecipeCooked by a stranger = %v, want ErrNotFound", err)
	}
	if m, err := repo.LastCookedByRecipe(owner, nil); err != nil || len(m) != 0 {
		t.Errorf("empty ids = %v err=%v, want empty", m, err)
	}
}

// TestRepoMealPlanEntryOrdering verifies entries order by scheduled_at (dated first,
// chronologically), with undated entries last (by created_at) — no manual position.
func TestRepoMealPlanEntryOrdering(t *testing.T) {
	repo, _, owner := newTestRepo(t)

	id, err := repo.CreateMealPlan(owner, MealPlanInput{Name: "Ordering " + uuid.NewString()})
	if err != nil {
		t.Fatalf("CreateMealPlan: %v", err)
	}

	later := time.Now().Add(48 * time.Hour)
	sooner := time.Now().Add(24 * time.Hour)

	// Insert out of chronological order, plus one undated entry first.
	if _, err := repo.AddMealPlanEntry(owner, id, MealPlanEntryInput{Label: "undated"}); err != nil {
		t.Fatalf("add undated: %v", err)
	}
	if _, err := repo.AddMealPlanEntry(owner, id, MealPlanEntryInput{Label: "later", ScheduledAt: &later}); err != nil {
		t.Fatalf("add later: %v", err)
	}
	if _, err := repo.AddMealPlanEntry(owner, id, MealPlanEntryInput{Label: "sooner", ScheduledAt: &sooner}); err != nil {
		t.Fatalf("add sooner: %v", err)
	}

	d, _, _ := repo.GetMealPlan(owner, id)
	got := []string{d.Entries[0].Label, d.Entries[1].Label, d.Entries[2].Label}
	want := []string{"sooner", "later", "undated"}
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("entry order = %v, want %v", got, want)
		}
	}
}

// TestRepoMealPlanArchiveAndEntryStatus covers archiving/restoring a plan (with the
// active/archived listing split and the freed name), plus the per-entry cooked
// checkbox and scheduled_at status.
func TestRepoMealPlanArchiveAndEntryStatus(t *testing.T) {
	repo, db, owner := newTestRepo(t)

	id, err := repo.CreateMealPlan(owner, MealPlanInput{Name: "Archivable " + uuid.NewString()})
	if err != nil {
		t.Fatalf("CreateMealPlan: %v", err)
	}

	// Entry created with a schedule; cooked defaults false.
	when := time.Now().Add(24 * time.Hour)
	entryID, err := repo.AddMealPlanEntry(owner, id, MealPlanEntryInput{Label: "Dinner", ScheduledAt: &when})
	if err != nil {
		t.Fatalf("AddMealPlanEntry: %v", err)
	}
	d, _, _ := repo.GetMealPlan(owner, id)
	if len(d.Entries) != 1 || d.Entries[0].Cooked || d.Entries[0].ScheduledAt == nil {
		t.Fatalf("entry after create = %+v", d.Entries)
	}

	// Patch: tick cooked; scheduled_at stays (nil field = unchanged).
	if err := repo.PatchMealPlanEntry(owner, id, entryID, MealPlanEntryPatch{Cooked: bp(true)}); err != nil {
		t.Fatalf("PatchMealPlanEntry: %v", err)
	}
	d, _, _ = repo.GetMealPlan(owner, id)
	if !d.Entries[0].Cooked || d.Entries[0].ScheduledAt == nil {
		t.Errorf("entry after cooked patch = %+v", d.Entries[0])
	}

	// A structural update preserves cooked and can clear the schedule (nil = clear).
	if err := repo.UpdateMealPlanEntry(owner, id, entryID, MealPlanEntryInput{Label: "Dinner", ScheduledAt: nil}); err != nil {
		t.Fatalf("UpdateMealPlanEntry: %v", err)
	}
	d, _, _ = repo.GetMealPlan(owner, id)
	if !d.Entries[0].Cooked || d.Entries[0].ScheduledAt != nil {
		t.Errorf("entry after structural update = %+v (want cooked kept, schedule cleared)", d.Entries[0])
	}

	// Archive: drops out of the active listing, appears in the archived one.
	if err := repo.SetMealPlanArchived(owner, id, true); err != nil {
		t.Fatalf("SetMealPlanArchived: %v", err)
	}
	if active, _ := repo.ListMealPlans(owner, MealPlanListFilter{Archived: false}); containsPlan(active, id) {
		t.Error("archived plan still in active listing")
	}
	if arch, _ := repo.ListMealPlans(owner, MealPlanListFilter{Archived: true}); !containsPlan(arch, id) {
		t.Error("archived plan missing from archived listing")
	}
	d, found, _ := repo.GetMealPlan(owner, id)
	if !found || d.ArchivedAt == nil {
		t.Errorf("archived plan detail: found=%v archivedAt=%v", found, d.ArchivedAt)
	}

	// The name is freed while archived: an active plan can reuse it.
	reuse, err := repo.CreateMealPlan(owner, MealPlanInput{Name: d.Name})
	if err != nil {
		t.Fatalf("reuse archived name: %v", err)
	}
	// Restoring the archived plan now collides with that active same-name plan.
	if err := repo.SetMealPlanArchived(owner, id, false); err != ErrMealPlanNameConflict {
		t.Errorf("restore into name clash = %v, want ErrMealPlanNameConflict", err)
	}
	// Free the name, then restore succeeds.
	if err := repo.DeleteMealPlan(owner, reuse); err != nil {
		t.Fatalf("DeleteMealPlan reuse: %v", err)
	}
	if err := repo.SetMealPlanArchived(owner, id, false); err != nil {
		t.Fatalf("restore: %v", err)
	}
	if d, _, _ := repo.GetMealPlan(owner, id); d.ArchivedAt != nil {
		t.Errorf("restored plan still archived: %v", d.ArchivedAt)
	}

	_ = db
}

func containsPlan(plans []MealPlan, id uuid.UUID) bool {
	for _, p := range plans {
		if p.ID == id {
			return true
		}
	}
	return false
}

func TestRepoMealPlanSharing(t *testing.T) {
	repo, db, owner := newTestRepo(t)
	viewer := insertUser(t, db)

	id, _ := repo.CreateMealPlan(owner, MealPlanInput{Name: "Shared plan"})

	// Not shared → no access, and an edit attempt is a not-found (no leak).
	if _, found, _ := repo.GetMealPlan(viewer, id); found {
		t.Fatal("plan accessible before share")
	}
	if _, err := repo.AddMealPlanEntry(viewer, id, MealPlanEntryInput{Label: "x"}); err != ErrMealPlanNotFound {
		t.Errorf("pre-share add = %v, want ErrMealPlanNotFound", err)
	}

	// Share read-only → created; viewer can read but not mutate.
	if created, err := repo.ShareMealPlan(owner, id, viewer, recipes.SharePermRead); err != nil || !created {
		t.Fatalf("ShareMealPlan: created=%v err=%v", created, err)
	}
	d, found, err := repo.GetMealPlan(viewer, id)
	if err != nil || !found || d.Permission != recipes.SharePermRead || d.OwnerEmail == "" {
		t.Fatalf("shared read: found=%v perm=%q owner=%q err=%v", found, d.Permission, d.OwnerEmail, err)
	}
	if _, err := repo.AddMealPlanEntry(viewer, id, MealPlanEntryInput{Label: "x"}); err != ErrForbidden {
		t.Errorf("read-only add = %v, want ErrForbidden", err)
	}

	// Shared listing shows it.
	if shared, err := repo.ListMealPlans(viewer, MealPlanListFilter{Sources: []string{recipes.SourceShared}}); err != nil || len(shared) != 1 || shared[0].Permission != recipes.SharePermRead {
		t.Fatalf("ListMealPlans(shared): %+v err=%v", shared, err)
	}
	// Owner-side share listing.
	if shares, err := repo.ListMealPlanShares(owner, id); err != nil || len(shares) != 1 || shares[0].SharedWithID != viewer {
		t.Fatalf("ListMealPlanShares: %+v err=%v", shares, err)
	}

	// Upgrade to edit (re-share → created == false); now the viewer can add an entry.
	if created, err := repo.ShareMealPlan(owner, id, viewer, recipes.SharePermEdit); err != nil || created {
		t.Fatalf("re-share edit: created=%v err=%v", created, err)
	}
	if _, err := repo.AddMealPlanEntry(viewer, id, MealPlanEntryInput{Label: "collab entry"}); err != nil {
		t.Fatalf("edit add: %v", err)
	}

	// A non-owner cannot share.
	if _, err := repo.ShareMealPlan(viewer, id, owner, recipes.SharePermRead); err != ErrMealPlanNotFound {
		t.Errorf("non-owner share = %v, want ErrMealPlanNotFound", err)
	}

	// Revoke → access gone.
	if err := repo.UnshareMealPlan(owner, id, viewer); err != nil {
		t.Fatalf("UnshareMealPlan: %v", err)
	}
	if _, found, _ := repo.GetMealPlan(viewer, id); found {
		t.Error("plan accessible after revoke")
	}
}

func TestRepoShoppingListCRUDAndItems(t *testing.T) {
	repo, _, owner := newTestRepo(t)

	id, err := repo.CreateShoppingList(owner, ShoppingListInput{Name: "Groceries"})
	if err != nil {
		t.Fatalf("CreateShoppingList: %v", err)
	}
	if _, err := repo.CreateShoppingList(owner, ShoppingListInput{Name: "groceries"}); err != ErrShoppingListNameConflict {
		t.Errorf("duplicate name = %v, want ErrShoppingListNameConflict", err)
	}

	// Add a single item + a bulk batch (generation building block).
	itemID, err := repo.AddShoppingListItem(owner, id, ShoppingListItemInput{Name: "Milk", Unit: "L", Quantity: fp(2)})
	if err != nil {
		t.Fatalf("AddShoppingListItem: %v", err)
	}
	n, err := repo.AddShoppingListItems(owner, id, []ShoppingListItemInput{
		{Name: "Eggs", Position: 1}, {Name: "Flour", Unit: "g", Quantity: fp(500), Position: 2},
	})
	if err != nil || n != 2 {
		t.Fatalf("AddShoppingListItems: n=%d err=%v", n, err)
	}

	d, found, err := repo.GetShoppingList(owner, id)
	if err != nil || !found || d.ItemCount != 3 || len(d.Items) != 3 {
		t.Fatalf("GetShoppingList: found=%v count=%d err=%v", found, d.ItemCount, err)
	}

	// Toggle checked via partial patch.
	if err := repo.UpdateShoppingListItem(owner, id, itemID, ShoppingListItemPatch{Checked: bp(true)}); err != nil {
		t.Fatalf("UpdateShoppingListItem: %v", err)
	}
	d, _, _ = repo.GetShoppingList(owner, id)
	var checked bool
	for _, it := range d.Items {
		if it.ID == itemID {
			checked = it.Checked
		}
	}
	if !checked {
		t.Error("item not checked after patch")
	}

	// Remove.
	if err := repo.RemoveShoppingListItem(owner, id, itemID); err != nil {
		t.Fatalf("RemoveShoppingListItem: %v", err)
	}
	if err := repo.RemoveShoppingListItem(owner, id, itemID); err != ErrShoppingItemNotFound {
		t.Errorf("remove missing = %v, want ErrShoppingItemNotFound", err)
	}

	if err := repo.DeleteShoppingList(owner, id); err != nil {
		t.Fatalf("DeleteShoppingList: %v", err)
	}
}

// TestRepoShoppingListArchive covers archiving/restoring a list, the active/archived
// listing split and the freed unique name.
func TestRepoShoppingListArchive(t *testing.T) {
	repo, _, owner := newTestRepo(t)

	id, err := repo.CreateShoppingList(owner, ShoppingListInput{Name: "Archivable " + uuid.NewString()})
	if err != nil {
		t.Fatalf("CreateShoppingList: %v", err)
	}
	name := func() string { d, _, _ := repo.GetShoppingList(owner, id); return d.Name }()

	if err := repo.SetShoppingListArchived(owner, id, true); err != nil {
		t.Fatalf("SetShoppingListArchived: %v", err)
	}
	if active, _ := repo.ListShoppingLists(owner, ShoppingListListFilter{Archived: false}); containsList(active, id) {
		t.Error("archived list still in active listing")
	}
	if arch, _ := repo.ListShoppingLists(owner, ShoppingListListFilter{Archived: true}); !containsList(arch, id) {
		t.Error("archived list missing from archived listing")
	}

	// Name freed while archived → reusable.
	reuse, err := repo.CreateShoppingList(owner, ShoppingListInput{Name: name})
	if err != nil {
		t.Fatalf("reuse archived name: %v", err)
	}
	if err := repo.SetShoppingListArchived(owner, id, false); err != ErrShoppingListNameConflict {
		t.Errorf("restore into name clash = %v, want ErrShoppingListNameConflict", err)
	}
	if err := repo.DeleteShoppingList(owner, reuse); err != nil {
		t.Fatalf("DeleteShoppingList reuse: %v", err)
	}
	if err := repo.SetShoppingListArchived(owner, id, false); err != nil {
		t.Fatalf("restore: %v", err)
	}
	if d, _, _ := repo.GetShoppingList(owner, id); d.ArchivedAt != nil {
		t.Errorf("restored list still archived: %v", d.ArchivedAt)
	}
}

func containsList(lists []ShoppingList, id uuid.UUID) bool {
	for _, l := range lists {
		if l.ID == id {
			return true
		}
	}
	return false
}

func TestRepoShoppingListSharing(t *testing.T) {
	repo, db, owner := newTestRepo(t)
	viewer := insertUser(t, db)

	id, _ := repo.CreateShoppingList(owner, ShoppingListInput{Name: "Shared groceries"})
	itemID, _ := repo.AddShoppingListItem(owner, id, ShoppingListItemInput{Name: "Bread"})

	// Read grant: viewer sees it but cannot check the item off.
	if created, err := repo.ShareShoppingList(owner, id, viewer, recipes.SharePermRead); err != nil || !created {
		t.Fatalf("ShareShoppingList: created=%v err=%v", created, err)
	}
	if _, found, _ := repo.GetShoppingList(viewer, id); !found {
		t.Fatal("shared list not visible to read recipient")
	}
	if err := repo.UpdateShoppingListItem(viewer, id, itemID, ShoppingListItemPatch{Checked: bp(true)}); err != ErrForbidden {
		t.Errorf("read-only check = %v, want ErrForbidden", err)
	}

	// Upgrade to edit: the spouse can now check items off (the core use case).
	if _, err := repo.ShareShoppingList(owner, id, viewer, recipes.SharePermEdit); err != nil {
		t.Fatalf("re-share edit: %v", err)
	}
	if err := repo.UpdateShoppingListItem(viewer, id, itemID, ShoppingListItemPatch{Checked: bp(true)}); err != nil {
		t.Fatalf("edit check: %v", err)
	}
	if _, err := repo.AddShoppingListItem(viewer, id, ShoppingListItemInput{Name: "Butter"}); err != nil {
		t.Fatalf("edit add: %v", err)
	}

	if shared, err := repo.ListShoppingLists(viewer, ShoppingListListFilter{Sources: []string{recipes.SourceShared}}); err != nil || len(shared) != 1 {
		t.Fatalf("ListShoppingLists(shared): %+v err=%v", shared, err)
	}

	if err := repo.UnshareShoppingList(owner, id, viewer); err != nil {
		t.Fatalf("UnshareShoppingList: %v", err)
	}
	if _, found, _ := repo.GetShoppingList(viewer, id); found {
		t.Error("list accessible after revoke")
	}
}

// insertIngredient adds a shared-library ingredient directly and returns its id, for use
// as a source key on generated shopping-list items.
func insertIngredient(t *testing.T, db *sqlx.DB, name string) uuid.UUID {
	t.Helper()
	id := uuid.New()
	db.MustExec(`INSERT INTO ingredients (id, name, updated_at) VALUES ($1, $2, now())`, id, name)
	return id
}

// TestRepoShoppingItemSourceAndAggregation verifies that generated items persist their
// source (ingredient id + recipe id/title) and that GetShoppingList derives both views:
// the same ingredient across two recipes aggregates to a single summed line while
// GroupByRecipe keeps one group per recipe.
func TestRepoShoppingItemSourceAndAggregation(t *testing.T) {
	repo, db, owner := newTestRepo(t)

	listID, err := repo.CreateShoppingList(owner, ShoppingListInput{Name: "From plan"})
	if err != nil {
		t.Fatalf("CreateShoppingList: %v", err)
	}

	courgette := insertIngredient(t, db, "Courgette "+uuid.NewString())
	rA := insertRecipe(t, db, owner, "Ratatouille "+uuid.NewString())
	rB := insertRecipe(t, db, owner, "Gratin "+uuid.NewString())

	rAID, rBID, ingID := rA, rB, courgette
	n, err := repo.AddShoppingListItems(owner, listID, []ShoppingListItemInput{
		{Name: "Courgette", Quantity: fp(400), Unit: "g", IngredientID: &ingID, SourceRecipeID: &rAID, SourceRecipeTitle: "Ratatouille"},
		{Name: "Courgette", Quantity: fp(600), Unit: "g", IngredientID: &ingID, SourceRecipeID: &rBID, SourceRecipeTitle: "Gratin"},
	})
	if err != nil || n != 2 {
		t.Fatalf("AddShoppingListItems: n=%d err=%v", n, err)
	}

	d, found, err := repo.GetShoppingList(owner, listID)
	if err != nil || !found {
		t.Fatalf("GetShoppingList: found=%v err=%v", found, err)
	}

	// Source columns round-trip.
	for _, it := range d.Items {
		if it.IngredientID == nil || *it.IngredientID != courgette || it.SourceRecipeID == nil || it.SourceRecipeTitle == "" {
			t.Fatalf("item source not persisted: %+v", it)
		}
	}

	// Aggregated by ingredient: one 1 kg line with two sources.
	if len(d.ByIngredient) != 1 {
		t.Fatalf("ByIngredient = %d groups, want 1", len(d.ByIngredient))
	}
	agg := d.ByIngredient[0]
	if agg.Quantity == nil || *agg.Quantity != 1 || agg.Unit != "kg" || len(agg.Sources) != 2 {
		t.Errorf("aggregated group = %+v, want 1 kg with 2 sources", agg)
	}

	// Grouped by recipe: two groups.
	if len(d.ByRecipe) != 2 {
		t.Errorf("ByRecipe = %d groups, want 2", len(d.ByRecipe))
	}

	// Removing a whole recipe drops only its items.
	removed, err := repo.RemoveShoppingListItemsByRecipe(owner, listID, rA)
	if err != nil || removed != 1 {
		t.Fatalf("RemoveShoppingListItemsByRecipe: removed=%d err=%v", removed, err)
	}
	d, _, _ = repo.GetShoppingList(owner, listID)
	if len(d.Items) != 1 || d.Items[0].SourceRecipeID == nil || *d.Items[0].SourceRecipeID != rB {
		t.Fatalf("after removal, items = %+v, want only recipe B's", d.Items)
	}
	// A single remaining recipe no longer aggregates: one standalone line of 600 g.
	if len(d.ByIngredient) != 1 || d.ByIngredient[0].Quantity == nil || *d.ByIngredient[0].Quantity != 600 {
		t.Errorf("ByIngredient after removal = %+v, want single 600 g line", d.ByIngredient)
	}
}

func TestRepoUpcomingEntries(t *testing.T) {
	repo, db, owner := newTestRepo(t)

	planID, err := repo.CreateMealPlan(owner, MealPlanInput{Name: "Upcoming " + uuid.NewString()})
	if err != nil {
		t.Fatalf("CreateMealPlan: %v", err)
	}
	rid := insertRecipe(t, db, owner, "Soup "+uuid.NewString())

	future := time.Now().Add(48 * time.Hour)
	nearer := time.Now().Add(24 * time.Hour)
	past := time.Now().Add(-24 * time.Hour)

	// A near future entry, a farther future entry, a past entry, a future-but-cooked
	// entry, and an undated entry. Only the two uncooked future ones should surface,
	// nearest first.
	nearID, err := repo.AddMealPlanEntry(owner, planID, MealPlanEntryInput{RecipeID: &rid, ScheduledAt: &nearer})
	if err != nil {
		t.Fatalf("add near: %v", err)
	}
	if _, err := repo.AddMealPlanEntry(owner, planID, MealPlanEntryInput{Label: "Later", ScheduledAt: &future}); err != nil {
		t.Fatalf("add far: %v", err)
	}
	if _, err := repo.AddMealPlanEntry(owner, planID, MealPlanEntryInput{Label: "Yesterday", ScheduledAt: &past}); err != nil {
		t.Fatalf("add past: %v", err)
	}
	cookedID, err := repo.AddMealPlanEntry(owner, planID, MealPlanEntryInput{Label: "Done", ScheduledAt: &future})
	if err != nil {
		t.Fatalf("add cooked: %v", err)
	}
	if err := repo.PatchMealPlanEntry(owner, planID, cookedID, MealPlanEntryPatch{Cooked: bp(true)}); err != nil {
		t.Fatalf("mark cooked: %v", err)
	}
	if _, err := repo.AddMealPlanEntry(owner, planID, MealPlanEntryInput{Label: "Someday"}); err != nil {
		t.Fatalf("add undated: %v", err)
	}

	entries, err := repo.UpcomingEntries(owner, 10)
	if err != nil {
		t.Fatalf("UpcomingEntries: %v", err)
	}
	if len(entries) != 2 {
		t.Fatalf("UpcomingEntries = %d, want 2 (uncooked future only): %+v", len(entries), entries)
	}
	// Nearest first, and the recipe title/accessibility resolved.
	if entries[0].EntryID != nearID {
		t.Errorf("first entry = %v, want nearest %v", entries[0].EntryID, nearID)
	}
	if !entries[0].RecipeAccessible || entries[0].RecipeTitle == "" {
		t.Errorf("first entry should carry an accessible recipe title, got %+v", entries[0])
	}
	if entries[1].ScheduledAt.Before(entries[0].ScheduledAt) {
		t.Errorf("entries not ordered ascending: %v then %v", entries[0].ScheduledAt, entries[1].ScheduledAt)
	}

	// The limit is honored.
	limited, err := repo.UpcomingEntries(owner, 1)
	if err != nil || len(limited) != 1 || limited[0].EntryID != nearID {
		t.Fatalf("UpcomingEntries limit=1 = %+v (err %v), want just the nearest", limited, err)
	}
}

func fp(f float64) *float64 { return &f }
func bp(b bool) *bool       { return &b }

// makeFamilyWithGrant puts owner and member in a fresh family group and grants the given
// meal plan and shopping list to it. Returns the group id.
func makeFamilyWithGrant(t *testing.T, db *sqlx.DB, owner, member, planID, listID uuid.UUID) uuid.UUID {
	t.Helper()
	groupID := uuid.New()
	db.MustExec(`INSERT INTO family_groups (id, name, updated_at, created_at)
	             VALUES ($1, $2, now(), now())`, groupID, "fam-"+groupID.String()[:8])
	for _, u := range []uuid.UUID{owner, member} {
		db.MustExec(`INSERT INTO family_members (id, family_group_id, user_id, role, joined_at, created_at)
		             VALUES ($1, $2, $3, 'member', now(), now())`, uuid.New(), groupID, u)
	}
	db.MustExec(`INSERT INTO meal_plan_family_shares (id, meal_plan_id, family_group_id, created_at)
	             VALUES ($1, $2, $3, now())`, uuid.New(), planID, groupID)
	db.MustExec(`INSERT INTO shopping_list_family_shares (id, shopping_list_id, family_group_id, created_at)
	             VALUES ($1, $2, $3, now())`, uuid.New(), listID, groupID)
	return groupID
}

// TestFamilyGrantIsNotDowngradedByReadShare pins the rule that grants only ever ADD
// access: a read-only user share must not strip the edit permission the actor already
// holds through a family grant. The access CASE used to test the user share first and
// silently downgraded family members to read-only.
func TestFamilyGrantIsNotDowngradedByReadShare(t *testing.T) {
	repo, db, owner := newTestRepo(t)
	member := insertUser(t, db)

	planID, err := repo.CreateMealPlan(owner, MealPlanInput{Name: "Downgrade plan " + uuid.NewString()[:8]})
	if err != nil {
		t.Fatalf("CreateMealPlan: %v", err)
	}
	listID, err := repo.CreateShoppingList(owner, ShoppingListInput{Name: "Downgrade list " + uuid.NewString()[:8]})
	if err != nil {
		t.Fatalf("CreateShoppingList: %v", err)
	}
	makeFamilyWithGrant(t, db, owner, member, planID, listID)

	// Family grant alone → edit.
	if _, perm, found, err := repo.mealPlanAccess(member, planID); err != nil || !found || perm != recipes.SharePermEdit {
		t.Fatalf("family-only meal plan: perm=%q found=%v err=%v, want edit", perm, found, err)
	}
	if _, perm, found, err := repo.shoppingListAccess(member, listID); err != nil || !found || perm != recipes.SharePermEdit {
		t.Fatalf("family-only shopping list: perm=%q found=%v err=%v, want edit", perm, found, err)
	}

	// Adding a READ user share on top must not take the edit away.
	if _, err := repo.ShareMealPlan(owner, planID, member, recipes.SharePermRead); err != nil {
		t.Fatalf("ShareMealPlan read: %v", err)
	}
	if _, err := repo.ShareShoppingList(owner, listID, member, recipes.SharePermRead); err != nil {
		t.Fatalf("ShareShoppingList read: %v", err)
	}

	if _, perm, _, err := repo.mealPlanAccess(member, planID); err != nil || perm != recipes.SharePermEdit {
		t.Errorf("meal plan after read share: perm=%q err=%v, want edit (read share must not downgrade family grant)", perm, err)
	}
	if _, perm, _, err := repo.shoppingListAccess(member, listID); err != nil || perm != recipes.SharePermEdit {
		t.Errorf("shopping list after read share: perm=%q err=%v, want edit (read share must not downgrade family grant)", perm, err)
	}

	// The member can therefore still mutate contents (the whole point of a family grant).
	if _, err := repo.AddMealPlanEntry(member, planID, MealPlanEntryInput{Label: "tarte"}); err != nil {
		t.Errorf("family member must keep edit on entries: %v", err)
	}

	// And the listing query must agree with the access resolver.
	plans, err := repo.ListMealPlans(member, MealPlanListFilter{})
	if err != nil {
		t.Fatalf("ListMealPlans: %v", err)
	}
	for _, p := range plans {
		if p.ID == planID && p.Permission != recipes.SharePermEdit {
			t.Errorf("ListMealPlans permission = %q, want edit", p.Permission)
		}
	}
}

// TestReadShareWithoutFamilyStaysRead guards the other direction: with no family grant a
// read share must still resolve to read, and mutations must be refused.
func TestReadShareWithoutFamilyStaysRead(t *testing.T) {
	repo, db, owner := newTestRepo(t)
	member := insertUser(t, db)

	planID, err := repo.CreateMealPlan(owner, MealPlanInput{Name: "Read plan " + uuid.NewString()[:8]})
	if err != nil {
		t.Fatalf("CreateMealPlan: %v", err)
	}
	if _, err := repo.ShareMealPlan(owner, planID, member, recipes.SharePermRead); err != nil {
		t.Fatalf("ShareMealPlan: %v", err)
	}

	if _, perm, found, err := repo.mealPlanAccess(member, planID); err != nil || !found || perm != recipes.SharePermRead {
		t.Fatalf("perm=%q found=%v err=%v, want read", perm, found, err)
	}
	if _, err := repo.AddMealPlanEntry(member, planID, MealPlanEntryInput{Label: "nope"}); err != ErrForbidden {
		t.Errorf("read recipient must not mutate: err=%v, want ErrForbidden", err)
	}
}

// TestListShareSummaryOwnerVsMember pins the two readings of the aggregated share summary
// embedded in the listing rows: the owner sees every family the plan is granted to plus a
// bounded preview of the explicit recipients; a family member sees only the group through
// which they reach the plan, and never the other recipients.
func TestListShareSummaryOwnerVsMember(t *testing.T) {
	repo, db, owner := newTestRepo(t)
	member := insertUser(t, db)
	outsider := insertUser(t, db)

	name := "Summary plan " + uuid.NewString()[:8]
	planID, err := repo.CreateMealPlan(owner, MealPlanInput{Name: name})
	if err != nil {
		t.Fatalf("CreateMealPlan: %v", err)
	}
	listID, err := repo.CreateShoppingList(owner, ShoppingListInput{Name: "Summary list " + uuid.NewString()[:8]})
	if err != nil {
		t.Fatalf("CreateShoppingList: %v", err)
	}
	groupID := makeFamilyWithGrant(t, db, owner, member, planID, listID)

	// An explicit recipient, unrelated to the family.
	if _, err := repo.ShareMealPlan(owner, planID, outsider, recipes.SharePermRead); err != nil {
		t.Fatalf("ShareMealPlan: %v", err)
	}

	find := func(viewer uuid.UUID) MealPlan {
		t.Helper()
		plans, err := repo.ListMealPlans(viewer, MealPlanListFilter{})
		if err != nil {
			t.Fatalf("ListMealPlans: %v", err)
		}
		for _, p := range plans {
			if p.ID == planID {
				return p
			}
		}
		t.Fatalf("plan %s not visible to %s", planID, viewer)
		return MealPlan{}
	}

	// Owner: sees the family (by name) and the recipient preview.
	got := find(owner)
	if len(got.FamilyShares) != 1 || got.FamilyShares[0].ID != groupID {
		t.Errorf("owner familyShares = %+v, want the one granted group", got.FamilyShares)
	}
	if got.FamilyShares[0].Name == "" {
		t.Error("owner familyShares carries no group name")
	}
	if len(got.SharedWith) != 1 || got.SharedWith[0].UserID != outsider.String() {
		t.Errorf("owner sharedWith = %+v, want the one explicit recipient", got.SharedWith)
	}
	if got.SharedWith[0].Permission != recipes.SharePermRead {
		t.Errorf("owner sharedWith permission = %q, want read", got.SharedWith[0].Permission)
	}
	if got.ShareCount != 1 {
		t.Errorf("owner shareCount = %d, want 1", got.ShareCount)
	}

	// Family member: sees the group giving them access, never the other recipients.
	got = find(member)
	if len(got.FamilyShares) != 1 || got.FamilyShares[0].ID != groupID {
		t.Errorf("member familyShares = %+v, want the group they belong to", got.FamilyShares)
	}
	if len(got.SharedWith) != 0 {
		t.Errorf("member must not enumerate other recipients, got %+v", got.SharedWith)
	}

	// Explicit recipient with no family tie: no family names, no recipient list.
	got = find(outsider)
	if len(got.FamilyShares) != 0 {
		t.Errorf("outsider must not see family groups they are not in, got %+v", got.FamilyShares)
	}
	if len(got.SharedWith) != 0 {
		t.Errorf("outsider must not enumerate recipients, got %+v", got.SharedWith)
	}
	if got.Source != recipes.SourceShared {
		t.Errorf("outsider source = %q, want shared (the UI's 'shared' tag)", got.Source)
	}

	// The raw json buffers must never leak into the payload.
	if got.FamilySharesRaw != nil || got.SharedWithRaw != nil {
		t.Error("raw json columns must be cleared after decoding")
	}
}

// TestPlanningAuthorsAndFilters exercises the meal-plan / shopping-list authors queries
// (never executed elsewhere) and the familyIds / authorIds narrowing they feed.
func TestPlanningAuthorsAndFilters(t *testing.T) {
	repo, db, viewer := newTestRepo(t)
	relative := insertUser(t, db)

	// The viewer's own plan and list, kept family-private.
	empty := []uuid.UUID{}
	ownPlan, err := repo.CreateMealPlan(viewer, MealPlanInput{Name: "own " + uuid.NewString()[:8], FamilyIDs: &empty})
	if err != nil {
		t.Fatalf("CreateMealPlan own: %v", err)
	}
	ownList, err := repo.CreateShoppingList(viewer, ShoppingListInput{Name: "own " + uuid.NewString()[:8], FamilyIDs: &empty})
	if err != nil {
		t.Fatalf("CreateShoppingList own: %v", err)
	}

	// The relative's, granted to a family group they share with the viewer.
	relPlan, err := repo.CreateMealPlan(relative, MealPlanInput{Name: "rel " + uuid.NewString()[:8], FamilyIDs: &empty})
	if err != nil {
		t.Fatalf("CreateMealPlan rel: %v", err)
	}
	relList, err := repo.CreateShoppingList(relative, ShoppingListInput{Name: "rel " + uuid.NewString()[:8], FamilyIDs: &empty})
	if err != nil {
		t.Fatalf("CreateShoppingList rel: %v", err)
	}
	groupID := makeFamilyWithGrant(t, db, relative, viewer, relPlan, relList)

	// Authors: both users appear, with a count.
	planAuthors, err := repo.ListMealPlanAuthors(viewer)
	if err != nil {
		t.Fatalf("ListMealPlanAuthors: %v", err)
	}
	seen := map[uuid.UUID]int64{}
	for _, a := range planAuthors {
		seen[a.UserID] = a.Count
		if a.Name == "" || a.Email == "" {
			t.Errorf("author has no display fields: %+v", a)
		}
	}
	if seen[relative] < 1 || seen[viewer] < 1 {
		t.Errorf("meal plan authors = %+v, want both users", planAuthors)
	}

	listAuthors, err := repo.ListShoppingListAuthors(viewer)
	if err != nil {
		t.Fatalf("ListShoppingListAuthors: %v", err)
	}
	seen = map[uuid.UUID]int64{}
	for _, a := range listAuthors {
		seen[a.UserID] = a.Count
	}
	if seen[relative] < 1 || seen[viewer] < 1 {
		t.Errorf("shopping list authors = %+v, want both users", listAuthors)
	}

	// familyIds implies the family source: only the relative's plan, never the viewer's.
	plans, err := repo.ListMealPlans(viewer, MealPlanListFilter{FamilyIDs: []uuid.UUID{groupID}})
	if err != nil {
		t.Fatalf("ListMealPlans familyIds: %v", err)
	}
	var sawRel, sawOwn bool
	for _, p := range plans {
		if p.ID == relPlan {
			sawRel = true
		}
		if p.ID == ownPlan {
			sawOwn = true
		}
	}
	if !sawRel || sawOwn {
		t.Errorf("familyIds plans: sawRelative=%v sawOwn=%v, want true/false", sawRel, sawOwn)
	}

	// authorIds narrows to the viewer's own list.
	lists, err := repo.ListShoppingLists(viewer, ShoppingListListFilter{AuthorIDs: []uuid.UUID{viewer}})
	if err != nil {
		t.Fatalf("ListShoppingLists authorIds: %v", err)
	}
	sawOwn = false
	for _, l := range lists {
		if l.UserID != viewer {
			t.Errorf("authorIds leaked a list from %s", l.UserID)
		}
		if l.ID == ownList {
			sawOwn = true
		}
	}
	if !sawOwn {
		t.Error("authorIds dropped the viewer's own list")
	}

	// familyIds on shopping lists behaves the same.
	lists, err = repo.ListShoppingLists(viewer, ShoppingListListFilter{FamilyIDs: []uuid.UUID{groupID}})
	if err != nil {
		t.Fatalf("ListShoppingLists familyIds: %v", err)
	}
	for _, l := range lists {
		if l.UserID == viewer {
			t.Error("familyIds must exclude the viewer's own lists")
		}
	}
}
