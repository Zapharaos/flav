package recipes

import "testing"

func fptr(v float64) *float64 { return &v }

func TestScaled(t *testing.T) {
	base := RecipeWithRelations{
		Recipe: Recipe{
			Servings:  4,
			Nutrition: Nutrition{CaloriesKcal: fptr(200), ProteinG: nil},
		},
		Ingredients: []RecipeIngredient{
			{Quantity: fptr(400)},
			{Quantity: nil, Unit: "pinch"},
		},
	}

	got := base.Scaled(2)

	if got.Servings != 2 {
		t.Errorf("Servings = %d, want 2", got.Servings)
	}
	if *got.Ingredients[0].Quantity != 200 {
		t.Errorf("ingredient[0] = %v, want 200", *got.Ingredients[0].Quantity)
	}
	if got.Ingredients[1].Quantity != nil {
		t.Errorf("nil quantity should stay nil, got %v", *got.Ingredients[1].Quantity)
	}
	if *got.CaloriesKcal != 100 {
		t.Errorf("calories = %v, want 100", *got.CaloriesKcal)
	}

	// The original must be untouched (no aliasing through the embedded Nutrition pointers
	// or the shared ingredient backing array).
	if *base.Ingredients[0].Quantity != 400 {
		t.Errorf("original ingredient mutated: %v", *base.Ingredients[0].Quantity)
	}
	if *base.CaloriesKcal != 200 {
		t.Errorf("original calories mutated: %v", *base.CaloriesKcal)
	}
}

func TestScaledNonPositiveOrZeroServings(t *testing.T) {
	// target <= 0 leaves quantities as-is and preserves the recipe's own servings.
	base := RecipeWithRelations{
		Recipe:      Recipe{Servings: 4},
		Ingredients: []RecipeIngredient{{Quantity: fptr(400)}},
	}
	got := base.Scaled(0)
	if got.Servings != 4 {
		t.Errorf("Servings = %d, want 4 (unchanged)", got.Servings)
	}
	if *got.Ingredients[0].Quantity != 400 {
		t.Errorf("quantity = %v, want 400 (unchanged)", *got.Ingredients[0].Quantity)
	}

	// A recipe with 0 servings can't derive a factor: quantities stay as-is.
	zero := RecipeWithRelations{
		Recipe:      Recipe{Servings: 0},
		Ingredients: []RecipeIngredient{{Quantity: fptr(400)}},
	}
	if got := zero.Scaled(2); *got.Ingredients[0].Quantity != 400 {
		t.Errorf("quantity = %v, want 400 (factor 1 guard)", *got.Ingredients[0].Quantity)
	}
}
