package handlers

import (
	"encoding/json"
	"errors"
	"net/http"
	"strconv"

	"github.com/Zapharaos/flav/backend/internal/handlers/render"
	"github.com/Zapharaos/flav/backend/internal/planning"
	"github.com/Zapharaos/flav/backend/internal/recipes"
	"github.com/Zapharaos/flav/backend/internal/shopping"
	"github.com/Zapharaos/flav/backend/internal/wishes"
	"github.com/google/uuid"
	"go.uber.org/zap"
)

// decodeWishInput decodes and validates a wish payload.
func decodeWishInput(w http.ResponseWriter, r *http.Request) (wishes.WishInput, bool) {
	var input wishes.WishInput
	if err := json.NewDecoder(r.Body).Decode(&input); err != nil {
		zap.L().Warn("WishInput json decode", zap.Error(err))
		render.BadRequest(w, r, nil)
		return input, false
	}
	input.Normalize()
	if ok, err := input.IsValid(); !ok {
		render.BadRequest(w, r, err)
		return input, false
	}
	return input, true
}

// writeWishError maps wish mutation errors to HTTP responses.
func writeWishError(w http.ResponseWriter, r *http.Request, err error, ctx string) {
	switch {
	case errors.Is(err, wishes.ErrWishNotFound):
		w.WriteHeader(http.StatusNotFound)
	case errors.Is(err, wishes.ErrForbidden):
		render.Forbidden(w, r, err)
	case errors.Is(err, wishes.ErrWishInvalid):
		render.BadRequest(w, r, err)
	default:
		render.Error(w, r, err, ctx)
	}
}

// writeWish loads and writes a wish the viewer can see after a mutation.
func writeWish(w http.ResponseWriter, r *http.Request, viewerID, id uuid.UUID) {
	wish, found, err := wishes.R().GetWish(viewerID, id)
	if err != nil || !found {
		render.Error(w, r, nil, "")
		return
	}
	render.JSON(w, r, wish)
}

// wishListResult is the paginated response of the wishes pool.
type wishListResult struct {
	Wishes []wishes.Wish `json:"wishes"`
	Total  int64         `json:"total"`
}

// ListWishes godoc
//
//	@ID				ListWishes
//	@Summary		List meal wishes
//	@Description	Lists the unified pool of meal wishes visible to the authenticated user — their own plus their family's (excluding other members' private wishes). The fulfilled param is a tri-state completion filter: omit it for ALL wishes, fulfilled=false for active (not-yet-done) ones, fulfilled=true for the done ones. Filter by source (comma-separated: mine,family). Paginated.
//	@Tags			Wishes
//	@Produce		json
//	@Security		Bearer
//	@Param			fulfilled	query		bool	false	"completion filter: omit for all, false for active, true for done"
//	@Param			source		query		string	false	"comma-separated source filter: mine,family"
//	@Param			familyIds	query		string	false	"comma-separated family group ids; implies source=family"
//	@Param			authorIds	query		string	false	"comma-separated author ids"
//	@Param			q			query		string	false	"search in the text, the note and the recipe title"
//	@Param			sortBy		query		string	false	"sort field: createdAt (default), wish, author"
//	@Param			sortDir		query		string	false	"asc or desc (default)"
//	@Param			limit		query		integer	false	"page size (default 50)"
//	@Param			offset		query		integer	false	"page offset"
//	@Success		200	{object}	wishListResult	"page of wishes + total"
//	@Failure		400	{object}	render.ErrorResponse	"Bad Request"
//	@Failure		401	{string}	string					"Unauthorized"
//	@Failure		500	{object}	render.ErrorResponse	"Internal Server Error"
//	@Router			/api/v1/user/wishes [get]
func ListWishes(w http.ResponseWriter, r *http.Request) {
	userID, ok := GetUserIDFromContext(r)
	if !ok {
		w.WriteHeader(http.StatusUnauthorized)
		return
	}
	q := r.URL.Query()
	fulfilled, err := parseOptBool(q.Get("fulfilled"))
	if err != nil {
		render.BadRequest(w, r, err)
		return
	}
	familyIDs, ok := queryFamilyIDs(w, r, userID)
	if !ok {
		return
	}
	authorIDs, ok := queryAuthorIDs(w, r)
	if !ok {
		return
	}
	filter := wishes.WishFilter{
		Sources:   querySources(r),
		FamilyIDs: familyIDs,
		AuthorIDs: authorIDs,
		Fulfilled: fulfilled,
		Search:    q.Get("q"),
		SortBy:    q.Get("sortBy"),
		SortDir:   q.Get("sortDir"),
	}
	if v := q.Get("limit"); v != "" {
		n, err := strconv.ParseUint(v, 10, 64)
		if err != nil {
			render.BadRequest(w, r, errors.New("invalid limit"))
			return
		}
		filter.Limit = n
	}
	if v := q.Get("offset"); v != "" {
		n, err := strconv.ParseUint(v, 10, 64)
		if err != nil {
			render.BadRequest(w, r, errors.New("invalid offset"))
			return
		}
		filter.Offset = n
	}

	list, total, err := wishes.R().ListWishes(userID, filter)
	if err != nil {
		render.Error(w, r, err, "List wishes")
		return
	}
	render.JSON(w, r, wishListResult{Wishes: list, Total: total})
}

// CreateWish godoc
//
//	@ID				CreateWish
//	@Summary		Add a meal wish
//	@Description	Adds a wish to the family pool: EITHER a recipe accessible to you (recipeId) OR free text (label), with an optional note. Set private=true to keep it visible to you only. Provide exactly one of recipeId or label.
//	@Tags			Wishes
//	@Accept			json
//	@Produce		json
//	@Security		Bearer
//	@Param			request	body		wishes.WishInput	true	"wish payload"
//	@Success		200		{object}	wishes.Wish			"created wish"
//	@Failure		400		{object}	render.ErrorResponse	"Bad Request / wish-invalid"
//	@Failure		401		{string}	string					"Unauthorized"
//	@Failure		500		{object}	render.ErrorResponse	"Internal Server Error"
//	@Router			/api/v1/user/wishes [post]
func CreateWish(w http.ResponseWriter, r *http.Request) {
	userID, ok := GetUserIDFromContext(r)
	if !ok {
		w.WriteHeader(http.StatusUnauthorized)
		return
	}
	input, ok := decodeWishInput(w, r)
	if !ok {
		return
	}
	id, err := wishes.R().CreateWish(userID, input)
	if err != nil {
		writeWishError(w, r, err, "Create wish")
		return
	}
	writeWish(w, r, userID, id)
}

// UpdateWish godoc
//
//	@ID				UpdateWish
//	@Summary		Update a meal wish
//	@Description	Updates a wish you can see (its recipe/label/note/private flag). Any family member can edit a visible wish. Returns the refreshed wish.
//	@Tags			Wishes
//	@Accept			json
//	@Produce		json
//	@Security		Bearer
//	@Param			id		path		string				true	"wish id"	format(uuid)
//	@Param			request	body		wishes.WishInput	true	"wish payload"
//	@Success		200		{object}	wishes.Wish			"updated wish"
//	@Failure		400		{object}	render.ErrorResponse	"Bad Request / wish-invalid"
//	@Failure		401		{string}	string					"Unauthorized"
//	@Failure		404		{string}	string					"Not Found"
//	@Failure		500		{object}	render.ErrorResponse	"Internal Server Error"
//	@Router			/api/v1/user/wishes/{id} [put]
func UpdateWish(w http.ResponseWriter, r *http.Request) {
	userID, ok := GetUserIDFromContext(r)
	if !ok {
		w.WriteHeader(http.StatusUnauthorized)
		return
	}
	id, ok := ParseParamUUID(w, r, "id")
	if !ok {
		return
	}
	input, ok := decodeWishInput(w, r)
	if !ok {
		return
	}
	if err := wishes.R().UpdateWish(userID, id, input); err != nil {
		writeWishError(w, r, err, "Update wish")
		return
	}
	writeWish(w, r, userID, id)
}

// DeleteWish godoc
//
//	@ID				DeleteWish
//	@Summary		Delete a meal wish
//	@Description	Removes a wish you can see. Any family member can remove a visible wish.
//	@Tags			Wishes
//	@Security		Bearer
//	@Param			id	path	string	true	"wish id"	format(uuid)
//	@Success		204
//	@Failure		401	{string}	string					"Unauthorized"
//	@Failure		404	{string}	string					"Not Found"
//	@Failure		500	{object}	render.ErrorResponse	"Internal Server Error"
//	@Router			/api/v1/user/wishes/{id} [delete]
func DeleteWish(w http.ResponseWriter, r *http.Request) {
	userID, ok := GetUserIDFromContext(r)
	if !ok {
		w.WriteHeader(http.StatusUnauthorized)
		return
	}
	id, ok := ParseParamUUID(w, r, "id")
	if !ok {
		return
	}
	if err := wishes.R().DeleteWish(userID, id); err != nil {
		writeWishError(w, r, err, "Delete wish")
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// setWishFulfilled is the shared body of the fulfill/unfulfill handlers.
func setWishFulfilled(w http.ResponseWriter, r *http.Request, fulfilled bool, ctx string) {
	userID, ok := GetUserIDFromContext(r)
	if !ok {
		w.WriteHeader(http.StatusUnauthorized)
		return
	}
	id, ok := ParseParamUUID(w, r, "id")
	if !ok {
		return
	}
	if err := wishes.R().SetWishFulfilled(userID, id, fulfilled); err != nil {
		writeWishError(w, r, err, ctx)
		return
	}
	writeWish(w, r, userID, id)
}

// FulfillWish godoc
//
//	@ID				FulfillWish
//	@Summary		Mark a wish as done
//	@Description	Marks a wish as fulfilled (made / no longer wanted). Any family member can tick a wish off, so an idea does not linger once someone has cooked it. Idempotent. Fulfilled wishes drop out of the default listing (see them with ?fulfilled=true).
//	@Tags			Wishes
//	@Produce		json
//	@Security		Bearer
//	@Param			id	path		string	true	"wish id"	format(uuid)
//	@Success		200	{object}	wishes.Wish	"updated wish"
//	@Failure		401	{string}	string					"Unauthorized"
//	@Failure		404	{string}	string					"Not Found"
//	@Failure		500	{object}	render.ErrorResponse	"Internal Server Error"
//	@Router			/api/v1/user/wishes/{id}/fulfill [put]
func FulfillWish(w http.ResponseWriter, r *http.Request) {
	setWishFulfilled(w, r, true, "Fulfill wish")
}

// UnfulfillWish godoc
//
//	@ID				UnfulfillWish
//	@Summary		Mark a done wish as active again
//	@Description	Restores a fulfilled wish back to active. Idempotent. Returns the refreshed wish.
//	@Tags			Wishes
//	@Produce		json
//	@Security		Bearer
//	@Param			id	path		string	true	"wish id"	format(uuid)
//	@Success		200	{object}	wishes.Wish	"updated wish"
//	@Failure		401	{string}	string					"Unauthorized"
//	@Failure		404	{string}	string					"Not Found"
//	@Failure		500	{object}	render.ErrorResponse	"Internal Server Error"
//	@Router			/api/v1/user/wishes/{id}/fulfill [delete]
func UnfulfillWish(w http.ResponseWriter, r *http.Request) {
	setWishFulfilled(w, r, false, "Unfulfill wish")
}

// wishToMealPlanResult is returned by the to-meal-plan gateway: whether the wish was
// marked fulfilled and the refreshed target meal plan.
type wishToMealPlanResult struct {
	Fulfilled bool                    `json:"fulfilled"`
	MealPlan  planning.MealPlanDetail `json:"mealPlan"`
}

// wishToShoppingListResult is returned by the to-shopping-list gateway: whether the wish
// was marked fulfilled, how many ingredient items were added, and the refreshed list.
type wishToShoppingListResult struct {
	Fulfilled  bool                        `json:"fulfilled"`
	AddedCount int                         `json:"addedCount"`
	List       planning.ShoppingListDetail `json:"list"`
}

// AddWishToMealPlan godoc
//
//	@ID				AddWishToMealPlan
//	@Summary		Add a wish to a meal plan
//	@Description	Adds a wish (recipe or free text) as an entry to a meal plan you can edit, turning an idea into a plan in one call. Pass fulfill=true to also mark the wish done (it is being acted on) — kept as history, not deleted. You need access to both the wish and the target meal plan. Returns whether the wish was fulfilled and the refreshed meal plan.
//	@Tags			Wishes
//	@Produce		json
//	@Security		Bearer
//	@Param			id			path		string	true	"wish id"		format(uuid)
//	@Param			mealPlanId	path		string	true	"meal plan id"	format(uuid)
//	@Param			fulfill		query		bool	false	"also mark the wish done (default false)"
//	@Success		200			{object}	wishToMealPlanResult	"refreshed meal plan + fulfilled flag"
//	@Failure		401			{string}	string					"Unauthorized"
//	@Failure		403			{object}	render.ErrorResponse	"Forbidden / planning-forbidden"
//	@Failure		404			{string}	string					"Not Found"
//	@Failure		500			{object}	render.ErrorResponse	"Internal Server Error"
//	@Router			/api/v1/user/wishes/{id}/to-meal-plan/{mealPlanId} [post]
func AddWishToMealPlan(w http.ResponseWriter, r *http.Request) {
	actorID, ok := GetUserIDFromContext(r)
	if !ok {
		w.WriteHeader(http.StatusUnauthorized)
		return
	}
	id, ok := ParseParamUUID(w, r, "id")
	if !ok {
		return
	}
	mealPlanID, ok := ParseParamUUID(w, r, "mealPlanId")
	if !ok {
		return
	}

	wish, found, err := wishes.R().GetWish(actorID, id)
	if err != nil {
		render.Error(w, r, err, "Load wish for meal plan")
		return
	}
	if !found {
		w.WriteHeader(http.StatusNotFound)
		return
	}

	// AddMealPlanEntry validates edit access to the plan and recipe accessibility against
	// the plan owner — no permission is bypassed by going through the gateway.
	entry := planning.MealPlanEntryInput{RecipeID: wish.RecipeID, Label: wish.Label}
	if _, err := planning.R().AddMealPlanEntry(actorID, mealPlanID, entry); err != nil {
		writeMealPlanEntryError(w, r, err, "Add wish to meal plan")
		return
	}

	fulfilled := false
	if r.URL.Query().Get("fulfill") == "true" {
		if err := wishes.R().SetWishFulfilled(actorID, id, true); err != nil {
			writeWishError(w, r, err, "Fulfill wish after adding to meal plan")
			return
		}
		fulfilled = true
	}

	detail, found, err := planning.R().GetMealPlan(actorID, mealPlanID)
	if err != nil || !found {
		render.Error(w, r, nil, "")
		return
	}
	render.JSON(w, r, wishToMealPlanResult{Fulfilled: fulfilled, MealPlan: detail})
}

// AddWishToShoppingList godoc
//
//	@ID				AddWishToShoppingList
//	@Summary		Add a wish's recipe ingredients to a shopping list
//	@Description	Appends the ingredients of a recipe wish to a shopping list you can edit. Only recipe wishes are supported (a free-text wish has no ingredients → 400). Pass servings to scale and fulfill=true to also mark the wish done (kept as history). You need access to both the wish and the target shopping list. Returns the fulfilled flag, the number of items added and the refreshed list.
//	@Tags			Wishes
//	@Produce		json
//	@Security		Bearer
//	@Param			id				path		string	true	"wish id"			format(uuid)
//	@Param			shoppingListId	path		string	true	"shopping list id"	format(uuid)
//	@Param			servings		query		integer	false	"number of persons to scale quantities to (defaults to the recipe's own servings)"
//	@Param			fulfill			query		bool	false	"also mark the wish done (default false)"
//	@Success		200				{object}	wishToShoppingListResult	"refreshed list + added count + fulfilled flag"
//	@Failure		400				{object}	render.ErrorResponse	"Bad Request / wish-invalid"
//	@Failure		401				{string}	string					"Unauthorized"
//	@Failure		403				{object}	render.ErrorResponse	"Forbidden / planning-forbidden"
//	@Failure		404				{string}	string					"Not Found"
//	@Failure		500				{object}	render.ErrorResponse	"Internal Server Error"
//	@Router			/api/v1/user/wishes/{id}/to-shopping-list/{shoppingListId} [post]
func AddWishToShoppingList(w http.ResponseWriter, r *http.Request) {
	actorID, ok := GetUserIDFromContext(r)
	if !ok {
		w.WriteHeader(http.StatusUnauthorized)
		return
	}
	id, ok := ParseParamUUID(w, r, "id")
	if !ok {
		return
	}
	shoppingListID, ok := ParseParamUUID(w, r, "shoppingListId")
	if !ok {
		return
	}
	servings, err := parseOptInt(r.URL.Query().Get("servings"))
	if err != nil {
		render.BadRequest(w, r, err)
		return
	}

	wish, found, err := wishes.R().GetWish(actorID, id)
	if err != nil {
		render.Error(w, r, err, "Load wish for shopping list")
		return
	}
	if !found {
		w.WriteHeader(http.StatusNotFound)
		return
	}
	if wish.RecipeID == nil {
		render.BadRequest(w, r, wishes.ErrWishInvalid)
		return
	}

	rec, _, found, err := recipes.R().GetSharedRecipe(actorID, *wish.RecipeID)
	if err != nil {
		render.Error(w, r, err, "Load recipe for shopping list")
		return
	}
	if !found {
		w.WriteHeader(http.StatusNotFound)
		return
	}

	items := shopping.RecipeItems(rec, servings)
	added, err := planning.R().AddShoppingListItems(actorID, shoppingListID, items)
	if err != nil {
		writeShoppingItemError(w, r, err, "Add wish ingredients to shopping list")
		return
	}

	fulfilled := false
	if r.URL.Query().Get("fulfill") == "true" {
		if err := wishes.R().SetWishFulfilled(actorID, id, true); err != nil {
			writeWishError(w, r, err, "Fulfill wish after adding to shopping list")
			return
		}
		fulfilled = true
	}

	detail, found, err := planning.R().GetShoppingList(actorID, shoppingListID)
	if err != nil || !found {
		render.Error(w, r, nil, "")
		return
	}
	render.JSON(w, r, wishToShoppingListResult{Fulfilled: fulfilled, AddedCount: added, List: detail})
}
