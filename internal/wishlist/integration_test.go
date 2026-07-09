package wishlist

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
// is migrated and returns a wishlist repository plus a fresh user id. Tests skip cleanly
// when the DSN is not set. We deliberately do NOT truncate, so the suite is safe to run
// against a shared database in parallel with the other packages.
func newTestRepo(t *testing.T) (*PostgresRepository, *sqlx.DB, uuid.UUID) {
	t.Helper()
	dsn := os.Getenv("FLAV_TEST_DB_DSN")
	if dsn == "" {
		t.Skip("set FLAV_TEST_DB_DSN to run wishlist DB integration tests")
	}
	db, err := sqlx.Connect("postgres", dsn)
	if err != nil {
		t.Fatalf("connect: %v", err)
	}
	t.Cleanup(func() { _ = db.Close() })
	if err := migrations.Migrate(db.DB); err != nil {
		t.Fatalf("migrate: %v", err)
	}
	// Wish-item recipe access resolves through recipes.R(); wire the global singleton to a
	// repository backed by the same DB so assertRecipeAccessible works.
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

// insertRecipe creates a minimal published recipe owned by userID and returns its id.
// familyPrivate marks it hidden from the owner's family.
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

// makeFamily puts the given users in a fresh family group (all as members) so they share
// the implicit family scope.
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

func TestRepoWishListCRUDAndItems(t *testing.T) {
	repo, db, owner := newTestRepo(t)

	id, err := repo.CreateWishList(owner, WishListInput{Name: "Envies", Description: "printemps"})
	if err != nil {
		t.Fatalf("CreateWishList: %v", err)
	}
	// Duplicate active name (case-insensitive) is rejected.
	if _, err := repo.CreateWishList(owner, WishListInput{Name: "envies"}); err != ErrWishListNameConflict {
		t.Errorf("duplicate name = %v, want ErrWishListNameConflict", err)
	}

	// A recipe wish (resolves title) + a free-text wish.
	rid := insertRecipe(t, db, owner, "Ratatouille", false)
	if _, err := repo.AddWishListItem(owner, id, WishListItemInput{RecipeID: &rid, Note: "encore !"}); err != nil {
		t.Fatalf("AddWishListItem recipe: %v", err)
	}
	if _, err := repo.AddWishListItem(owner, id, WishListItemInput{Label: "sushi"}); err != nil {
		t.Fatalf("AddWishListItem free-text: %v", err)
	}
	// A wish referencing an inaccessible recipe is rejected.
	other := insertUser(t, db)
	otherRid := insertRecipe(t, db, other, "Secret", false)
	if _, err := repo.AddWishListItem(owner, id, WishListItemInput{RecipeID: &otherRid}); err != ErrWishItemInvalid {
		t.Errorf("inaccessible recipe = %v, want ErrWishItemInvalid", err)
	}

	detail, found, err := repo.GetWishList(owner, id, false)
	if err != nil || !found {
		t.Fatalf("GetWishList: found=%v err=%v", found, err)
	}
	if len(detail.Items) != 2 {
		t.Fatalf("items = %d, want 2", len(detail.Items))
	}
	if detail.ItemCount != 2 {
		t.Errorf("ItemCount = %d, want 2", detail.ItemCount)
	}
	if detail.Permission != permOwner {
		t.Errorf("Permission = %q, want owner", detail.Permission)
	}
	// The recipe wish resolves its title and is accessible.
	var recipeItem *WishListItem
	for i := range detail.Items {
		if detail.Items[i].RecipeID != nil {
			recipeItem = &detail.Items[i]
		}
	}
	if recipeItem == nil || recipeItem.RecipeTitle != "Ratatouille" || !recipeItem.RecipeAccessible {
		t.Errorf("recipe item = %+v, want title Ratatouille accessible", recipeItem)
	}

	// Remove one item.
	if err := repo.RemoveWishListItem(owner, id, detail.Items[0].ID); err != nil {
		t.Fatalf("RemoveWishListItem: %v", err)
	}
	detail, _, _ = repo.GetWishList(owner, id, false)
	if len(detail.Items) != 1 {
		t.Fatalf("after remove items = %d, want 1", len(detail.Items))
	}
}

func TestRepoWishListFulfill(t *testing.T) {
	repo, db, owner := newTestRepo(t)
	member := insertUser(t, db)
	makeFamily(t, db, owner, member)

	id, err := repo.CreateWishList(owner, WishListInput{Name: "À faire"})
	if err != nil {
		t.Fatalf("CreateWishList: %v", err)
	}
	itemID, err := repo.AddWishListItem(owner, id, WishListItemInput{Label: "tacos"})
	if err != nil {
		t.Fatalf("AddWishListItem: %v", err)
	}

	// A family member (not the author) ticks the wish off — the scenario where the cook
	// is not the person who added it.
	if err := repo.SetWishListItemFulfilled(member, id, itemID, true); err != nil {
		t.Fatalf("SetWishListItemFulfilled: %v", err)
	}

	// It drops out of the active view and the active count.
	active, _, _ := repo.GetWishList(owner, id, false)
	if len(active.Items) != 0 || active.ItemCount != 0 {
		t.Errorf("active items=%d count=%d, want 0/0", len(active.Items), active.ItemCount)
	}
	if active.FulfilledCount != 1 {
		t.Errorf("FulfilledCount = %d, want 1", active.FulfilledCount)
	}
	// It shows up in the fulfilled view with a completion time.
	done, _, _ := repo.GetWishList(owner, id, true)
	if len(done.Items) != 1 || done.Items[0].FulfilledAt == nil {
		t.Fatalf("fulfilled view = %+v, want 1 item with FulfilledAt", done.Items)
	}

	// Reactivating brings it back.
	if err := repo.SetWishListItemFulfilled(owner, id, itemID, false); err != nil {
		t.Fatalf("unfulfill: %v", err)
	}
	active, _, _ = repo.GetWishList(owner, id, false)
	if len(active.Items) != 1 {
		t.Errorf("after reactivation active items = %d, want 1", len(active.Items))
	}
}

func TestRepoWishListArchive(t *testing.T) {
	repo, _, owner := newTestRepo(t)

	id, err := repo.CreateWishList(owner, WishListInput{Name: "Archive me"})
	if err != nil {
		t.Fatalf("CreateWishList: %v", err)
	}
	if err := repo.SetWishListArchived(owner, id, true); err != nil {
		t.Fatalf("archive: %v", err)
	}
	// Archiving frees the name: a new active list can reuse it.
	id2, err := repo.CreateWishList(owner, WishListInput{Name: "Archive me"})
	if err != nil {
		t.Fatalf("reuse name after archive: %v", err)
	}
	// Restoring into an active same-name list conflicts.
	if err := repo.SetWishListArchived(owner, id, false); err != ErrWishListNameConflict {
		t.Errorf("restore conflict = %v, want ErrWishListNameConflict", err)
	}
	// Active listing shows the fresh list, not the archived one.
	active, err := repo.ListWishLists(owner, WishListListFilter{Archived: false})
	if err != nil {
		t.Fatalf("ListWishLists active: %v", err)
	}
	if !containsList(active, id2) || containsList(active, id) {
		t.Errorf("active listing = %v, want id2 present and id absent", ids(active))
	}
	archived, err := repo.ListWishLists(owner, WishListListFilter{Archived: true})
	if err != nil {
		t.Fatalf("ListWishLists archived: %v", err)
	}
	if !containsList(archived, id) {
		t.Errorf("archived listing missing id %v", id)
	}
}

func TestRepoWishListFamilySharing(t *testing.T) {
	repo, db, owner := newTestRepo(t)
	member := insertUser(t, db)
	makeFamily(t, db, owner, member)

	id, err := repo.CreateWishList(owner, WishListInput{Name: "Famille"})
	if err != nil {
		t.Fatalf("CreateWishList: %v", err)
	}

	// The family member sees the list as family-source with edit permission.
	lists, err := repo.ListWishLists(member, WishListListFilter{Archived: false})
	if err != nil {
		t.Fatalf("ListWishLists member: %v", err)
	}
	if !containsList(lists, id) {
		t.Fatalf("member listing missing owner's list %v", id)
	}
	detail, found, err := repo.GetWishList(member, id, false)
	if err != nil || !found {
		t.Fatalf("member GetWishList: found=%v err=%v", found, err)
	}
	if detail.Permission != permFamily || detail.Source != recipes.SourceFamily {
		t.Errorf("member perm=%q source=%q, want edit/family", detail.Permission, detail.Source)
	}

	// The member can add a wish (edit access).
	if _, err := repo.AddWishListItem(member, id, WishListItemInput{Label: "raclette"}); err != nil {
		t.Fatalf("member AddWishListItem: %v", err)
	}

	// A recipe the owner marked family_private is blanked in the member's read.
	privRid := insertRecipe(t, db, owner, "Grandma's secret", true)
	if _, err := repo.AddWishListItem(owner, id, WishListItemInput{RecipeID: &privRid}); err != nil {
		t.Fatalf("owner add private recipe wish: %v", err)
	}
	memberDetail, _, _ := repo.GetWishList(member, id, false)
	for _, it := range memberDetail.Items {
		if it.RecipeID != nil && *it.RecipeID == privRid {
			if it.RecipeTitle != "" || it.RecipeAccessible {
				t.Errorf("private recipe leaked to member: title=%q accessible=%v", it.RecipeTitle, it.RecipeAccessible)
			}
		}
	}
	if memberDetail.PrivateRecipeCount != 1 {
		t.Errorf("PrivateRecipeCount = %d, want 1", memberDetail.PrivateRecipeCount)
	}

	// Marking the whole list family_private hides it from the member.
	if err := repo.UpdateWishList(owner, id, WishListInput{Name: "Famille", FamilyPrivate: true}); err != nil {
		t.Fatalf("mark family_private: %v", err)
	}
	if _, found, _ := repo.GetWishList(member, id, false); found {
		t.Error("family_private list still visible to member")
	}
}

func containsList(lists []WishList, id uuid.UUID) bool {
	for _, l := range lists {
		if l.ID == id {
			return true
		}
	}
	return false
}

func ids(lists []WishList) []uuid.UUID {
	out := make([]uuid.UUID, len(lists))
	for i, l := range lists {
		out[i] = l.ID
	}
	return out
}
