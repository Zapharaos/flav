// Package suggestions ranks the recipes a user can access to help decide what to cook. It
// joins the recipes and planning domains, which do not depend on each other for it, and is
// shared by the HTTP API and the MCP tools.
package suggestions

import (
	"math/rand"
	"time"

	"github.com/Zapharaos/flav/backend/internal/planning"
	"github.com/Zapharaos/flav/backend/internal/recipes"
	"github.com/google/uuid"
)

// Context resolves the recipes already present in the meal plan / shopping list
// the suggestions are being drawn for. They serve two purposes: they are excluded from the
// candidate pool (never re-suggest what is already there) and they anchor the diversity
// penalty (suggestions vary away from what is already planned/listed). Recipes the viewer
// cannot (or can no longer) access are skipped. Unknown/other-owned ids are ignored.
func Context(viewerID uuid.UUID, mealPlanID, shoppingListID *uuid.UUID) (ids []uuid.UUID, recs []recipes.RecipeWithRelations, err error) {
	seen := map[uuid.UUID]struct{}{}
	add := func(id uuid.UUID) {
		if _, ok := seen[id]; ok {
			return
		}
		seen[id] = struct{}{}
		ids = append(ids, id)
	}

	if mealPlanID != nil {
		plan, found, e := planning.R().GetMealPlan(viewerID, *mealPlanID)
		if e != nil {
			return nil, nil, e
		}
		if found {
			for _, entry := range plan.Entries {
				if entry.RecipeID != nil {
					add(*entry.RecipeID)
				}
			}
		}
	}
	if shoppingListID != nil {
		list, found, e := planning.R().GetShoppingList(viewerID, *shoppingListID)
		if e != nil {
			return nil, nil, e
		}
		if found {
			for _, item := range list.Items {
				if item.SourceRecipeID != nil {
					add(*item.SourceRecipeID)
				}
			}
		}
	}

	for _, id := range ids {
		rec, _, ok, e := recipes.R().GetSharedRecipe(viewerID, id)
		if e != nil {
			return nil, nil, e
		}
		if ok {
			recs = append(recs, rec)
		}
	}
	return ids, recs, nil
}

// Rank runs the ranked-discovery pipeline: it draws a randomized candidate pool of accessible recipes matching filter
// (minus exclude), resolves the novelty (last-cooked) signal from the user's own plans,
// then scores and diversifies down to `limit`, diversifying away from contextRecs.
func Rank(userID uuid.UUID, filter recipes.ListFilter, exclude []uuid.UUID, contextRecs []recipes.RecipeWithRelations, limit int) ([]recipes.SuggestedRecipe, error) {
	// Candidate pool: accessible recipes matching the filters, randomized and capped so we
	// score a broad but bounded set.
	poolFilter := filter
	poolFilter.Limit = recipes.MaxLimit
	poolFilter.Offset = 0
	poolFilter.SortBy = recipes.SortRandom
	pool, _, err := recipes.R().ListAccessibleRecipes(userID, poolFilter, exclude)
	if err != nil {
		return nil, err
	}

	// Novelty signal: when each candidate was last cooked in the user's own plans.
	poolIDs := make([]uuid.UUID, len(pool))
	for i := range pool {
		poolIDs[i] = pool[i].ID
	}
	lastCooked, err := planning.R().LastCookedByRecipe(userID, poolIDs)
	if err != nil {
		return nil, err
	}

	params := recipes.DefaultSuggestParams(time.Now())
	params.Rand = rand.New(rand.NewSource(time.Now().UnixNano()))
	return recipes.SuggestRecipes(pool, contextRecs, lastCooked, params, limit), nil
}
