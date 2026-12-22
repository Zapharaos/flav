package recipes

import (
	"testing"

	"github.com/google/uuid"
)

// makeFamilyWith puts the two users in a fresh family group and returns its id.
func makeFamilyWith(t *testing.T, r *PostgresRepository, a, b uuid.UUID) uuid.UUID {
	t.Helper()
	gid := uuid.New()
	if _, err := r.conn.Exec(`INSERT INTO family_groups (id, name, updated_at, created_at)
	                          VALUES ($1, $2, now(), now())`, gid, "fam-"+gid.String()[:8]); err != nil {
		t.Fatalf("insert group: %v", err)
	}
	for _, u := range []uuid.UUID{a, b} {
		if _, err := r.conn.Exec(`INSERT INTO family_members (id, family_group_id, user_id, role, joined_at, created_at)
		                          VALUES ($1, $2, $3, 'member', now(), now())`, uuid.New(), gid, u); err != nil {
			t.Fatalf("insert member: %v", err)
		}
	}
	return gid
}

// TestListAccessibleRecipeAuthors exercises the recipes authors query — including the
// squirrel-to-Postgres placeholder rebinding, which no other test path covers — and the
// familyIds / authorIds filters they feed.
func TestListAccessibleRecipeAuthors(t *testing.T) {
	repo, viewer := newTestRepo(t)
	relative := insertUser(t, repo.conn)
	stranger := insertUser(t, repo.conn)

	groupID := makeFamilyWith(t, repo, viewer, relative)

	// The relative shares two recipes with the family; the stranger shares one directly.
	for i := 0; i < 2; i++ {
		in := sampleInput()
		in.Title = "fam-" + uuid.NewString()[:8]
		if _, err := repo.Create(relative, in); err != nil {
			t.Fatalf("create relative recipe: %v", err)
		}
	}
	in := sampleInput()
	in.Title = "shared-" + uuid.NewString()[:8]
	strangerRecipe, err := repo.Create(stranger, in)
	if err != nil {
		t.Fatalf("create stranger recipe: %v", err)
	}
	if _, err := repo.ShareRecipe(stranger, strangerRecipe, viewer, SharePermRead); err != nil {
		t.Fatalf("ShareRecipe: %v", err)
	}
	// One of the viewer's own.
	if _, err := repo.Create(viewer, sampleInput()); err != nil {
		t.Fatalf("create own recipe: %v", err)
	}

	// No filter: all three authors appear, each with their accessible count.
	authors, err := repo.ListAccessibleRecipeAuthors(viewer, nil, nil)
	if err != nil {
		t.Fatalf("ListAccessibleRecipeAuthors: %v", err)
	}
	got := map[uuid.UUID]int64{}
	for _, a := range authors {
		got[a.UserID] = a.Count
		if a.Name == "" || a.Email == "" {
			t.Errorf("author %s has no display fields: %+v", a.UserID, a)
		}
	}
	if got[relative] != 2 {
		t.Errorf("relative count = %d, want 2", got[relative])
	}
	if got[stranger] != 1 {
		t.Errorf("stranger count = %d, want 1", got[stranger])
	}
	if got[viewer] < 1 {
		t.Errorf("viewer missing from their own authors list")
	}

	// familyIds narrows to the family branch: only the relative remains, the stranger
	// (explicit share) and the viewer (own) drop out.
	famAuthors, err := repo.ListAccessibleRecipeAuthors(viewer, nil, []uuid.UUID{groupID})
	if err != nil {
		t.Fatalf("authors familyIds: %v", err)
	}
	if len(famAuthors) != 1 || famAuthors[0].UserID != relative || famAuthors[0].Count != 2 {
		t.Errorf("familyIds authors = %+v, want just the relative with 2", famAuthors)
	}

	// The listing agrees with the count: authorIds=relative under familyIds yields 2.
	recs, total, err := repo.ListAccessibleRecipes(viewer, ListFilter{
		FamilyIDs: []uuid.UUID{groupID},
		AuthorIDs: []uuid.UUID{relative},
	}, nil)
	if err != nil || total != 2 || len(recs) != 2 {
		t.Fatalf("listing familyIds+authorIds: total=%d n=%d err=%v, want 2/2", total, len(recs), err)
	}
	for _, rec := range recs {
		if rec.UserID != relative {
			t.Errorf("authorIds leaked a recipe from %s", rec.UserID)
		}
	}

	// familyIds implies the family source: passing source=mine alongside must not
	// resurrect the viewer's own recipes.
	recs, _, err = repo.ListAccessibleRecipes(viewer, ListFilter{
		Sources:   []string{SourceMine},
		FamilyIDs: []uuid.UUID{groupID},
	}, nil)
	if err != nil {
		t.Fatalf("familyIds + source=mine: %v", err)
	}
	for _, rec := range recs {
		if rec.UserID == viewer {
			t.Error("familyIds must imply the family source, own recipe leaked")
		}
	}

	// An author the viewer cannot see yields an empty page, not an error (no oracle).
	_, total, err = repo.ListAccessibleRecipes(viewer, ListFilter{AuthorIDs: []uuid.UUID{uuid.New()}}, nil)
	if err != nil || total != 0 {
		t.Errorf("unknown author: total=%d err=%v, want 0/nil", total, err)
	}
}

// TestListCollectionAuthors covers the collections authors query and the collections
// familyIds / authorIds filters.
func TestListCollectionAuthors(t *testing.T) {
	repo, viewer := newTestRepo(t)
	relative := insertUser(t, repo.conn)

	tag := uuid.NewString()[:8]
	// The viewer's own, kept family-private so it never matches the family branch.
	if _, err := repo.CreateCollection(viewer, CollectionInput{
		Name: "ca-" + tag + "-mine", FamilyIDs: &[]uuid.UUID{},
	}); err != nil {
		t.Fatalf("create own collection: %v", err)
	}
	// The relative's, granted to the shared family group (created after the membership).
	groupID := makeFamilyWith(t, repo, viewer, relative)
	relCol, err := repo.CreateCollection(relative, CollectionInput{Name: "ca-" + tag + "-fam"})
	if err != nil {
		t.Fatalf("create relative collection: %v", err)
	}
	if err := repo.SetCollectionFamilyShares(relative, relCol, []uuid.UUID{groupID}); err != nil {
		t.Fatalf("SetCollectionFamilyShares: %v", err)
	}

	authors, err := repo.ListCollectionAuthors(viewer)
	if err != nil {
		t.Fatalf("ListCollectionAuthors: %v", err)
	}
	seen := map[uuid.UUID]int64{}
	for _, a := range authors {
		seen[a.UserID] = a.Count
	}
	if seen[relative] != 1 {
		t.Errorf("relative collection count = %d, want 1", seen[relative])
	}
	if seen[viewer] < 1 {
		t.Error("viewer missing from collection authors")
	}

	// familyIds narrows to the relative's family-granted collection.
	cols, total, err := repo.ListCollections(viewer, CollectionListFilter{
		Search: "ca-" + tag, FamilyIDs: []uuid.UUID{groupID},
	})
	if err != nil || total != 1 || len(cols) != 1 || cols[0].UserID != relative {
		t.Fatalf("collections familyIds: total=%d cols=%+v err=%v", total, cols, err)
	}

	// authorIds narrows to the viewer's own.
	cols, total, err = repo.ListCollections(viewer, CollectionListFilter{
		Search: "ca-" + tag, AuthorIDs: []uuid.UUID{viewer},
	})
	if err != nil || total != 1 || len(cols) != 1 || cols[0].UserID != viewer {
		t.Fatalf("collections authorIds: total=%d cols=%+v err=%v", total, cols, err)
	}
}
