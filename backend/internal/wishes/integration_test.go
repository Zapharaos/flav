package wishes

import (
	"os"
	"testing"

	"github.com/Zapharaos/flav/backend/internal/recipes"
	"github.com/Zapharaos/flav/backend/migrations"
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

// insertRecipe creates a recipe owned by userID. familyPrivate=true means it is granted
// to no family group; false lets Create apply its default (every group the owner is in).
// NB: the recipe must be created AFTER the owner joined their family for the default to
// pick that group up.
func insertRecipe(t *testing.T, db *sqlx.DB, userID uuid.UUID, title string, familyPrivate bool) uuid.UUID {
	t.Helper()
	rr := recipes.NewPostgresRepository(db)
	in := recipes.RecipeInput{Title: title, Status: recipes.StatusPublished}
	if familyPrivate {
		in.FamilyIDs = &[]uuid.UUID{}
	}
	in.Normalize()
	id, err := rr.Create(userID, in)
	if err != nil {
		t.Fatalf("create recipe: %v", err)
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
	privID, err := repo.CreateWish(owner, WishInput{Label: "gâteau surprise", FamilyIDs: &[]uuid.UUID{}})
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

// TestListWishesCarriesFamilyShares pins that ListWishes resolves the named family groups
// in the listing query itself (no N+1), and that SharedWithFamily is derived from them.
// An author-private wish must expose neither.
func TestListWishesCarriesFamilyShares(t *testing.T) {
	repo, db, author := newTestRepo(t)
	sibling := insertUser(t, db)
	makeFamily(t, db, author, sibling)

	sharedID, err := repo.CreateWish(author, WishInput{Label: "couscous " + uuid.NewString()[:6]})
	if err != nil {
		t.Fatalf("CreateWish shared: %v", err)
	}
	privID, err := repo.CreateWish(author, WishInput{Label: "secret " + uuid.NewString()[:6], FamilyIDs: &[]uuid.UUID{}})
	if err != nil {
		t.Fatalf("CreateWish private: %v", err)
	}

	byID := func(viewer uuid.UUID) map[uuid.UUID]Wish {
		t.Helper()
		list, _, err := repo.ListWishes(viewer, WishFilter{})
		if err != nil {
			t.Fatalf("ListWishes: %v", err)
		}
		m := map[uuid.UUID]Wish{}
		for _, w := range list {
			m[w.ID] = w
		}
		return m
	}

	// Author's own listing: the shared wish names its family, the private one has none.
	mine := byID(author)
	shared, ok := mine[sharedID]
	if !ok {
		t.Fatal("author cannot see their own shared wish")
	}
	if len(shared.FamilyShares) != 1 || shared.FamilyShares[0].Name == "" {
		t.Errorf("shared wish familyShares = %+v, want one named group", shared.FamilyShares)
	}
	if !shared.SharedWithFamily {
		t.Error("shared wish: sharedWithFamily = false, want true")
	}
	if shared.FamilySharesRaw != nil {
		t.Error("raw json column must be cleared after decoding")
	}

	priv, ok := mine[privID]
	if !ok {
		t.Fatal("author cannot see their own private wish")
	}
	if len(priv.FamilyShares) != 0 || priv.SharedWithFamily {
		t.Errorf("private wish leaked sharing: familyShares=%+v sharedWithFamily=%v", priv.FamilyShares, priv.SharedWithFamily)
	}

	// The sibling sees the shared wish (with the group naming it) and not the private one.
	theirs := byID(sibling)
	sw, ok := theirs[sharedID]
	if !ok {
		t.Fatal("sibling cannot see the family-shared wish")
	}
	if len(sw.FamilyShares) != 1 {
		t.Errorf("sibling familyShares = %+v, want the group they belong to", sw.FamilyShares)
	}
	if _, leaked := theirs[privID]; leaked {
		t.Error("sibling must not see the author-private wish")
	}
}

// TestWishAuthorsAndFilters exercises the wishes authors query and the familyIds /
// authorIds narrowing, including that familyIds implies the family source (the viewer's
// own wishes drop out).
func TestWishAuthorsAndFilters(t *testing.T) {
	repo, db, viewer := newTestRepo(t)
	relative := insertUser(t, db)
	makeFamily(t, db, viewer, relative)

	var groupID uuid.UUID
	if err := db.Get(&groupID,
		`SELECT family_group_id FROM family_members WHERE user_id = $1 LIMIT 1`, viewer); err != nil {
		t.Fatalf("resolve group: %v", err)
	}

	mine, err := repo.CreateWish(viewer, WishInput{Label: "mine " + uuid.NewString()[:6]})
	if err != nil {
		t.Fatalf("CreateWish mine: %v", err)
	}
	theirs, err := repo.CreateWish(relative, WishInput{Label: "theirs " + uuid.NewString()[:6]})
	if err != nil {
		t.Fatalf("CreateWish theirs: %v", err)
	}

	// Authors: both, with counts.
	authors, err := repo.ListWishAuthors(viewer)
	if err != nil {
		t.Fatalf("ListWishAuthors: %v", err)
	}
	seen := map[uuid.UUID]int64{}
	for _, a := range authors {
		seen[a.UserID] = a.Count
		if a.Name == "" || a.Email == "" {
			t.Errorf("author has no display fields: %+v", a)
		}
	}
	if seen[viewer] < 1 || seen[relative] < 1 {
		t.Errorf("wish authors = %+v, want both users", authors)
	}

	// familyIds implies the family source: the viewer's own wish drops out.
	list, _, err := repo.ListWishes(viewer, WishFilter{FamilyIDs: []uuid.UUID{groupID}})
	if err != nil {
		t.Fatalf("ListWishes familyIds: %v", err)
	}
	if _, ok := find(list, mine); ok {
		t.Error("familyIds must exclude the viewer's own wishes")
	}
	if _, ok := find(list, theirs); !ok {
		t.Error("familyIds dropped the relative's family-shared wish")
	}

	// authorIds narrows to one author.
	list, _, err = repo.ListWishes(viewer, WishFilter{AuthorIDs: []uuid.UUID{relative}})
	if err != nil {
		t.Fatalf("ListWishes authorIds: %v", err)
	}
	if _, ok := find(list, mine); ok {
		t.Error("authorIds leaked the viewer's wish")
	}
	if _, ok := find(list, theirs); !ok {
		t.Error("authorIds dropped the requested author's wish")
	}

	// An author the viewer cannot see yields an empty page, not an error.
	list, total, err := repo.ListWishes(viewer, WishFilter{AuthorIDs: []uuid.UUID{uuid.New()}})
	if err != nil || total != 0 || len(list) != 0 {
		t.Errorf("unknown author: total=%d n=%d err=%v, want 0/0/nil", total, len(list), err)
	}
}

// TestListWishesSearchAndSort covers the search and the sort, and that neither reveals the
// title of a recipe the viewer cannot read.
func TestListWishesSearchAndSort(t *testing.T) {
	repo, db, author := newTestRepo(t)
	member := insertUser(t, db)
	makeFamily(t, db, author, member)

	rid := insertRecipe(t, db, author, "Zucchini secret", true)
	for _, in := range []WishInput{{Label: "Banana bread", Note: "sunday"}, {RecipeID: &rid}, {Label: "apple pie"}} {
		if _, err := repo.CreateWish(author, in); err != nil {
			t.Fatalf("CreateWish: %v", err)
		}
	}

	search := func(viewer uuid.UUID, q string) int {
		t.Helper()
		list, total, err := repo.ListWishes(viewer, WishFilter{Search: q})
		if err != nil || int64(len(list)) != total {
			t.Fatalf("search %q: %d rows, total %d, %v", q, len(list), total, err)
		}
		return len(list)
	}
	if n := search(author, "SUNDAY"); n != 1 {
		t.Errorf("search in notes = %d, want 1", n)
	}
	if n := search(author, "zucchini"); n != 1 {
		t.Errorf("search in recipe titles = %d, want 1", n)
	}
	if n := search(author, "zücchini"); n != 1 {
		t.Errorf("search ignoring accents = %d, want 1", n)
	}
	if n := search(member, "zucchini"); n != 0 {
		t.Errorf("a private recipe title was searchable: %d", n)
	}

	for _, tc := range []struct {
		viewer uuid.UUID
		want   [3]string
	}{
		{author, [3]string{"apple pie", "Banana bread", "Zucchini secret"}},
		{member, [3]string{"", "apple pie", "Banana bread"}}, // the hidden title sorts as empty
	} {
		list, _, err := repo.ListWishes(tc.viewer, WishFilter{SortBy: "wish", SortDir: "asc"})
		if err != nil || len(list) != 3 {
			t.Fatalf("sort: %d rows, %v", len(list), err)
		}
		for i, w := range list {
			if got := w.Label + w.RecipeTitle; got != tc.want[i] {
				t.Errorf("sorted[%d] = %q, want %q", i, got, tc.want[i])
			}
		}
	}
	if _, _, err := repo.ListWishes(author, WishFilter{SortBy: "author"}); err != nil {
		t.Errorf("sort by author: %v", err)
	}
}
