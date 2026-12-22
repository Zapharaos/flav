package recipes

// This file holds the pure, DB-free logic that rescales a recipe's quantitative
// fields to a target number of servings — used by the recipe preview endpoint. It
// mirrors planning.ScaleFactor (kept independent because recipes must not depend on
// planning), but applies the factor to the recipe itself rather than to shopping-list
// items.

// scaleFactor returns the multiplier to rescale a recipe from its own servings to a
// target number of persons. A non-positive target or recipeServings yields 1, so
// quantities are copied unchanged rather than divided by zero.
func scaleFactor(target, recipeServings int) float64 {
	if target <= 0 || recipeServings <= 0 {
		return 1
	}
	return float64(target) / float64(recipeServings)
}

// scaledPtr returns a NEW pointer holding v*factor, or nil if v is nil. It never mutates
// through v: the embedded Nutrition struct is copied by value into the returned recipe,
// so its pointers still alias the caller's cached recipe — writing through them would
// corrupt it.
func scaledPtr(v *float64, factor float64) *float64 {
	if v == nil {
		return nil
	}
	scaled := *v * factor
	return &scaled
}

// Scaled returns a copy of the recipe with its ingredient quantities and nutrition
// values rescaled to targetServings, and Servings set to the target. Non-quantitative
// fields (times, steps, unit strings, notes) are left unchanged; nil quantities stay
// nil. A non-positive target (or a recipe with non-positive servings) leaves quantities
// as-is and only clamps Servings to a sensible value.
func (r RecipeWithRelations) Scaled(targetServings int) RecipeWithRelations {
	factor := scaleFactor(targetServings, r.Servings)

	// Deep-copy the ingredient slice so callers' cached recipe is untouched.
	ingredients := make([]RecipeIngredient, len(r.Ingredients))
	copy(ingredients, r.Ingredients)
	for i := range ingredients {
		if ingredients[i].Quantity != nil {
			q := *ingredients[i].Quantity * factor
			ingredients[i].Quantity = &q
		}
	}
	r.Ingredients = ingredients

	// Nutrition is embedded by value in Recipe, so mutating r's fields is local to the
	// returned copy.
	r.CaloriesKcal = scaledPtr(r.CaloriesKcal, factor)
	r.ProteinG = scaledPtr(r.ProteinG, factor)
	r.CarbsG = scaledPtr(r.CarbsG, factor)
	r.FatG = scaledPtr(r.FatG, factor)
	r.SaturatedFatG = scaledPtr(r.SaturatedFatG, factor)
	r.SugarG = scaledPtr(r.SugarG, factor)
	r.FiberG = scaledPtr(r.FiberG, factor)
	r.SaltG = scaledPtr(r.SaltG, factor)

	if targetServings > 0 {
		r.Servings = targetServings
	}
	return r
}
