package recipes

import (
	"testing"

	"github.com/google/uuid"
)

// A version stays linked to its original, is shown to the family and the author, and
// other people's versions leave the listings as long as the original can be opened.
func TestRecipeVersions(t *testing.T) {
	repo, lea := newTestRepo(t)
	tom, friend := insertUser(t, repo.conn), insertUser(t, repo.conn)
	mia := insertUser(t, repo.conn)
	home := makeFamilyWith(t, repo, lea, tom)
	if _, err := repo.conn.Exec(`INSERT INTO family_members (id, family_group_id, user_id, role, joined_at, created_at)
	                             VALUES ($1, $2, $3, 'member', now(), now())`, uuid.New(), home, mia); err != nil {
		t.Fatal(err)
	}
	other := makeFamilyWith(t, repo, tom, friend)

	in := sampleInput()
	in.Status, in.FamilyIDs = StatusPublished, &[]uuid.UUID{home}
	tart, err := repo.Create(lea, in)
	if err != nil {
		t.Fatal(err)
	}
	copyOf := func(who, id uuid.UUID, private bool) uuid.UUID {
		t.Helper()
		newID, err := repo.CopyRecipe(who, id, private)
		if err != nil {
			t.Fatalf("CopyRecipe: %v", err)
		}
		return newID
	}
	lists := func(who, id uuid.UUID, filter ListFilter) bool {
		t.Helper()
		recs, total, err := repo.ListAccessibleRecipes(who, filter, nil)
		if err != nil || int(total) != len(recs) {
			t.Fatalf("ListAccessibleRecipes: %d of %d, %v", len(recs), total, err)
		}
		for _, r := range recs {
			if r.ID == id {
				return true
			}
		}
		return false
	}
	opens := func(who, id uuid.UUID) bool {
		_, _, found, err := repo.GetSharedRecipe(who, id)
		return err == nil && found
	}

	toms := copyOf(tom, tart, false)
	if got, _, _ := repo.Get(tom, toms); len(got.FamilyIDs) != 1 || got.FamilyIDs[0] != home {
		t.Errorf("version shared with %v, want only the family of the original (not %v)", got.FamilyIDs, other)
	}
	if shares, _ := repo.ListRecipeShares(tom, toms); len(shares) != 0 {
		t.Errorf("the author already sees it through the family, got %d shares", len(shares))
	}
	original, _, err := repo.RecipeVersions(tom, toms)
	if err != nil || original == nil || original.ID != tart || original.UserID != lea {
		t.Errorf("original = %+v, %v", original, err)
	}

	// A version of a version hangs off the first original; a private one stays hidden.
	mias := copyOf(mia, toms, false)
	secret := copyOf(mia, tart, true)
	if _, versions, err := repo.RecipeVersions(lea, tart); err != nil || len(versions) != 2 || versions[0].ID != toms || versions[1].ID != mias {
		t.Errorf("versions for the author = %+v, %v", versions, err)
	}
	if opens(lea, secret) || opens(friend, toms) {
		t.Error("a version is visible to someone who should not see it")
	}

	// Lists: the original and one's own versions, unless the author is asked for.
	if !lists(tom, toms, ListFilter{}) || !lists(tom, tart, ListFilter{}) || lists(lea, toms, ListFilter{}) || lists(tom, mias, ListFilter{}) {
		t.Error("lists must show the original and one's own versions only")
	}
	if !lists(lea, toms, ListFilter{AuthorIDs: []uuid.UUID{tom}}) {
		t.Error("filtering by author must show their version")
	}
	if c, err := repo.CountAccessibleBySource(lea); err != nil || c.Mine != 1 || c.Family != 0 {
		t.Errorf("counts = %+v, %v, want one own recipe", c, err)
	}

	// Copying one's own recipe is a plain duplicate.
	if original, _, _ := repo.RecipeVersions(lea, copyOf(lea, tart, true)); original != nil {
		t.Error("duplicating one's own recipe must not make a version")
	}

	// Without the original, the versions come back in the lists.
	if err := repo.Delete(lea, tart); err != nil {
		t.Fatal(err)
	}
	if !lists(lea, toms, ListFilter{}) {
		t.Error("the version must be listed once the original is deleted")
	}
	if original, _, _ := repo.RecipeVersions(tom, toms); original != nil {
		t.Error("a deleted original must not be shown")
	}
}

// Outside any common family, the author gets a grant on the version.
func TestRecipeVersionSharedWithAuthor(t *testing.T) {
	repo, lea := newTestRepo(t)
	tom := insertUser(t, repo.conn)
	makeFamilyWith(t, repo, tom, insertUser(t, repo.conn))
	in := sampleInput()
	in.Status = StatusPublished
	tart, err := repo.Create(lea, in)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := repo.ShareRecipe(lea, tart, tom, SharePermRead); err != nil {
		t.Fatal(err)
	}
	toms, err := repo.CopyRecipe(tom, tart, false)
	if err != nil {
		t.Fatal(err)
	}
	if _, perm, found, err := repo.GetSharedRecipe(lea, toms); err != nil || !found || perm != SharePermRead {
		t.Errorf("author access = %q, %v, %v, want read", perm, found, err)
	}
	if got, _, _ := repo.Get(tom, toms); len(got.FamilyIDs) != 0 {
		t.Errorf("a recipe shared personally must not reach the copier's families: %v", got.FamilyIDs)
	}
}
