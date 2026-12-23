package recipes

import (
	"testing"

	"github.com/google/uuid"
)

// TestRepoSearchIgnoresAccents covers the free-text searches: accents are ignored both
// ways, and a recipe is also found by its ingredients.
func TestRepoSearchIgnoresAccents(t *testing.T) {
	repo, uid := newTestRepo(t)
	unique := uuid.New().String()

	in := RecipeInput{
		Title:       "Crêpes",
		Status:      StatusPublished,
		Ingredients: []IngredientInput{{Name: "Œuf " + unique}, {Name: "Pâte " + unique}},
	}
	in.Normalize()
	if _, err := repo.Create(uid, in); err != nil {
		t.Fatalf("Create: %v", err)
	}
	for q, want := range map[string]int64{
		"crepe": 1, "CRÊPE": 1, "crèpe": 1, "oeuf": 1, "pate": 1, unique: 1, "courgette": 0,
	} {
		items, total, err := repo.List(uid, ListFilter{Search: q})
		if err != nil || total != want || int64(len(items)) != want {
			t.Errorf("search %q = %d recipes, total %d (err %v), want %d", q, len(items), total, err, want)
		}
	}

	if got, err := repo.ListIngredients("pate "+unique, 10); err != nil || len(got) != 1 {
		t.Errorf("ingredient search = %+v (err %v), want 1", got, err)
	}
	if got, _, err := repo.ListIngredientStats(LibraryFilter{Search: "pate " + unique}); err != nil || len(got) != 1 {
		t.Errorf("ingredient admin search = %+v (err %v), want 1", got, err)
	}

	if _, err := repo.CreateCollection(uid, CollectionInput{Name: "Été", Description: "Goûter"}); err != nil {
		t.Fatalf("CreateCollection: %v", err)
	}
	for _, q := range []string{"ete", "gouter"} {
		if got, _, err := repo.ListCollections(uid, CollectionListFilter{Search: q}); err != nil || len(got) != 1 {
			t.Errorf("collection search %q = %+v (err %v), want 1", q, got, err)
		}
	}
}
