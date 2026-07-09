package wishes

import (
	"os"
	"testing"

	"github.com/Zapharaos/flav-backend/internal/recipes"
	"github.com/Zapharaos/flav-backend/migrations"
	"github.com/google/uuid"
	"github.com/jmoiron/sqlx"
	_ "github.com/lib/pq"
)

// newTestRepo connects to the Postgres pointed to by FLAV_TEST_DB_DSN, ensures the schema
// is migrated and returns a wishes repository plus a fresh user id. Tests skip cleanly
// when the DSN is not set. We deliberately do NOT truncate, so the suite is safe to run
// against a shared database in parallel with the other packages.
func newTestRepo(t *testing.T) (*PostgresRepository, *sqlx.DB, uuid.UUID) {
	t.Helper()
	dsn := os.Getenv("FLAV_TEST_DB_DSN")
	if dsn == "" {
		t.Skip("set FLAV_TEST_DB_DSN to run wishes DB integration tests")
	}
	db, err := sqlx.Connect("postgres", dsn)
	if err != nil {
		t.Fatalf("connect: %v", err)
	}
	t.Cleanup(func() { _ = db.Close() })
	if err := migrations.Migrate(db.DB); err != nil {
		t.Fatalf("migrate: %v", err)
	}
	// Recipe access resolves through recipes.R(); wire the global singleton to the same DB.
	recipes.ReplaceGlobals(recipes.NewPostgresRepository(db))
	return &PostgresRepository{conn: db}, db, insertUser(t, db)
}

func insertUser(t *testing.T, db *sqlx.DB) uuid.UUID {
	t.Helper()
	id := uuid.New()
	db.MustExec(`INSERT INTO users (id, email, first_name, last_name, updated_at)
	             VALUES ($1, $2, 'T', 'U', now())`, id, id.String()+"@test.local")
	return id
}

func insertRecipe(t *testing.T, db *sqlx.DB, userID uuid.UUID, title string, familyPrivate bool) uuid.UUID {
	t.Helper()
	rr := recipes.NewPostgresRepository(db)
	in := recipes.RecipeInput{Title: title, Status: recipes.StatusPublished}
	in.Normalize()
	id, err := rr.Create(userID, in)
	if err != nil {
		t.Fatalf("create recipe: %v", err)
	}
	if familyPrivate {
		db.MustExec(`UPDATE recipes SET family_private = true WHERE id = $1`, id)
	}
	return id
}

// makeFamily puts the given users in a fresh family group (all members).
func makeFamily(t *testing.T, db *sqlx.DB, users ...uuid.UUID) {
	t.Helper()
	gid := uuid.New()
	db.MustExec(`INSERT INTO family_groups (id, name, updated_at, created_at)
	             VALUES ($1, 'Test Family', now(), now())`, gid)
	for _, u := range users {
		db.MustExec(`INSERT INTO family_members (id, family_group_id, user_id, role)
		             VALUES ($1, $2, $3, 'member')`, uuid.New(), gid, u)
	}
}

func find(list []Wish, id uuid.UUID) (Wish, bool) {
	for _, w := range list {
		if w.ID == id {
			return w, true
		}
	}
	return Wish{}, false
}

func TestRepoWishCRUD(t *testing.T) {
	repo, db, owner := newTestRepo(t)

	// A recipe wish + a free-text wish.
	rid := insertRecipe(t, db, owner, "Ratatouille", false)
	recWishID, err := repo.CreateWish(owner, WishInput{RecipeID: &rid, Note: "encore !"})
	if err != nil {
		t.Fatalf("CreateWish recipe: %v", err)
	}
	if _, err := repo.CreateWish(owner, WishInput{Label: "sushi"}); err != nil {
		t.Fatalf("CreateWish free-text: %v", err)
	}
	// A wish referencing an inaccessible recipe is rejected.
	other := insertUser(t, db)
	otherRid := insertRecipe(t, db, other, "Secret", false)
	if _, err := repo.CreateWish(owner, WishInput{RecipeID: &otherRid}); err != ErrWishInvalid {
		t.Errorf("inaccessible recipe = %v, want ErrWishInvalid", err)
	}

	list, total, err := repo.ListWishes(owner, WishFilter{})
	if err != nil {
		t.Fatalf("ListWishes: %v", err)
	}
	if total < 2 {
		t.Fatalf("total = %d, want >= 2", total)
	}
	rw, ok := find(list, recWishID)
	if !ok || rw.RecipeTitle != "Ratatouille" || !rw.RecipeAccessible || rw.Source != recipes.SourceMine {
		t.Errorf("recipe wish = %+v, want title Ratatouille accessible mine", rw)
	}

	// Update + delete.
	if err := repo.UpdateWish(owner, recWishID, WishInput{RecipeID: &rid, Note: "modifié"}); err != nil {
		t.Fatalf("UpdateWish: %v", err)
	}
	if err := repo.DeleteWish(owner, recWishID); err != nil {
		t.Fatalf("DeleteWish: %v", err)
	}
	if _, found, _ := repo.GetWish(owner, recWishID); found {
		t.Error("deleted wish still found")
	}
}

func TestRepoWishFamilyPoolAndPrivacy(t *testing.T) {
	repo, db, owner := newTestRepo(t)
	member := insertUser(t, db)
	makeFamily(t, db, owner, member)

	// Owner adds a shared wish and a private one.
	sharedID, err := repo.CreateWish(owner, WishInput{Label: "tacos famille"})
	if err != nil {
		t.Fatalf("CreateWish shared: %v", err)
	}
	privID, err := repo.CreateWish(owner, WishInput{Label: "gâteau surprise", Private: true})
	if err != nil {
		t.Fatalf("CreateWish private: %v", err)
	}

	// The member sees the shared wish (as family) but NOT the private one.
	list, _, err := repo.ListWishes(member, WishFilter{})
	if err != nil {
		t.Fatalf("member ListWishes: %v", err)
	}
	if sw, ok := find(list, sharedID); !ok || sw.Source != recipes.SourceFamily {
		t.Errorf("member should see shared wish as family, got %+v ok=%v", sw, ok)
	}
	if _, ok := find(list, privID); ok {
		t.Error("member should NOT see owner's private wish")
	}
	if _, found, _ := repo.GetWish(member, privID); found {
		t.Error("member GetWish on private wish should be not found")
	}

	// Source filter: member asks only for their own → empty; only family → shared present.
	mine, _, _ := repo.ListWishes(member, WishFilter{Sources: []string{recipes.SourceMine}})
	if _, ok := find(mine, sharedID); ok {
		t.Error("source=mine should not include owner's wish")
	}
	fam, _, _ := repo.ListWishes(member, WishFilter{Sources: []string{recipes.SourceFamily}})
	if _, ok := find(fam, sharedID); !ok {
		t.Error("source=family should include owner's shared wish")
	}

	// The member (not the author) can fulfill and delete a visible shared wish.
	if err := repo.SetWishFulfilled(member, sharedID, true); err != nil {
		t.Fatalf("member SetWishFulfilled: %v", err)
	}
	done, _, _ := repo.ListWishes(owner, WishFilter{Fulfilled: boolPtr(true)})
	dw, ok := find(done, sharedID)
	if !ok || dw.FulfilledAt == nil || dw.FulfilledByID == nil || *dw.FulfilledByID != member {
		t.Errorf("fulfilled wish = %+v, want fulfilled by member", dw)
	}
	// It drops out of the active view (fulfilled=false), but the unfiltered view
	// (nil = all) still includes it.
	active, _, _ := repo.ListWishes(owner, WishFilter{Fulfilled: boolPtr(false)})
	if _, ok := find(active, sharedID); ok {
		t.Error("fulfilled wish still in active view")
	}
	all, _, _ := repo.ListWishes(owner, WishFilter{})
	if _, ok := find(all, sharedID); !ok {
		t.Error("fulfilled wish should appear in the unfiltered (all) view")
	}
	// Reactivate, then member deletes it.
	if err := repo.SetWishFulfilled(member, sharedID, false); err != nil {
		t.Fatalf("member unfulfill: %v", err)
	}
	if err := repo.DeleteWish(member, sharedID); err != nil {
		t.Fatalf("member DeleteWish: %v", err)
	}

	// The member cannot touch the owner's private wish.
	if err := repo.DeleteWish(member, privID); err != ErrWishNotFound {
		t.Errorf("member delete private = %v, want ErrWishNotFound", err)
	}
}

func TestRepoWishFamilyPrivateRecipeBlanking(t *testing.T) {
	repo, db, owner := newTestRepo(t)
	member := insertUser(t, db)
	makeFamily(t, db, owner, member)

	// Owner wishes a recipe they marked family_private.
	privRid := insertRecipe(t, db, owner, "Grandma's secret", true)
	if _, err := repo.CreateWish(owner, WishInput{RecipeID: &privRid}); err != nil {
		t.Fatalf("CreateWish private recipe: %v", err)
	}

	// The member sees the wish (it is not private itself) but the recipe is blanked.
	list, _, _ := repo.ListWishes(member, WishFilter{})
	var seen bool
	for _, w := range list {
		if w.RecipeID != nil && *w.RecipeID == privRid {
			seen = true
			if w.RecipeTitle != "" || w.RecipeAccessible {
				t.Errorf("private recipe leaked: title=%q accessible=%v", w.RecipeTitle, w.RecipeAccessible)
			}
		}
	}
	if !seen {
		t.Error("member did not see the family wish carrying a private recipe")
	}
}

func boolPtr(b bool) *bool { return &b }
