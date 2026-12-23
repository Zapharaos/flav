// Package shopping turns recipes and meal plans into shopping-list items, for the HTTP
// handlers and the MCP tools. It keeps the planning package free of the recipe schema.
package shopping

import (
	"github.com/Zapharaos/flav/backend/internal/planning"
	"github.com/Zapharaos/flav/backend/internal/recipes"
	"github.com/google/uuid"
)

// RecipeItems flattens a recipe's ingredient lines into shopping-list item inputs,
// carrying each line's source (the global ingredient id and the recipe id + title
// snapshot) so the read side can group by recipe and aggregate by ingredient. Positions
// are assigned by AddShoppingListItems (appended after the list's existing items). Each
// known quantity is scaled to servings, the number of persons (nil = the recipe's own
// servings); a nil quantity ("to taste") stays nil.
func RecipeItems(rec recipes.RecipeWithRelations, servings *int) []planning.ShoppingListItemInput {
	scale := planning.ScaleFactor(servings, rec.Servings)
	recipeID := rec.ID
	// Snapshot the cover image so RecipeGroup can expose it without a live recipe lookup.
	var coverImageID *uuid.UUID
	for i := range rec.Images {
		if rec.Images[i].Role == recipes.ImageCover {
			id := rec.Images[i].ID
			coverImageID = &id
			break
		}
	}
	sv := &rec.Servings
	if servings != nil {
		sv = servings
	}
	if *sv <= 0 {
		sv = nil // a recipe without a number of persons: the column only takes positive ones
	}
	items := make([]planning.ShoppingListItemInput, 0, len(rec.Ingredients))
	for _, ing := range rec.Ingredients {
		ingredientID := ing.IngredientID
		quantity := ing.Quantity
		if quantity != nil && scale != 1 {
			scaled := *quantity * scale
			quantity = &scaled
		}
		items = append(items, planning.ShoppingListItemInput{
			Name:                 ing.Name,
			Quantity:             quantity,
			Unit:                 ing.Unit,
			IngredientID:         &ingredientID,
			SourceRecipeID:       &recipeID,
			SourceRecipeTitle:    rec.Title,
			SourceRecipeImageID:  coverImageID,
			SourceRecipeServings: sv,
		})
	}
	return items
}

// MealPlanItems resolves every recipe entry of a meal plan (with the plan owner's access,
// which covers the owner's own and shared recipes referenced by the plan) into enriched
// shopping-list item inputs. Each recipe's quantities are scaled to the entry's servings
// override when set (otherwise the recipe's own servings). Free-text entries and recipes
// the owner can no longer access are skipped, as are drafts the actor does not own.
func MealPlanItems(actorID uuid.UUID, plan planning.MealPlanDetail) ([]planning.ShoppingListItemInput, error) {
	var items []planning.ShoppingListItemInput
	for _, e := range plan.Entries {
		if e.RecipeID == nil {
			continue
		}
		rec, _, ok, err := recipes.R().GetSharedRecipe(plan.UserID, *e.RecipeID)
		if err != nil {
			return nil, err
		}
		if !ok || (rec.Status == recipes.StatusDraft && rec.UserID != actorID) {
			continue
		}
		items = append(items, RecipeItems(rec, e.Servings)...)
	}
	return items, nil
}
