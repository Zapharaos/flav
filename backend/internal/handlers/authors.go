package handlers

import (
	"net/http"

	"github.com/Zapharaos/flav-backend/internal/handlers/render"
	"github.com/Zapharaos/flav-backend/internal/planning"
	"github.com/Zapharaos/flav-backend/internal/recipes"
	"github.com/Zapharaos/flav-backend/internal/wishes"
)

// Each shareable domain exposes a `…/authors` sub-resource feeding the "filter by author"
// multiselect of its listing. It returns only the authors of the entities THAT VIEWER can
// reach in THAT domain — never the user directory — with a count scoped exactly like the
// listing, so "Marie (12)" always matches what selecting Marie returns.
//
// A domain-scoped route rather than one shared `/authors?domain=` endpoint: the
// accessible set is defined by each domain's own share rules, and the count has to be
// computed inside it.

// ListRecipeAuthors godoc
//
//	@ID				ListRecipeAuthors
//	@Summary		List the authors of the recipes you can access
//	@Description	Returns the distinct owners of the recipes accessible to the authenticated user, each with the number of such recipes. Feeds the "filter by author" multiselect of GET /recipes/accessible. The source and familyIds filters narrow the set exactly as they do on the listing, so the author list stays consistent with the current view.
//	@Tags			Recipes
//	@Produce		json
//	@Security		Bearer
//	@Param			source		query		string	false	"comma-separated source filter: mine, family, shared"
//	@Param			familyIds	query		string	false	"comma-separated family group ids; implies source=family"
//	@Success		200	{array}		dbutils.Author			"authors"
//	@Failure		400	{object}	render.ErrorResponse	"Bad Request"
//	@Failure		401	{string}	string					"Unauthorized"
//	@Failure		500	{object}	render.ErrorResponse	"Internal Server Error"
//	@Router			/api/v1/user/recipes/authors [get]
func ListRecipeAuthors(w http.ResponseWriter, r *http.Request) {
	userID, ok := GetUserIDFromContext(r)
	if !ok {
		w.WriteHeader(http.StatusUnauthorized)
		return
	}
	familyIDs, ok := queryFamilyIDs(w, r, userID)
	if !ok {
		return
	}
	authors, err := recipes.R().ListAccessibleRecipeAuthors(userID, querySources(r), familyIDs)
	if err != nil {
		render.Error(w, r, err, "List recipe authors")
		return
	}
	render.JSON(w, r, authors)
}

// ListCollectionAuthors godoc
//
//	@ID				ListCollectionAuthors
//	@Summary		List the authors of the collections you can access
//	@Description	Returns the distinct owners of the collections accessible to the authenticated user, each with the number of such collections. Feeds the "filter by author" multiselect of GET /collections.
//	@Tags			Recipe Collections
//	@Produce		json
//	@Security		Bearer
//	@Success		200	{array}		dbutils.Author			"authors"
//	@Failure		401	{string}	string					"Unauthorized"
//	@Failure		500	{object}	render.ErrorResponse	"Internal Server Error"
//	@Router			/api/v1/user/collections/authors [get]
func ListCollectionAuthors(w http.ResponseWriter, r *http.Request) {
	userID, ok := GetUserIDFromContext(r)
	if !ok {
		w.WriteHeader(http.StatusUnauthorized)
		return
	}
	authors, err := recipes.R().ListCollectionAuthors(userID)
	if err != nil {
		render.Error(w, r, err, "List collection authors")
		return
	}
	render.JSON(w, r, authors)
}

// ListMealPlanAuthors godoc
//
//	@ID				ListMealPlanAuthors
//	@Summary		List the authors of the meal plans you can access
//	@Description	Returns the distinct owners of the active meal plans accessible to the authenticated user, each with the number of such plans. Feeds the "filter by author" multiselect of GET /meal-plans.
//	@Tags			Meal Plans
//	@Produce		json
//	@Security		Bearer
//	@Success		200	{array}		dbutils.Author			"authors"
//	@Failure		401	{string}	string					"Unauthorized"
//	@Failure		500	{object}	render.ErrorResponse	"Internal Server Error"
//	@Router			/api/v1/user/meal-plans/authors [get]
func ListMealPlanAuthors(w http.ResponseWriter, r *http.Request) {
	userID, ok := GetUserIDFromContext(r)
	if !ok {
		w.WriteHeader(http.StatusUnauthorized)
		return
	}
	authors, err := planning.R().ListMealPlanAuthors(userID)
	if err != nil {
		render.Error(w, r, err, "List meal plan authors")
		return
	}
	render.JSON(w, r, authors)
}

// ListShoppingListAuthors godoc
//
//	@ID				ListShoppingListAuthors
//	@Summary		List the authors of the shopping lists you can access
//	@Description	Returns the distinct owners of the active shopping lists accessible to the authenticated user, each with the number of such lists. Feeds the "filter by author" multiselect of GET /shopping-lists.
//	@Tags			Shopping Lists
//	@Produce		json
//	@Security		Bearer
//	@Success		200	{array}		dbutils.Author			"authors"
//	@Failure		401	{string}	string					"Unauthorized"
//	@Failure		500	{object}	render.ErrorResponse	"Internal Server Error"
//	@Router			/api/v1/user/shopping-lists/authors [get]
func ListShoppingListAuthors(w http.ResponseWriter, r *http.Request) {
	userID, ok := GetUserIDFromContext(r)
	if !ok {
		w.WriteHeader(http.StatusUnauthorized)
		return
	}
	authors, err := planning.R().ListShoppingListAuthors(userID)
	if err != nil {
		render.Error(w, r, err, "List shopping list authors")
		return
	}
	render.JSON(w, r, authors)
}

// ListWishAuthors godoc
//
//	@ID				ListWishAuthors
//	@Summary		List the authors of the wishes you can see
//	@Description	Returns the distinct authors of the wishes visible to the authenticated user (their own plus those granted to one of their family groups), each with the number of such wishes. Feeds the "filter by author" multiselect of GET /wishes.
//	@Tags			Wishes
//	@Produce		json
//	@Security		Bearer
//	@Success		200	{array}		dbutils.Author			"authors"
//	@Failure		401	{string}	string					"Unauthorized"
//	@Failure		500	{object}	render.ErrorResponse	"Internal Server Error"
//	@Router			/api/v1/user/wishes/authors [get]
func ListWishAuthors(w http.ResponseWriter, r *http.Request) {
	userID, ok := GetUserIDFromContext(r)
	if !ok {
		w.WriteHeader(http.StatusUnauthorized)
		return
	}
	authors, err := wishes.R().ListWishAuthors(userID)
	if err != nil {
		render.Error(w, r, err, "List wish authors")
		return
	}
	render.JSON(w, r, authors)
}
