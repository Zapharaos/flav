package handlers

import (
	"math/rand"
	"net/http"
	"time"

	"github.com/Zapharaos/flav/backend/internal/handlers/render"
	"github.com/Zapharaos/flav/backend/internal/planning"
	"github.com/Zapharaos/flav/backend/internal/recipes"
	"github.com/google/uuid"
)

// suggestionContext resolves the recipes already present in the meal plan / shopping list
// the suggestions are being drawn for. They serve two purposes: they are excluded from the
// candidate pool (never re-suggest what is already there) and they anchor the diversity
// penalty (suggestions vary away from what is already planned/listed). Recipes the viewer
// cannot (or can no longer) access are skipped. Unknown/other-owned ids are ignored.
func suggestionContext(viewerID uuid.UUID, mealPlanID, shoppingListID *uuid.UUID) (ids []uuid.UUID, recs []recipes.RecipeWithRelations, err error) {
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

// SuggestRecipes godoc
//
//	@ID				SuggestRecipes
//	@Summary		Suggest recipes to cook next
//	@Description	Ranks recipes the authenticated user can access (owned + shared) for discovery, rather than just listing them: it favors recipes not cooked recently (or never), keeps the batch varied (penalizing recipes that share ingredients / course / cuisine with each other and with what is already in the given meal plan or shopping list), and gives favorites a small nudge. Honors the same filters as the recipes list plus exclude. Pass mealPlanId or shoppingListId for context (those recipes are excluded and used to diversify). Each result carries a reason code (never_cooked, long_ago, recent) and lastCookedAt.
//	@Tags			Recipes
//	@Produce		json
//	@Security		Bearer
//	@Param			status			query		string	false	"comma-separated statuses (draft, published, archived)"
//	@Param			difficulty		query		string	false	"comma-separated difficulties (easy, medium, hard)"
//	@Param			priceLevel		query		string	false	"comma-separated price levels (low, medium, high)"
//	@Param			course			query		string	false	"comma-separated courses (aperitif, starter, main, dessert, side, drink, breakfast, snack)"
//	@Param			diet			query		string	false	"comma-separated diets; a recipe must match ALL"
//	@Param			nutriScore		query		string	false	"comma-separated nutri-scores (A-E)"
//	@Param			greenScore		query		string	false	"comma-separated green-scores (A-E)"
//	@Param			tagIds			query		string	false	"comma-separated tag reference ids"
//	@Param			utensilIds		query		string	false	"comma-separated utensil ids"
//	@Param			cuisineId		query		string	false	"cuisine reference id"
//	@Param			maxPrepTime		query		integer	false	"maximum prep time in minutes"
//	@Param			maxTotalTime	query		integer	false	"maximum total time (prep+cook+rest) in minutes"
//	@Param			minTotalTime	query		integer	false	"minimum total time (prep+cook+rest) in minutes"
//	@Param			minCalories		query		number	false	"minimum calories (kcal) per serving"
//	@Param			maxCalories		query		number	false	"maximum calories (kcal) per serving"
//	@Param			familyPrivate	query		boolean	false	"private flag: true = only private, false = only non-private"
//	@Param			q				query		string	false	"free-text search (title, description)"
//	@Param			exclude			query		string	false	"comma-separated recipe ids to exclude (in addition to the context's recipes)"
//	@Param			source			query		string	false	"comma-separated source filter: mine, family, shared (default: all)"
//	@Param			familyIds		query		string	false	"comma-separated family group ids; implies source=family"
//	@Param			authorIds		query		string	false	"comma-separated author (owner) ids"
//	@Param			mealPlanId		query		string	false	"meal plan to suggest for (its recipes are excluded and diversified against)"	format(uuid)
//	@Param			shoppingListId	query		string	false	"shopping list to suggest for (its recipes are excluded and diversified against)"	format(uuid)
//	@Param			limit			query		integer	false	"number of suggestions to return (default 25, max 200)"
//	@Success		200	{array}		recipes.SuggestedRecipe	"ranked suggestions"
//	@Failure		400	{object}	render.ErrorResponse	"Bad Request"
//	@Failure		401	{string}	string					"Unauthorized"
//	@Failure		500	{object}	render.ErrorResponse	"Internal Server Error"
//	@Router			/api/v1/user/recipes/suggestions [get]
func SuggestRecipes(w http.ResponseWriter, r *http.Request) {
	userID, ok := GetUserIDFromContext(r)
	if !ok {
		w.WriteHeader(http.StatusUnauthorized)
		return
	}

	filter, err := parseRecipeFilter(r)
	if err != nil {
		render.BadRequest(w, r, err)
		return
	}
	filter.Sources = querySources(r)
	if filter.FamilyIDs, ok = queryFamilyIDs(w, r, userID); !ok {
		return
	}
	if filter.AuthorIDs, ok = queryAuthorIDs(w, r); !ok {
		return
	}
	exclude, err := parseUUIDCSV(r.URL.Query().Get("exclude"))
	if err != nil {
		render.BadRequest(w, r, err)
		return
	}
	mealPlanID, err := parseOptUUID(r.URL.Query().Get("mealPlanId"))
	if err != nil {
		render.BadRequest(w, r, err)
		return
	}
	shoppingListID, err := parseOptUUID(r.URL.Query().Get("shoppingListId"))
	if err != nil {
		render.BadRequest(w, r, err)
		return
	}

	// How many suggestions to return (the pool we score over is deliberately larger so the
	// diversity re-ranking has room to work).
	limit := int(filter.Limit)
	if limit <= 0 {
		limit = recipes.DefaultLimit
	}
	if limit > recipes.MaxLimit {
		limit = recipes.MaxLimit
	}

	// Context: recipes already in the target plan/list — excluded and diversified against.
	contextIDs, contextRecs, err := suggestionContext(userID, mealPlanID, shoppingListID)
	if err != nil {
		render.Error(w, r, err, "Resolve suggestion context")
		return
	}
	exclude = append(exclude, contextIDs...)

	suggestions, err := computeSuggestions(userID, filter, exclude, contextRecs, limit)
	if err != nil {
		render.Error(w, r, err, "Compute suggestions")
		return
	}
	render.JSON(w, r, suggestions)
}

// computeSuggestions runs the ranked-discovery pipeline shared by SuggestRecipes and the
// dashboard: it draws a randomized candidate pool of accessible recipes matching filter
// (minus exclude), resolves the novelty (last-cooked) signal from the user's own plans,
// then scores and diversifies down to `limit`, diversifying away from contextRecs.
func computeSuggestions(userID uuid.UUID, filter recipes.ListFilter, exclude []uuid.UUID, contextRecs []recipes.RecipeWithRelations, limit int) ([]recipes.SuggestedRecipe, error) {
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
