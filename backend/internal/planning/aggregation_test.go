package planning

import (
	"slices"
	"testing"

	"github.com/google/uuid"
)

func ptr(f float64) *float64 { return &f }

func idPtr(u uuid.UUID) *uuid.UUID { return &u }

// item is a small helper to build a ShoppingListItem for the aggregation tests.
func item(name string, qty *float64, unit string, ing *uuid.UUID, recipe *uuid.UUID, recipeTitle string, checked bool) ShoppingListItem {
	return ShoppingListItem{
		ID:                uuid.New(),
		Name:              name,
		Quantity:          qty,
		Unit:              unit,
		Checked:           checked,
		IngredientID:      ing,
		SourceRecipeID:    recipe,
		SourceRecipeTitle: recipeTitle,
	}
}

func TestUnitFamily(t *testing.T) {
	cases := []struct {
		unit   string
		family string
		factor float64
		ok     bool
	}{
		{"g", "mass", 1, true},
		{"kg", "mass", 1000, true},
		{"mg", "mass", 0.001, true},
		{"ML", "volume", 1, true}, // case-insensitive
		{"l", "volume", 1000, true},
		{"cup", "", 0, false},
		{"piece", "", 0, false},
		{"", "", 0, false},
	}
	for _, c := range cases {
		family, factor, ok := unitFamily(c.unit)
		if family != c.family || factor != c.factor || ok != c.ok {
			t.Errorf("unitFamily(%q) = (%q, %v, %v), want (%q, %v, %v)",
				c.unit, family, factor, ok, c.family, c.factor, c.ok)
		}
	}
}

// TestAggregateSameUnit: 400g + 600g of the same ingredient sum to 1kg (pretty display).
func TestAggregateSameUnit(t *testing.T) {
	courgette := uuid.New()
	rA, rB := uuid.New(), uuid.New()
	items := []ShoppingListItem{
		item("Courgette", ptr(400), "g", &courgette, &rA, "Ratatouille", false),
		item("Courgette", ptr(600), "g", &courgette, &rB, "Gratin", false),
	}
	got := AggregateByIngredient(items)
	if len(got) != 1 {
		t.Fatalf("expected 1 aggregated group, got %d", len(got))
	}
	g := got[0]
	if !g.QuantityKnown || g.Quantity == nil || *g.Quantity != 1 || g.Unit != "kg" {
		t.Errorf("expected 1 kg, got quantity=%v unit=%q known=%v", g.Quantity, g.Unit, g.QuantityKnown)
	}
	if len(g.Sources) != 2 {
		t.Errorf("expected 2 sources, got %d", len(g.Sources))
	}
}

// TestAggregateRemainingQuantity: once some sources are checked, RemainingQuantity is the
// sum of the UNCHECKED sources (what is still to buy), in the total's unit.
func TestAggregateRemainingQuantity(t *testing.T) {
	courgette := uuid.New()
	rA, rB := uuid.New(), uuid.New()
	items := []ShoppingListItem{
		item("Courgette", ptr(1), "kg", &courgette, &rA, "A", true),  // bought
		item("Courgette", ptr(2), "kg", &courgette, &rB, "B", false), // still to buy
	}
	g := AggregateByIngredient(items)[0]
	if g.Quantity == nil || *g.Quantity != 3 || g.Unit != "kg" {
		t.Fatalf("total = %v %q, want 3 kg", g.Quantity, g.Unit)
	}
	if !g.RemainingKnown || g.RemainingQuantity == nil || *g.RemainingQuantity != 2 {
		t.Fatalf("remaining = %v known=%v, want 2 kg", g.RemainingQuantity, g.RemainingKnown)
	}
	if g.Checked {
		t.Error("line should not be fully checked")
	}

	// Everything checked → remaining 0.
	allChecked := []ShoppingListItem{
		item("Courgette", ptr(1), "kg", &courgette, &rA, "A", true),
		item("Courgette", ptr(2), "kg", &courgette, &rB, "B", true),
	}
	g = AggregateByIngredient(allChecked)[0]
	if !g.Checked || g.RemainingQuantity == nil || *g.RemainingQuantity != 0 {
		t.Fatalf("all-checked remaining = %v checked=%v, want 0", g.RemainingQuantity, g.Checked)
	}

	// An unchecked source with no quantity ("to taste") makes the remaining unknown, even
	// though the checked line is quantified.
	mixed := []ShoppingListItem{
		item("Salt", ptr(5), "g", nil, &rA, "A", true),
		item("Salt", nil, "g", nil, &rB, "B", false),
	}
	g = AggregateByIngredient(mixed)[0]
	if g.RemainingKnown || g.RemainingQuantity != nil {
		t.Fatalf("remaining should be unknown, got %v known=%v", g.RemainingQuantity, g.RemainingKnown)
	}
}

// TestAggregateMetricNormalization: 400g (recipe A) + 0.6kg (recipe B) merge into 1kg.
func TestAggregateMetricNormalization(t *testing.T) {
	courgette := uuid.New()
	rA, rB := uuid.New(), uuid.New()
	items := []ShoppingListItem{
		item("Courgette", ptr(400), "g", &courgette, &rA, "A", false),
		item("Courgette", ptr(0.6), "kg", &courgette, &rB, "B", false),
	}
	got := AggregateByIngredient(items)
	if len(got) != 1 {
		t.Fatalf("expected 1 group after metric normalization, got %d", len(got))
	}
	if got[0].Quantity == nil || *got[0].Quantity != 1 || got[0].Unit != "kg" {
		t.Errorf("expected 1 kg, got quantity=%v unit=%q", got[0].Quantity, got[0].Unit)
	}
}

// TestAggregateNonConvertibleUnitsSeparate: the same ingredient across recipes in g and
// in "clove" aggregate within each unit but stay two separate lines.
func TestAggregateNonConvertibleUnitsSeparate(t *testing.T) {
	garlic := uuid.New()
	rA, rB := uuid.New(), uuid.New()
	items := []ShoppingListItem{
		item("Garlic", ptr(10), "g", &garlic, &rA, "A", false),
		item("Garlic", ptr(10), "g", &garlic, &rB, "B", false),
		item("Garlic", ptr(2), "clove", &garlic, &rA, "A", false),
		item("Garlic", ptr(2), "clove", &garlic, &rB, "B", false),
	}
	got := AggregateByIngredient(items)
	if len(got) != 2 {
		t.Fatalf("expected 2 groups (g vs clove), got %d", len(got))
	}
}

// TestAggregateUnknownQuantity: a nil quantity contribution (across recipes) makes the
// total unknown but keeps the sources.
func TestAggregateUnknownQuantity(t *testing.T) {
	salt := uuid.New()
	rA, rB := uuid.New(), uuid.New()
	items := []ShoppingListItem{
		item("Salt", ptr(5), "g", &salt, &rA, "A", false),
		item("Salt", nil, "g", &salt, &rB, "B", false), // "to taste"
	}
	got := AggregateByIngredient(items)
	if len(got) != 1 {
		t.Fatalf("expected 1 group, got %d", len(got))
	}
	if got[0].QuantityKnown || got[0].Quantity != nil {
		t.Errorf("expected unknown quantity, got known=%v quantity=%v", got[0].QuantityKnown, got[0].Quantity)
	}
	if len(got[0].Sources) != 2 {
		t.Errorf("expected 2 sources retained, got %d", len(got[0].Sources))
	}
}

// TestAggregateManualByName: manual items (no ingredient id) merge on their lowercased
// name, like anything else.
func TestAggregateManualByName(t *testing.T) {
	items := []ShoppingListItem{
		item("Tomatoes", ptr(2), "piece", nil, nil, "", false),
		item("tomatoes", ptr(3), "piece", nil, nil, "", false),
	}
	got := AggregateByIngredient(items)
	if len(got) != 1 {
		t.Fatalf("expected manual items to merge by name, got %d lines", len(got))
	}
	if got[0].Quantity == nil || *got[0].Quantity != 5 {
		t.Errorf("expected 5 pieces, got %v", got[0].Quantity)
	}
}

// TestAggregateMergesAnyContext: an ingredient that matches is summed no matter the
// context — across recipes, twice within one recipe, and a manual add all fold into one
// line.
func TestAggregateMergesAnyContext(t *testing.T) {
	courgette := uuid.New()
	rA, rB := uuid.New(), uuid.New()
	items := []ShoppingListItem{
		item("Courgette", ptr(400), "g", &courgette, &rA, "A", false),
		item("Courgette", ptr(100), "g", &courgette, &rA, "A", false), // same recipe again
		item("Courgette", ptr(600), "g", &courgette, &rB, "B", false),
		item("Courgette", ptr(0.9), "kg", &courgette, nil, "", false), // manual, kg
	}
	got := AggregateByIngredient(items)
	if len(got) != 1 {
		t.Fatalf("expected everything to merge into 1 line, got %d", len(got))
	}
	// 400 + 100 + 600 + 900 = 2000 g = 2 kg.
	if got[0].Quantity == nil || *got[0].Quantity != 2 || got[0].Unit != "kg" || len(got[0].Sources) != 4 {
		t.Errorf("merged line = %+v, want 2 kg with 4 sources", got[0])
	}
}

// TestAggregateAlphabeticalAndChecked: groups sorted by name; checked only when all checked.
func TestAggregateAlphabeticalAndChecked(t *testing.T) {
	items := []ShoppingListItem{
		item("Zucchini", ptr(1), "kg", idPtr(uuid.New()), nil, "", true),
		item("Apple", ptr(2), "piece", idPtr(uuid.New()), nil, "", true),
		item("Apple", ptr(1), "piece", nil, nil, "", false), // note: different id/name key
	}
	got := AggregateByIngredient(items)
	if got[0].Name != "Apple" || got[len(got)-1].Name != "Zucchini" {
		t.Errorf("expected alphabetical order, got %q..%q", got[0].Name, got[len(got)-1].Name)
	}
	// Zucchini is a single checked item → checked.
	var zucchini *AggregatedIngredient
	for i := range got {
		if got[i].Name == "Zucchini" {
			zucchini = &got[i]
		}
	}
	if zucchini == nil || !zucchini.Checked {
		t.Errorf("expected Zucchini group to be checked")
	}
}

// TestAggregateManualMergesWithRecipe: a manual entry and a recipe line for the same
// ingredient name merge into one line even if the manual item has no ingredient id.
func TestAggregateManualMergesWithRecipe(t *testing.T) {
	courgette := uuid.New()
	rA := uuid.New()
	items := []ShoppingListItem{
		item("Courgette", ptr(1), "kg", &courgette, &rA, "test", false), // recipe, with id
		item("Courgette", ptr(2), "g", nil, nil, "", false),             // manual, NO id
	}
	got := AggregateByIngredient(items)
	if len(got) != 1 {
		t.Fatalf("expected manual + recipe to merge into 1 line, got %d", len(got))
	}
	if got[0].Quantity == nil || *got[0].Quantity != 1.002 || got[0].Unit != "kg" || len(got[0].Sources) != 2 {
		t.Errorf("merged line = %+v, want 1.002 kg with 2 sources", got[0])
	}
	if got[0].IngredientID == nil || *got[0].IngredientID != courgette {
		t.Errorf("expected the known ingredient id to surface, got %v", got[0].IngredientID)
	}
}

// TestGroupByRecipe: items group by source recipe (manual bucket last) and are
// aggregated within each group.
func TestGroupByRecipe(t *testing.T) {
	rA, rB := uuid.New(), uuid.New()
	courgette := uuid.New()
	items := []ShoppingListItem{
		item("Onion", ptr(1), "piece", nil, &rB, "Zuppa", false),
		item("Carrot", ptr(2), "piece", nil, &rA, "Aioli", false),
		// Same recipe, same ingredient twice → must collapse within the group.
		item("Courgette", ptr(1), "kg", &courgette, &rA, "Aioli", false),
		item("Courgette", ptr(2), "g", &courgette, &rA, "Aioli", false),
		// Manual bucket, same ingredient twice → must collapse too.
		item("Bread", ptr(1), "piece", nil, nil, "", false),
		item("Bread", ptr(1), "piece", nil, nil, "", false),
	}
	got := GroupByRecipe(items)
	if len(got) != 3 {
		t.Fatalf("expected 3 groups, got %d", len(got))
	}
	if got[0].RecipeTitle != "Aioli" || got[1].RecipeTitle != "Zuppa" {
		t.Errorf("expected recipe groups sorted by title, got %q then %q", got[0].RecipeTitle, got[1].RecipeTitle)
	}
	if got[2].RecipeID != nil {
		t.Errorf("expected manual bucket last, got %v", got[2].RecipeID)
	}
	// Aioli aggregates its two courgette lines into 1.002 kg (+ carrot) → 2 ingredients.
	if len(got[0].Ingredients) != 2 {
		t.Fatalf("Aioli ingredients = %d, want 2 (carrot + merged courgette)", len(got[0].Ingredients))
	}
	var courgetteLine *AggregatedIngredient
	for i := range got[0].Ingredients {
		if got[0].Ingredients[i].Name == "Courgette" {
			courgetteLine = &got[0].Ingredients[i]
		}
	}
	if courgetteLine == nil || courgetteLine.Quantity == nil || *courgetteLine.Quantity != 1.002 {
		t.Errorf("within-recipe courgette = %+v, want 1.002 kg", courgetteLine)
	}
	// Manual bucket: two breads collapse into one line of 2 pieces.
	if len(got[2].Ingredients) != 1 || got[2].Ingredients[0].Quantity == nil || *got[2].Ingredients[0].Quantity != 2 {
		t.Errorf("manual bread = %+v, want single line of 2", got[2].Ingredients)
	}
}

// Accented names sort next to their base letter, not after "z".
func TestSortIgnoresAccentsAndCase(t *testing.T) {
	rA, rB, rC := uuid.New(), uuid.New(), uuid.New()
	items := []ShoppingListItem{
		item("Yaourt", nil, "", nil, &rA, "Velouté", false),
		item("épinards", nil, "", nil, &rB, "Éclairs", false),
		item("Farine", nil, "", nil, &rC, "flan", false),
		item("Eau", nil, "", nil, &rC, "flan", false),
	}
	var names, titles []string
	for _, ing := range AggregateByIngredient(items) {
		names = append(names, ing.Name)
	}
	for _, g := range GroupByRecipe(items) {
		titles = append(titles, g.RecipeTitle)
	}
	if want := []string{"Eau", "épinards", "Farine", "Yaourt"}; !slices.Equal(names, want) {
		t.Errorf("ingredients = %v, want %v", names, want)
	}
	if want := []string{"Éclairs", "flan", "Velouté"}; !slices.Equal(titles, want) {
		t.Errorf("recipes = %v, want %v", titles, want)
	}
}
