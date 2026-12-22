package notifications

import (
	"os"
	"testing"

	"github.com/Zapharaos/flav/backend/internal/recipes"
	"github.com/Zapharaos/flav/backend/migrations"
	"github.com/google/uuid"
	"github.com/jmoiron/sqlx"
	_ "github.com/lib/pq"
)

// newTestRepo connects to FLAV_TEST_DB_DSN, migrates and returns a repository plus a
// fresh recipient user id. Skips cleanly when the DSN is not set.
func newTestRepo(t *testing.T) (*PostgresRepository, uuid.UUID) {
	t.Helper()
	dsn := os.Getenv("FLAV_TEST_DB_DSN")
	if dsn == "" {
		t.Skip("set FLAV_TEST_DB_DSN to run notifications DB integration tests")
	}
	db, err := sqlx.Connect("postgres", dsn)
	if err != nil {
		t.Fatalf("connect: %v", err)
	}
	t.Cleanup(func() { _ = db.Close() })
	if err := migrations.Migrate(db.DB); err != nil {
		t.Fatalf("migrate: %v", err)
	}
	return &PostgresRepository{conn: db}, insertUser(t, db, "Al", "Ice")
}

func insertUser(t *testing.T, db *sqlx.DB, first, last string) uuid.UUID {
	t.Helper()
	id := uuid.New()
	db.MustExec(`INSERT INTO users (id, email, first_name, last_name, updated_at)
	             VALUES ($1, $2, $3, $4, now())`, id, id.String()+"@test.local", first, last)
	return id
}

// TestRepoNotificationFlow covers create + list (with actor/resource joins), unread
// counting, mark-read (idempotent, cross-user guarded), the unread filter, delete and
// mark-all-read.
func TestRepoNotificationFlow(t *testing.T) {
	repo, recipient := newTestRepo(t)
	actor := insertUser(t, repo.conn, "Al", "Ice")

	// A real recipe (owned by the actor) so the recipe_title join is exercised.
	rrepo := recipes.NewPostgresRepository(repo.conn)
	in := recipes.RecipeInput{Title: "Chocolate mousse", Status: recipes.StatusPublished}
	in.Normalize()
	recipeID, err := rrepo.Create(actor, in)
	if err != nil {
		t.Fatalf("create recipe: %v", err)
	}

	// Empty inbox to start.
	if res, err := repo.List(recipient, false, 0, 0); err != nil || res.Total != 0 || res.Unread != 0 {
		t.Fatalf("empty inbox: %+v err=%v", res, err)
	}

	// Create a "recipe shared" notification.
	nid, err := repo.Create(Notification{
		UserID:     recipient,
		Type:       TypeRecipeShared,
		ActorID:    &actor,
		RecipeID:   &recipeID,
		Permission: "read",
	})
	if err != nil {
		t.Fatalf("Create: %v", err)
	}

	res, err := repo.List(recipient, false, 0, 0)
	if err != nil || res.Total != 1 || res.Unread != 1 || len(res.Items) != 1 {
		t.Fatalf("list: %+v err=%v", res, err)
	}
	n := res.Items[0]
	if n.Type != TypeRecipeShared || n.Permission != "read" || n.ReadAt != nil {
		t.Errorf("notification fields: %+v", n)
	}
	if n.ActorName != "Al Ice" || n.ActorEmail == "" || n.RecipeTitle != "Chocolate mousse" {
		t.Errorf("joined fields: name=%q email=%q title=%q", n.ActorName, n.ActorEmail, n.RecipeTitle)
	}

	// Back to draft: the recipe is private again, so its title must not leak here.
	var toDraft recipes.RecipePatch
	toDraft.Status.Present, toDraft.Status.Value = true, recipes.StatusDraft
	if err := rrepo.Patch(actor, recipeID, toDraft); err != nil {
		t.Fatalf("Patch to draft: %v", err)
	}
	if res, err := repo.List(recipient, false, 0, 0); err != nil || len(res.Items) != 1 || res.Items[0].RecipeTitle != "" {
		t.Errorf("draft title must be blank: %+v err=%v", res, err)
	}

	if c, _ := repo.CountUnread(recipient); c != 1 {
		t.Errorf("unread = %d, want 1", c)
	}

	// Mark read (idempotent) and verify.
	if err := repo.MarkRead(recipient, nid); err != nil {
		t.Fatalf("MarkRead: %v", err)
	}
	if err := repo.MarkRead(recipient, nid); err != nil {
		t.Fatalf("MarkRead (repeat): %v", err)
	}
	if c, _ := repo.CountUnread(recipient); c != 0 {
		t.Errorf("unread after read = %d, want 0", c)
	}
	if res, _ := repo.List(recipient, false, 0, 0); res.Items[0].ReadAt == nil {
		t.Error("read_at not set after MarkRead")
	}

	// The unread filter now returns nothing, but the counts still describe the inbox.
	if res, _ := repo.List(recipient, true, 0, 0); len(res.Items) != 0 || res.Total != 1 {
		t.Errorf("unread filter: items=%d total=%d", len(res.Items), res.Total)
	}

	// A different user cannot touch this notification.
	other := insertUser(t, repo.conn, "No", "Pe")
	if err := repo.MarkRead(other, nid); err != ErrNotFound {
		t.Errorf("cross-user MarkRead = %v, want ErrNotFound", err)
	}
	if err := repo.Delete(other, nid); err != ErrNotFound {
		t.Errorf("cross-user Delete = %v, want ErrNotFound", err)
	}

	// Delete (and double-delete → not found).
	if err := repo.Delete(recipient, nid); err != nil {
		t.Fatalf("Delete: %v", err)
	}
	if err := repo.Delete(recipient, nid); err != ErrNotFound {
		t.Errorf("double delete = %v, want ErrNotFound", err)
	}

	// MarkAllRead clears a batch at once.
	for i := 0; i < 2; i++ {
		if _, err := repo.Create(Notification{UserID: recipient, Type: TypeNotebookShared, ActorID: &actor, Permission: "edit"}); err != nil {
			t.Fatalf("Create notebook notif: %v", err)
		}
	}
	if c, _ := repo.CountUnread(recipient); c != 2 {
		t.Errorf("unread before mark-all = %d, want 2", c)
	}
	if err := repo.MarkAllRead(recipient); err != nil {
		t.Fatalf("MarkAllRead: %v", err)
	}
	if c, _ := repo.CountUnread(recipient); c != 0 {
		t.Errorf("unread after mark-all = %d, want 0", c)
	}
}

// TestRepoPlanningNotificationLabels verifies that meal-plan and shopping-list share
// notifications resolve their resource label via the joins.
func TestRepoPlanningNotificationLabels(t *testing.T) {
	repo, recipient := newTestRepo(t)
	actor := insertUser(t, repo.conn, "Bo", "Ss")

	mpID := uuid.New()
	repo.conn.MustExec(`INSERT INTO meal_plans (id, user_id, name, updated_at)
	                    VALUES ($1, $2, 'Weeknight', now())`, mpID, actor)
	slID := uuid.New()
	repo.conn.MustExec(`INSERT INTO shopping_lists (id, user_id, name, updated_at)
	                    VALUES ($1, $2, 'Groceries', now())`, slID, actor)

	if _, err := repo.Create(Notification{
		UserID: recipient, Type: TypeMealPlanShared, ActorID: &actor, MealPlanID: &mpID, Permission: "edit",
	}); err != nil {
		t.Fatalf("Create meal-plan notif: %v", err)
	}
	if _, err := repo.Create(Notification{
		UserID: recipient, Type: TypeShoppingListShared, ActorID: &actor, ShoppingListID: &slID, Permission: "read",
	}); err != nil {
		t.Fatalf("Create shopping-list notif: %v", err)
	}

	res, err := repo.List(recipient, false, 0, 0)
	if err != nil || res.Total != 2 {
		t.Fatalf("list: %+v err=%v", res, err)
	}
	var sawMealPlan, sawList bool
	for _, n := range res.Items {
		switch n.Type {
		case TypeMealPlanShared:
			sawMealPlan = n.MealPlanName == "Weeknight" && n.MealPlanID != nil
		case TypeShoppingListShared:
			sawList = n.ShoppingListName == "Groceries" && n.ShoppingListID != nil
		}
	}
	if !sawMealPlan {
		t.Error("meal-plan notification label not resolved")
	}
	if !sawList {
		t.Error("shopping-list notification label not resolved")
	}
}
