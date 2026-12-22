package recipes

import (
	"testing"

	"github.com/google/uuid"
)

// TestRepoIngredientStatsAndMerge covers usage counting and the merge/dedup flow
// for the shared ingredient library.
func TestRepoIngredientStatsAndMerge(t *testing.T) {
	repo, uid := newTestRepo(t)
	suffix := uuid.New().String()[:8]
	nameA := "IngA-" + suffix
	nameB := "IngB-" + suffix

	aID, err := repo.ResolveIngredient(uid, nameA)
	if err != nil {
		t.Fatalf("ResolveIngredient A: %v", err)
	}
	bID, err := repo.ResolveIngredient(uid, nameB)
	if err != nil {
		t.Fatalf("ResolveIngredient B: %v", err)
	}

	// A recipe that uses B (twice, to prove usage counts DISTINCT recipes).
	in := RecipeInput{
		Title:       "Merge me",
		Ingredients: []IngredientInput{{Name: nameB}, {Name: nameB, Unit: "g"}},
	}
	in.Normalize()
	recipeID, err := repo.Create(uid, in)
	if err != nil {
		t.Fatalf("Create: %v", err)
	}

	if stat, found, _ := repo.GetIngredientStat(bID); !found || stat.UsageCount != 1 {
		t.Fatalf("B usage = %d (found=%v), want 1", stat.UsageCount, found)
	}
	if stat, _, _ := repo.GetIngredientStat(aID); stat.UsageCount != 0 {
		t.Fatalf("A usage = %d, want 0", stat.UsageCount)
	}

	// Merge B into A: the recipe's lines move to A and B disappears.
	if err := repo.MergeIngredients(bID, aID); err != nil {
		t.Fatalf("MergeIngredients: %v", err)
	}
	if _, found, _ := repo.GetIngredientStat(bID); found {
		t.Error("source ingredient still exists after merge")
	}
	if stat, found, _ := repo.GetIngredientStat(aID); !found || stat.UsageCount != 1 {
		t.Errorf("A usage after merge = %d (found=%v), want 1", stat.UsageCount, found)
	}
	rec, _, _ := repo.Get(uid, recipeID)
	for _, line := range rec.Ingredients {
		if line.IngredientID != aID {
			t.Errorf("recipe line still points to %s, want %s", line.IngredientID, aID)
		}
	}

	// Guards.
	if err := repo.MergeIngredients(aID, aID); err != ErrLibraryMergeSelf {
		t.Errorf("self-merge = %v, want ErrLibraryMergeSelf", err)
	}
	if err := repo.MergeIngredients(aID, uuid.New()); err != ErrLibraryMergeTargetNotFound {
		t.Errorf("missing target = %v, want ErrLibraryMergeTargetNotFound", err)
	}
	if err := repo.MergeIngredients(uuid.New(), aID); err != ErrIngredientNotFound {
		t.Errorf("missing source = %v, want ErrIngredientNotFound", err)
	}
}

// TestRepoUtensilMergeDedupesLinks verifies that merging a utensil used by the same
// recipe as its target does not create a duplicate link (PK conflict handled).
func TestRepoUtensilMergeDedupesLinks(t *testing.T) {
	repo, uid := newTestRepo(t)
	suffix := uuid.New().String()[:8]
	nameA := "UtA-" + suffix
	nameB := "UtB-" + suffix

	aID, _ := repo.ResolveUtensil(uid, nameA)
	bID, _ := repo.ResolveUtensil(uid, nameB)

	// One recipe links BOTH utensils.
	in := RecipeInput{Title: "Two utensils", Utensils: []UtensilInput{{Name: nameA}, {Name: nameB}}}
	in.Normalize()
	recipeID, err := repo.Create(uid, in)
	if err != nil {
		t.Fatalf("Create: %v", err)
	}

	if err := repo.MergeUtensils(bID, aID); err != nil {
		t.Fatalf("MergeUtensils: %v", err)
	}

	rec, _, _ := repo.Get(uid, recipeID)
	countA := 0
	for _, u := range rec.Utensils {
		if u.UtensilID == bID {
			t.Error("recipe still links the merged-away utensil")
		}
		if u.UtensilID == aID {
			countA++
		}
	}
	if countA != 1 {
		t.Errorf("target utensil linked %d times, want exactly 1 (deduped)", countA)
	}
	if stat, found, _ := repo.GetUtensilStat(aID); !found || stat.UsageCount != 1 {
		t.Errorf("A usage after merge = %d (found=%v), want 1", stat.UsageCount, found)
	}
}

// TestRepoLibraryStatsFilters covers the search + unused-only listing filters.
func TestRepoLibraryStatsFilters(t *testing.T) {
	repo, uid := newTestRepo(t)
	suffix := uuid.New().String()[:8]
	used := "Used-" + suffix
	orphan := "Orphan-" + suffix

	repo.ResolveIngredient(uid, orphan) //nolint:errcheck // referenced by no recipe
	in := RecipeInput{Title: "Uses one", Ingredients: []IngredientInput{{Name: used}}}
	in.Normalize()
	if _, err := repo.Create(uid, in); err != nil {
		t.Fatalf("Create: %v", err)
	}

	// Search narrows to our two suffixed entries.
	all, total, err := repo.ListIngredientStats(LibraryFilter{Search: suffix})
	if err != nil {
		t.Fatalf("ListIngredientStats: %v", err)
	}
	if total != 2 || len(all) != 2 {
		t.Fatalf("search total = %d (n=%d), want 2", total, len(all))
	}

	// Unused-only keeps just the orphan.
	unused, total, err := repo.ListIngredientStats(LibraryFilter{Search: suffix, UnusedOnly: true})
	if err != nil {
		t.Fatalf("ListIngredientStats unused: %v", err)
	}
	if total != 1 || len(unused) != 1 || unused[0].Name != orphan {
		t.Fatalf("unused filter: total=%d n=%d first=%q, want 1/%q", total, len(unused), firstName(unused), orphan)
	}
	if unused[0].UsageCount != 0 {
		t.Errorf("orphan usage = %d, want 0", unused[0].UsageCount)
	}
}

func firstName(s []LibraryStat) string {
	if len(s) == 0 {
		return ""
	}
	return s[0].Name
}

// TestRepoUtensilImages covers the utensil image table + the LibraryHasImage helper.
func TestRepoUtensilImages(t *testing.T) {
	repo, uid := newTestRepo(t)
	utID, err := repo.ResolveUtensil(uid, "Peeler-"+uuid.New().String()[:8])
	if err != nil {
		t.Fatalf("ResolveUtensil: %v", err)
	}

	if has, _ := repo.LibraryHasImage(LibraryUtensil, utID); has {
		t.Fatal("new utensil should have no image")
	}

	img := UtensilImage{
		ID: uuid.New(), UtensilID: utID, FileName: "peeler.jpg",
		StorageKey: "utensils/" + utID.String() + "/x.jpg", MimeType: "image/jpeg", SizeBytes: 123,
	}
	if err := repo.CreateUtensilImage(img); err != nil {
		t.Fatalf("CreateUtensilImage: %v", err)
	}

	if has, _ := repo.LibraryHasImage(LibraryUtensil, utID); !has {
		t.Error("utensil should now report an image")
	}
	list, err := repo.ListUtensilImages(utID)
	if err != nil || len(list) != 1 {
		t.Fatalf("ListUtensilImages: n=%d err=%v", len(list), err)
	}

	// Inserting an image for a missing utensil is rejected by the INSERT ... SELECT.
	orphan := UtensilImage{ID: uuid.New(), UtensilID: uuid.New(), FileName: "x", StorageKey: "k"}
	if err := repo.CreateUtensilImage(orphan); err != ErrUtensilNotFound {
		t.Errorf("orphan image = %v, want ErrUtensilNotFound", err)
	}

	if _, err := repo.DeleteUtensilImage(img.ID); err != nil {
		t.Fatalf("DeleteUtensilImage: %v", err)
	}
	if has, _ := repo.LibraryHasImage(LibraryUtensil, utID); has {
		t.Error("image should be gone after delete")
	}
}
