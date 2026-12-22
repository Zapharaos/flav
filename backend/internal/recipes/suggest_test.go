package recipes

import (
	"math/rand"
	"testing"
	"time"

	"github.com/google/uuid"
)

// mkRecipe builds a minimal RecipeWithRelations for the scorer tests.
func mkRecipe(title, course string, cuisine *uuid.UUID, favorite bool, ingredients ...string) RecipeWithRelations {
	rec := RecipeWithRelations{}
	rec.ID = uuid.New()
	rec.Title = title
	rec.Course = course
	rec.CuisineID = cuisine
	rec.IsFavorite = favorite
	for _, name := range ingredients {
		rec.Ingredients = append(rec.Ingredients, RecipeIngredient{Name: name})
	}
	return rec
}

func findIndex(list []SuggestedRecipe, id uuid.UUID) int {
	for i := range list {
		if list[i].ID == id {
			return i
		}
	}
	return -1
}

// TestSuggestNoveltyOrder verifies never-cooked ranks above cooked-long-ago, which ranks
// above cooked-recently, with the right reason codes.
func TestSuggestNoveltyOrder(t *testing.T) {
	now := time.Date(2026, 7, 8, 12, 0, 0, 0, time.UTC)

	never := mkRecipe("Never", "main", nil, false, "a")
	longAgo := mkRecipe("LongAgo", "starter", nil, false, "b")
	recent := mkRecipe("Recent", "dessert", nil, false, "c")

	lastCooked := map[uuid.UUID]time.Time{
		longAgo.ID: now.AddDate(0, 0, -120), // 120 days
		recent.ID:  now.AddDate(0, 0, -2),   // 2 days
	}

	params := DefaultSuggestParams(now) // deterministic (no Rand)
	out := SuggestRecipes([]RecipeWithRelations{recent, longAgo, never}, nil, lastCooked, params, 3)

	if len(out) != 3 {
		t.Fatalf("want 3 suggestions, got %d", len(out))
	}
	if out[0].ID != never.ID || out[1].ID != longAgo.ID || out[2].ID != recent.ID {
		t.Fatalf("novelty order = [%s, %s, %s]", out[0].Title, out[1].Title, out[2].Title)
	}
	if out[0].Reason != ReasonNeverCooked || out[1].Reason != ReasonLongAgo || out[2].Reason != ReasonRecent {
		t.Fatalf("reasons = [%s, %s, %s]", out[0].Reason, out[1].Reason, out[2].Reason)
	}
	if out[0].LastCookedAt != nil {
		t.Errorf("never-cooked should have nil LastCookedAt")
	}
	if out[2].LastCookedAt == nil {
		t.Errorf("recent should carry LastCookedAt")
	}
}

// TestSuggestFavoriteNudge verifies a favorite outranks a non-favorite of equal novelty,
// but does not override a stronger novelty signal.
func TestSuggestFavoriteNudge(t *testing.T) {
	now := time.Now()
	fav := mkRecipe("Fav", "main", nil, true, "a")
	plain := mkRecipe("Plain", "starter", nil, false, "b")
	// Both never cooked → favorite breaks the tie.
	out := SuggestRecipes([]RecipeWithRelations{plain, fav}, nil, nil, DefaultSuggestParams(now), 2)
	if out[0].ID != fav.ID {
		t.Fatalf("favorite should rank first among equal novelty, got %s", out[0].Title)
	}

	// A favorite cooked recently must NOT beat a never-cooked non-favorite.
	favRecent := mkRecipe("FavRecent", "main", nil, true, "a")
	neverPlain := mkRecipe("NeverPlain", "starter", nil, false, "b")
	lastCooked := map[uuid.UUID]time.Time{favRecent.ID: now.AddDate(0, 0, -1)}
	out = SuggestRecipes([]RecipeWithRelations{favRecent, neverPlain}, nil, lastCooked, DefaultSuggestParams(now), 2)
	if out[0].ID != neverPlain.ID {
		t.Fatalf("never-cooked should beat a recently-cooked favorite, got %s", out[0].Title)
	}
}

// TestSuggestDiversityIngredients verifies that among equally-novel candidates, the batch
// avoids picking a near-duplicate (shared ingredients) right after its twin.
func TestSuggestDiversityIngredients(t *testing.T) {
	now := time.Now()
	// A and A2 share all ingredients; B is unrelated. All never cooked.
	a := mkRecipe("A", "main", nil, false, "chicken", "rice", "curry")
	a2 := mkRecipe("A2", "main", nil, false, "chicken", "rice", "curry")
	b := mkRecipe("B", "dessert", nil, false, "flour", "sugar", "egg")

	out := SuggestRecipes([]RecipeWithRelations{a, a2, b}, nil, nil, DefaultSuggestParams(now), 3)
	if len(out) != 3 {
		t.Fatalf("want 3, got %d", len(out))
	}
	// Whichever of A/A2 is first, its twin must be pushed to last (after B).
	iA, iA2, iB := findIndex(out, a.ID), findIndex(out, a2.ID), findIndex(out, b.ID)
	first, twin := iA, iA2
	if iA2 < iA {
		first, twin = iA2, iA
	}
	if !(first == 0 && iB == 1 && twin == 2) {
		t.Fatalf("diversity: expected twin last (B between), got A=%d A2=%d B=%d", iA, iA2, iB)
	}
}

// TestSuggestDiversityContext verifies suggestions vary away from the recipes already in
// the context (plan/list): a candidate sharing everything with a context recipe is
// penalized versus an unrelated one.
func TestSuggestDiversityContext(t *testing.T) {
	now := time.Now()
	ctx := mkRecipe("InPlan", "main", nil, false, "chicken", "rice", "curry")
	similar := mkRecipe("Similar", "main", nil, false, "chicken", "rice", "curry")
	different := mkRecipe("Different", "dessert", nil, false, "flour", "sugar")

	out := SuggestRecipes([]RecipeWithRelations{similar, different}, []RecipeWithRelations{ctx}, nil, DefaultSuggestParams(now), 2)
	if out[0].ID != different.ID {
		t.Fatalf("suggestion should diversify away from the context recipe, got %s first", out[0].Title)
	}
}

// TestSuggestStochasticVariety verifies that with a Rand set (production mode) successive
// calls do not always return the same first suggestion, while the deterministic mode
// (no Rand) is stable across calls.
func TestSuggestStochasticVariety(t *testing.T) {
	now := time.Now()
	// A pool of distinct never-cooked recipes (different courses/ingredients so diversity
	// does not force a single fixed order).
	courses := []string{"main", "starter", "dessert", "side", "drink", "snack", "main", "dessert"}
	pool := make([]RecipeWithRelations, 0, len(courses))
	for i, c := range courses {
		pool = append(pool, mkRecipe(string(rune('A'+i)), c, nil, false, string(rune('a'+i)), "shared"+c))
	}

	// Deterministic: identical output every call.
	det := DefaultSuggestParams(now)
	first := SuggestRecipes(pool, nil, nil, det, 5)
	for i := 0; i < 3; i++ {
		again := SuggestRecipes(pool, nil, nil, det, 5)
		for j := range first {
			if first[j].ID != again[j].ID {
				t.Fatalf("deterministic mode should be stable, diverged at %d", j)
			}
		}
	}

	// Stochastic: across many runs (each with its own seed, as the handler does) the top
	// pick should vary.
	firsts := map[uuid.UUID]struct{}{}
	for i := 0; i < 30; i++ {
		p := DefaultSuggestParams(now)
		p.Rand = rand.New(rand.NewSource(int64(i) + 1))
		out := SuggestRecipes(pool, nil, nil, p, 5)
		if len(out) != 5 {
			t.Fatalf("want 5 suggestions, got %d", len(out))
		}
		firsts[out[0].ID] = struct{}{}
	}
	if len(firsts) < 2 {
		t.Fatalf("stochastic selection should vary the top pick across calls, saw %d distinct", len(firsts))
	}
}

func TestJaccard(t *testing.T) {
	a := map[string]struct{}{"x": {}, "y": {}, "z": {}}
	b := map[string]struct{}{"y": {}, "z": {}, "w": {}}
	// intersection {y,z}=2, union {x,y,z,w}=4 → 0.5
	if got := jaccard(a, b); got != 0.5 {
		t.Errorf("jaccard = %v, want 0.5", got)
	}
	if got := jaccard(a, nil); got != 0 {
		t.Errorf("jaccard with empty = %v, want 0", got)
	}
	if got := jaccard(a, a); got != 1 {
		t.Errorf("jaccard identical = %v, want 1", got)
	}
}
