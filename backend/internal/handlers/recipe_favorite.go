package handlers

import (
	"errors"
	"net/http"

	"github.com/Zapharaos/flav/backend/internal/handlers/render"
	"github.com/Zapharaos/flav/backend/internal/recipes"
)

// AddFavorite godoc
//
//	@ID				AddFavorite
//	@Summary		Favorite a recipe
//	@Description	Marks one of the authenticated user's recipes as a favorite (idempotent).
//	@Tags			Recipes
//	@Security		Bearer
//	@Param			id	path	string	true	"recipe id"	format(uuid)
//	@Success		204
//	@Failure		401	{string}	string					"Unauthorized"
//	@Failure		404	{string}	string					"Not Found / recipe-not-found"
//	@Failure		500	{object}	render.ErrorResponse	"Internal Server Error"
//	@Router			/api/v1/user/recipes/{id}/favorite [put]
func AddFavorite(w http.ResponseWriter, r *http.Request) {
	userID, ok := GetUserIDFromContext(r)
	if !ok {
		w.WriteHeader(http.StatusUnauthorized)
		return
	}
	recipeID, ok := ParseParamUUID(w, r, "id")
	if !ok {
		return
	}

	if err := recipes.R().AddFavorite(userID, recipeID); err != nil {
		if errors.Is(err, recipes.ErrNotFound) {
			w.WriteHeader(http.StatusNotFound)
			return
		}
		render.Error(w, r, err, "Add favorite")
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// RemoveFavorite godoc
//
//	@ID				RemoveFavorite
//	@Summary		Unfavorite a recipe
//	@Description	Removes one of the authenticated user's recipes from their favorites. No-op if it was not favorited.
//	@Tags			Recipes
//	@Security		Bearer
//	@Param			id	path	string	true	"recipe id"	format(uuid)
//	@Success		204
//	@Failure		401	{string}	string					"Unauthorized"
//	@Failure		500	{object}	render.ErrorResponse	"Internal Server Error"
//	@Router			/api/v1/user/recipes/{id}/favorite [delete]
func RemoveFavorite(w http.ResponseWriter, r *http.Request) {
	userID, ok := GetUserIDFromContext(r)
	if !ok {
		w.WriteHeader(http.StatusUnauthorized)
		return
	}
	recipeID, ok := ParseParamUUID(w, r, "id")
	if !ok {
		return
	}

	if err := recipes.R().RemoveFavorite(userID, recipeID); err != nil {
		render.Error(w, r, err, "Remove favorite")
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// ListFavoriteRecipes godoc
//
//	@ID				ListFavoriteRecipes
//	@Summary		List your favorite recipes
//	@Description	Lists the authenticated user's favorited recipes, with all their relations. Supports the same filters, sorting and pagination as GET /recipes.
//	@Tags			Recipes
//	@Produce		json
//	@Security		Bearer
//	@Param			status			query		string	false	"comma-separated statuses (draft, published, archived)"
//	@Param			difficulty		query		string	false	"comma-separated difficulties (easy, medium, hard)"
//	@Param			priceLevel		query		string	false	"comma-separated price levels (low, medium, high)"
//	@Param			course			query		string	false	"comma-separated courses"
//	@Param			diet			query		string	false	"comma-separated diets; a recipe must match ALL"
//	@Param			nutriScore		query		string	false	"comma-separated nutri-scores (A-E)"
//	@Param			greenScore		query		string	false	"comma-separated green-scores (A-E)"
//	@Param			tagIds			query		string	false	"comma-separated tag reference ids"
//	@Param			utensilIds		query		string	false	"comma-separated utensil ids"
//	@Param			cuisineId		query		string	false	"cuisine reference id"
//	@Param			maxPrepTime		query		integer	false	"maximum prep time in minutes"
//	@Param			maxTotalTime	query		integer	false	"maximum total time in minutes"
//	@Param			minTotalTime	query		integer	false	"minimum total time (prep+cook+rest) in minutes"
//	@Param			minCalories		query		number	false	"minimum calories (kcal) per serving"
//	@Param			maxCalories		query		number	false	"maximum calories (kcal) per serving"
//	@Param			familyPrivate	query		boolean	false	"private flag: true = only private, false = only non-private"
//	@Param			source			query		string	false	"comma-separated source filter: mine, family, shared (default: all)"
//	@Param			familyIds		query		string	false	"comma-separated family group ids; implies source=family"
//	@Param			authorIds		query		string	false	"comma-separated author (owner) ids"
//	@Param			q				query		string	false	"free-text search (title, description, note, ingredients)"
//	@Param			sortBy			query		string	false	"sort field: createdAt, title, prepTimeMinutes, cookTimeMinutes, difficulty, status, course"
//	@Param			sortDir			query		string	false	"asc or desc"
//	@Param			limit			query		integer	false	"page size (default 25, max 200)"
//	@Param			offset			query		integer	false	"page offset"
//	@Success		200	{object}	recipes.ListResult		"page of recipes"
//	@Failure		400	{object}	render.ErrorResponse	"Bad Request"
//	@Failure		401	{string}	string					"Unauthorized"
//	@Failure		500	{object}	render.ErrorResponse	"Internal Server Error"
//	@Router			/api/v1/user/recipes/favorites [get]
func ListFavoriteRecipes(w http.ResponseWriter, r *http.Request) {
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

	items, total, err := recipes.R().ListFavoriteRecipes(userID, filter)
	if err != nil {
		render.Error(w, r, err, "List favorite recipes")
		return
	}

	filter.Normalize()
	render.JSON(w, r, recipes.ListResult{
		Items:  items,
		Total:  total,
		Limit:  filter.Limit,
		Offset: filter.Offset,
	})
}
