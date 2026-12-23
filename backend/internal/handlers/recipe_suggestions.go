package handlers

import (
	"net/http"

	"github.com/Zapharaos/flav/backend/internal/handlers/render"
	"github.com/Zapharaos/flav/backend/internal/recipes"
	"github.com/Zapharaos/flav/backend/internal/suggestions"
)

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
//	@Param			q				query		string	false	"free-text search (title, description, note, ingredients)"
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
	contextIDs, contextRecs, err := suggestions.Context(userID, mealPlanID, shoppingListID)
	if err != nil {
		render.Error(w, r, err, "Resolve suggestion context")
		return
	}
	exclude = append(exclude, contextIDs...)

	ranked, err := suggestions.Rank(userID, filter, exclude, contextRecs, limit)
	if err != nil {
		render.Error(w, r, err, "Compute suggestions")
		return
	}
	render.JSON(w, r, ranked)
}
