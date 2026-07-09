package handlers

import (
	"encoding/json"
	"errors"
	"net/http"

	"github.com/Zapharaos/flav-backend/internal/handlers/render"
	"github.com/Zapharaos/flav-backend/internal/planning"
	"github.com/Zapharaos/flav-backend/internal/recipes"
	"github.com/Zapharaos/flav-backend/internal/wishlist"
	"github.com/google/uuid"
	"go.uber.org/zap"
)

// decodeWishListInput decodes and validates a wish-list payload.
func decodeWishListInput(w http.ResponseWriter, r *http.Request) (wishlist.WishListInput, bool) {
	var input wishlist.WishListInput
	if err := json.NewDecoder(r.Body).Decode(&input); err != nil {
		zap.L().Warn("WishListInput json decode", zap.Error(err))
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

// decodeWishItemInput decodes and validates a wish-item payload.
func decodeWishItemInput(w http.ResponseWriter, r *http.Request) (wishlist.WishListItemInput, bool) {
	var input wishlist.WishListItemInput
	if err := json.NewDecoder(r.Body).Decode(&input); err != nil {
		zap.L().Warn("WishListItemInput json decode", zap.Error(err))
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

// writeWishItemError maps wish-list item mutation errors to HTTP responses.
func writeWishItemError(w http.ResponseWriter, r *http.Request, err error, ctx string) {
	switch {
	case errors.Is(err, wishlist.ErrWishListNotFound), errors.Is(err, wishlist.ErrWishItemNotFound):
		w.WriteHeader(http.StatusNotFound)
	case errors.Is(err, wishlist.ErrForbidden):
		render.Forbidden(w, r, err)
	case errors.Is(err, wishlist.ErrWishItemInvalid):
		render.BadRequest(w, r, err)
	default:
		render.Error(w, r, err, ctx)
	}
}

// writeWishListDetail loads and writes a list the actor can access after a mutation,
// showing its active (outstanding) wishes.
func writeWishListDetail(w http.ResponseWriter, r *http.Request, actorID, listID uuid.UUID) {
	detail, found, err := wishlist.R().GetWishList(actorID, listID, false)
	if err != nil || !found {
		render.Error(w, r, nil, "")
		return
	}
	render.JSON(w, r, detail)
}

// findWishItem loads a wish list the actor can access and returns the item with the
// given id. found is false (without error) when the list is inaccessible or the item is
// absent, so the caller can respond 404.
func findWishItem(actorID, listID, itemID uuid.UUID) (wishlist.WishListItem, bool, error) {
	detail, ok, err := wishlist.R().GetWishList(actorID, listID, false)
	if err != nil || !ok {
		return wishlist.WishListItem{}, false, err
	}
	for i := range detail.Items {
		if detail.Items[i].ID == itemID {
			return detail.Items[i], true, nil
		}
	}
	return wishlist.WishListItem{}, false, nil
}

// CreateWishList godoc
//
//	@ID				CreateWishList
//	@Summary		Create a wish list
//	@Description	Creates a named wish list for the authenticated user. Names are unique per user (case-insensitive). A wish list is a lightweight, unplanned collection of meal wishes shared with your family (unless marked familyPrivate).
//	@Tags			Wish Lists
//	@Accept			json
//	@Produce		json
//	@Security		Bearer
//	@Param			request	body		wishlist.WishListInput	true	"wish list payload"
//	@Success		200		{object}	wishlist.WishListDetail	"created wish list"
//	@Failure		400		{object}	render.ErrorResponse	"Bad Request / wish-list-name-required / wish-list-name-conflict"
//	@Failure		401		{string}	string					"Unauthorized"
//	@Failure		500		{object}	render.ErrorResponse	"Internal Server Error"
//	@Router			/api/v1/user/wish-lists [post]
func CreateWishList(w http.ResponseWriter, r *http.Request) {
	userID, ok := GetUserIDFromContext(r)
	if !ok {
		w.WriteHeader(http.StatusUnauthorized)
		return
	}
	input, ok := decodeWishListInput(w, r)
	if !ok {
		return
	}
	id, err := wishlist.R().CreateWishList(userID, input)
	if err != nil {
		if errors.Is(err, wishlist.ErrWishListNameConflict) {
			render.BadRequest(w, r, err)
			return
		}
		render.Error(w, r, err, "Create wish list")
		return
	}
	writeWishListDetail(w, r, userID, id)
}

// ListWishLists godoc
//
//	@ID				ListWishLists
//	@Summary		List wish lists
//	@Description	Lists wish lists accessible to the authenticated user (own and family). By default all sources and active lists are returned; filter with source (comma-separated: mine,family) and archived=true.
//	@Tags			Wish Lists
//	@Produce		json
//	@Security		Bearer
//	@Param			archived	query		bool	false	"list archived lists instead of active ones"
//	@Param			source		query		string	false	"comma-separated source filter: mine,family"
//	@Success		200	{array}		wishlist.WishList	"wish lists"
//	@Failure		401	{string}	string					"Unauthorized"
//	@Failure		500	{object}	render.ErrorResponse	"Internal Server Error"
//	@Router			/api/v1/user/wish-lists [get]
func ListWishLists(w http.ResponseWriter, r *http.Request) {
	userID, ok := GetUserIDFromContext(r)
	if !ok {
		w.WriteHeader(http.StatusUnauthorized)
		return
	}
	filter := wishlist.WishListListFilter{
		Archived: queryArchived(r),
		Sources:  querySources(r),
	}
	list, err := wishlist.R().ListWishLists(userID, filter)
	if err != nil {
		render.Error(w, r, err, "List wish lists")
		return
	}
	render.JSON(w, r, list)
}

// GetWishList godoc
//
//	@ID				GetWishList
//	@Summary		Get a wish list
//	@Description	Gets a wish list the authenticated user owns or can access through their family, with its items, the owner and your effective permission. By default only active (outstanding) wishes are returned; pass fulfilled=true to list the ones already marked done.
//	@Tags			Wish Lists
//	@Produce		json
//	@Security		Bearer
//	@Param			id			path		string	true	"wish list id"	format(uuid)
//	@Param			fulfilled	query		bool	false	"list fulfilled (done) wishes instead of active ones"
//	@Success		200	{object}	wishlist.WishListDetail	"wish list"
//	@Failure		401	{string}	string					"Unauthorized"
//	@Failure		404	{string}	string					"Not Found"
//	@Failure		500	{object}	render.ErrorResponse	"Internal Server Error"
//	@Router			/api/v1/user/wish-lists/{id} [get]
func GetWishList(w http.ResponseWriter, r *http.Request) {
	actorID, ok := GetUserIDFromContext(r)
	if !ok {
		w.WriteHeader(http.StatusUnauthorized)
		return
	}
	id, ok := ParseParamUUID(w, r, "id")
	if !ok {
		return
	}
	detail, found, err := wishlist.R().GetWishList(actorID, id, r.URL.Query().Get("fulfilled") == "true")
	if err != nil {
		render.Error(w, r, err, "Get wish list")
		return
	}
	if !found {
		w.WriteHeader(http.StatusNotFound)
		return
	}
	render.JSON(w, r, detail)
}

// UpdateWishList godoc
//
//	@ID				UpdateWishList
//	@Summary		Rename / update a wish list
//	@Description	Updates the name, description and familyPrivate flag of one of the authenticated user's wish lists (owner only).
//	@Tags			Wish Lists
//	@Accept			json
//	@Produce		json
//	@Security		Bearer
//	@Param			id		path		string					true	"wish list id"	format(uuid)
//	@Param			request	body		wishlist.WishListInput	true	"wish list payload"
//	@Success		200		{object}	wishlist.WishListDetail	"updated wish list"
//	@Failure		400		{object}	render.ErrorResponse	"Bad Request / wish-list-name-required / wish-list-name-conflict"
//	@Failure		401		{string}	string					"Unauthorized"
//	@Failure		404		{string}	string					"Not Found"
//	@Failure		500		{object}	render.ErrorResponse	"Internal Server Error"
//	@Router			/api/v1/user/wish-lists/{id} [put]
func UpdateWishList(w http.ResponseWriter, r *http.Request) {
	userID, ok := GetUserIDFromContext(r)
	if !ok {
		w.WriteHeader(http.StatusUnauthorized)
		return
	}
	id, ok := ParseParamUUID(w, r, "id")
	if !ok {
		return
	}
	input, ok := decodeWishListInput(w, r)
	if !ok {
		return
	}
	if err := wishlist.R().UpdateWishList(userID, id, input); err != nil {
		switch {
		case errors.Is(err, wishlist.ErrWishListNotFound):
			w.WriteHeader(http.StatusNotFound)
		case errors.Is(err, wishlist.ErrWishListNameConflict):
			render.BadRequest(w, r, err)
		default:
			render.Error(w, r, err, "Update wish list")
		}
		return
	}
	writeWishListDetail(w, r, userID, id)
}

// DeleteWishList godoc
//
//	@ID				DeleteWishList
//	@Summary		Delete a wish list
//	@Description	Deletes one of the authenticated user's wish lists (owner only). Items are removed.
//	@Tags			Wish Lists
//	@Security		Bearer
//	@Param			id	path	string	true	"wish list id"	format(uuid)
//	@Success		204
//	@Failure		401	{string}	string					"Unauthorized"
//	@Failure		404	{string}	string					"Not Found"
//	@Failure		500	{object}	render.ErrorResponse	"Internal Server Error"
//	@Router			/api/v1/user/wish-lists/{id} [delete]
func DeleteWishList(w http.ResponseWriter, r *http.Request) {
	userID, ok := GetUserIDFromContext(r)
	if !ok {
		w.WriteHeader(http.StatusUnauthorized)
		return
	}
	id, ok := ParseParamUUID(w, r, "id")
	if !ok {
		return
	}
	if err := wishlist.R().DeleteWishList(userID, id); err != nil {
		if errors.Is(err, wishlist.ErrWishListNotFound) {
			w.WriteHeader(http.StatusNotFound)
			return
		}
		render.Error(w, r, err, "Delete wish list")
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// setWishListArchived is the shared body of the archive/unarchive handlers.
func setWishListArchived(w http.ResponseWriter, r *http.Request, archived bool, ctx string) {
	userID, ok := GetUserIDFromContext(r)
	if !ok {
		w.WriteHeader(http.StatusUnauthorized)
		return
	}
	id, ok := ParseParamUUID(w, r, "id")
	if !ok {
		return
	}
	if err := wishlist.R().SetWishListArchived(userID, id, archived); err != nil {
		switch {
		case errors.Is(err, wishlist.ErrWishListNotFound):
			w.WriteHeader(http.StatusNotFound)
		case errors.Is(err, wishlist.ErrWishListNameConflict):
			render.BadRequest(w, r, err)
		default:
			render.Error(w, r, err, ctx)
		}
		return
	}
	writeWishListDetail(w, r, userID, id)
}

// ArchiveWishList godoc
//
//	@ID				ArchiveWishList
//	@Summary		Archive a wish list
//	@Description	Archives one of the authenticated user's wish lists (owner only). Archived lists drop out of the default listing and out of family listings; idempotent. Returns the refreshed list.
//	@Tags			Wish Lists
//	@Produce		json
//	@Security		Bearer
//	@Param			id	path		string	true	"wish list id"	format(uuid)
//	@Success		200	{object}	wishlist.WishListDetail	"archived wish list"
//	@Failure		401	{string}	string					"Unauthorized"
//	@Failure		404	{string}	string					"Not Found"
//	@Failure		500	{object}	render.ErrorResponse	"Internal Server Error"
//	@Router			/api/v1/user/wish-lists/{id}/archive [put]
func ArchiveWishList(w http.ResponseWriter, r *http.Request) {
	setWishListArchived(w, r, true, "Archive wish list")
}

// UnarchiveWishList godoc
//
//	@ID				UnarchiveWishList
//	@Summary		Restore an archived wish list
//	@Description	Restores one of the authenticated user's archived wish lists back to active (owner only); idempotent. Fails with a name conflict if an active list already uses the same name. Returns the refreshed list.
//	@Tags			Wish Lists
//	@Produce		json
//	@Security		Bearer
//	@Param			id	path		string	true	"wish list id"	format(uuid)
//	@Success		200	{object}	wishlist.WishListDetail	"restored wish list"
//	@Failure		400	{object}	render.ErrorResponse	"Bad Request / wish-list-name-conflict"
//	@Failure		401	{string}	string					"Unauthorized"
//	@Failure		404	{string}	string					"Not Found"
//	@Failure		500	{object}	render.ErrorResponse	"Internal Server Error"
//	@Router			/api/v1/user/wish-lists/{id}/archive [delete]
func UnarchiveWishList(w http.ResponseWriter, r *http.Request) {
	setWishListArchived(w, r, false, "Unarchive wish list")
}

// AddWishListItem godoc
//
//	@ID				AddWishListItem
//	@Summary		Add a wish to a wish list
//	@Description	Appends a wish to a list you own or can access through your family. A wish is EITHER a recipe accessible to the list owner (recipeId) OR free text (label), with an optional note. Returns the refreshed list.
//	@Tags			Wish Lists
//	@Accept			json
//	@Produce		json
//	@Security		Bearer
//	@Param			id		path		string						true	"wish list id"	format(uuid)
//	@Param			request	body		wishlist.WishListItemInput	true	"wish payload"
//	@Success		200		{object}	wishlist.WishListDetail		"updated wish list"
//	@Failure		400		{object}	render.ErrorResponse	"Bad Request / wish-list-item-invalid"
//	@Failure		401		{string}	string					"Unauthorized"
//	@Failure		403		{object}	render.ErrorResponse	"Forbidden / wish-list-forbidden"
//	@Failure		404		{string}	string					"Not Found"
//	@Failure		500		{object}	render.ErrorResponse	"Internal Server Error"
//	@Router			/api/v1/user/wish-lists/{id}/items [post]
func AddWishListItem(w http.ResponseWriter, r *http.Request) {
	actorID, ok := GetUserIDFromContext(r)
	if !ok {
		w.WriteHeader(http.StatusUnauthorized)
		return
	}
	listID, ok := ParseParamUUID(w, r, "id")
	if !ok {
		return
	}
	input, ok := decodeWishItemInput(w, r)
	if !ok {
		return
	}
	if _, err := wishlist.R().AddWishListItem(actorID, listID, input); err != nil {
		writeWishItemError(w, r, err, "Add wish list item")
		return
	}
	writeWishListDetail(w, r, actorID, listID)
}

// UpdateWishListItem godoc
//
//	@ID				UpdateWishListItem
//	@Summary		Update a wish
//	@Description	Updates a wish (its recipe/label/note) on a list you own or can access through your family. Returns the refreshed list.
//	@Tags			Wish Lists
//	@Accept			json
//	@Produce		json
//	@Security		Bearer
//	@Param			id		path		string						true	"wish list id"	format(uuid)
//	@Param			itemId	path		string						true	"wish id"		format(uuid)
//	@Param			request	body		wishlist.WishListItemInput	true	"wish payload"
//	@Success		200		{object}	wishlist.WishListDetail		"updated wish list"
//	@Failure		400		{object}	render.ErrorResponse	"Bad Request / wish-list-item-invalid"
//	@Failure		401		{string}	string					"Unauthorized"
//	@Failure		403		{object}	render.ErrorResponse	"Forbidden / wish-list-forbidden"
//	@Failure		404		{string}	string					"Not Found"
//	@Failure		500		{object}	render.ErrorResponse	"Internal Server Error"
//	@Router			/api/v1/user/wish-lists/{id}/items/{itemId} [put]
func UpdateWishListItem(w http.ResponseWriter, r *http.Request) {
	actorID, ok := GetUserIDFromContext(r)
	if !ok {
		w.WriteHeader(http.StatusUnauthorized)
		return
	}
	listID, ok := ParseParamUUID(w, r, "id")
	if !ok {
		return
	}
	itemID, ok := ParseParamUUID(w, r, "itemId")
	if !ok {
		return
	}
	input, ok := decodeWishItemInput(w, r)
	if !ok {
		return
	}
	if err := wishlist.R().UpdateWishListItem(actorID, listID, itemID, input); err != nil {
		writeWishItemError(w, r, err, "Update wish list item")
		return
	}
	writeWishListDetail(w, r, actorID, listID)
}

// RemoveWishListItem godoc
//
//	@ID				RemoveWishListItem
//	@Summary		Remove a wish
//	@Description	Removes a wish from a list you own or can access through your family. Returns the refreshed list.
//	@Tags			Wish Lists
//	@Produce		json
//	@Security		Bearer
//	@Param			id		path		string	true	"wish list id"	format(uuid)
//	@Param			itemId	path		string	true	"wish id"		format(uuid)
//	@Success		200		{object}	wishlist.WishListDetail	"updated wish list"
//	@Failure		401		{string}	string					"Unauthorized"
//	@Failure		403		{object}	render.ErrorResponse	"Forbidden / wish-list-forbidden"
//	@Failure		404		{string}	string					"Not Found"
//	@Failure		500		{object}	render.ErrorResponse	"Internal Server Error"
//	@Router			/api/v1/user/wish-lists/{id}/items/{itemId} [delete]
func RemoveWishListItem(w http.ResponseWriter, r *http.Request) {
	actorID, ok := GetUserIDFromContext(r)
	if !ok {
		w.WriteHeader(http.StatusUnauthorized)
		return
	}
	listID, ok := ParseParamUUID(w, r, "id")
	if !ok {
		return
	}
	itemID, ok := ParseParamUUID(w, r, "itemId")
	if !ok {
		return
	}
	if err := wishlist.R().RemoveWishListItem(actorID, listID, itemID); err != nil {
		writeWishItemError(w, r, err, "Remove wish list item")
		return
	}
	writeWishListDetail(w, r, actorID, listID)
}

// setWishItemFulfilled is the shared body of the fulfill/unfulfill handlers.
func setWishItemFulfilled(w http.ResponseWriter, r *http.Request, fulfilled bool, ctx string) {
	actorID, ok := GetUserIDFromContext(r)
	if !ok {
		w.WriteHeader(http.StatusUnauthorized)
		return
	}
	listID, ok := ParseParamUUID(w, r, "id")
	if !ok {
		return
	}
	itemID, ok := ParseParamUUID(w, r, "itemId")
	if !ok {
		return
	}
	if err := wishlist.R().SetWishListItemFulfilled(actorID, listID, itemID, fulfilled); err != nil {
		writeWishItemError(w, r, err, ctx)
		return
	}
	writeWishListDetail(w, r, actorID, listID)
}

// FulfillWishListItem godoc
//
//	@ID				FulfillWishListItem
//	@Summary		Mark a wish as done
//	@Description	Marks a wish as fulfilled (made / no longer wanted) on a list you own or can access through your family. Any family member can tick a wish off, so an idea does not linger once someone has cooked it. Idempotent. Returns the refreshed active list (the wish drops out).
//	@Tags			Wish Lists
//	@Produce		json
//	@Security		Bearer
//	@Param			id		path		string	true	"wish list id"	format(uuid)
//	@Param			itemId	path		string	true	"wish id"		format(uuid)
//	@Success		200		{object}	wishlist.WishListDetail	"updated wish list"
//	@Failure		401		{string}	string					"Unauthorized"
//	@Failure		403		{object}	render.ErrorResponse	"Forbidden / wish-list-forbidden"
//	@Failure		404		{string}	string					"Not Found"
//	@Failure		500		{object}	render.ErrorResponse	"Internal Server Error"
//	@Router			/api/v1/user/wish-lists/{id}/items/{itemId}/fulfill [put]
func FulfillWishListItem(w http.ResponseWriter, r *http.Request) {
	setWishItemFulfilled(w, r, true, "Fulfill wish list item")
}

// UnfulfillWishListItem godoc
//
//	@ID				UnfulfillWishListItem
//	@Summary		Mark a done wish as active again
//	@Description	Restores a fulfilled wish back to active on a list you own or can access through your family. Idempotent. Returns the refreshed active list (the wish reappears).
//	@Tags			Wish Lists
//	@Produce		json
//	@Security		Bearer
//	@Param			id		path		string	true	"wish list id"	format(uuid)
//	@Param			itemId	path		string	true	"wish id"		format(uuid)
//	@Success		200		{object}	wishlist.WishListDetail	"updated wish list"
//	@Failure		401		{string}	string					"Unauthorized"
//	@Failure		403		{object}	render.ErrorResponse	"Forbidden / wish-list-forbidden"
//	@Failure		404		{string}	string					"Not Found"
//	@Failure		500		{object}	render.ErrorResponse	"Internal Server Error"
//	@Router			/api/v1/user/wish-lists/{id}/items/{itemId}/fulfill [delete]
func UnfulfillWishListItem(w http.ResponseWriter, r *http.Request) {
	setWishItemFulfilled(w, r, false, "Unfulfill wish list item")
}

// wishToMealPlanResult is returned by the to-meal-plan gateway: whether the wish was
// marked fulfilled on its list and the refreshed target meal plan.
type wishToMealPlanResult struct {
	Fulfilled bool                    `json:"fulfilled"`
	MealPlan  planning.MealPlanDetail `json:"mealPlan"`
}

// wishToShoppingListResult is returned by the to-shopping-list gateway: whether the wish
// was marked fulfilled, how many ingredient items were added, and the refreshed target list.
type wishToShoppingListResult struct {
	Fulfilled  bool                        `json:"fulfilled"`
	AddedCount int                         `json:"addedCount"`
	List       planning.ShoppingListDetail `json:"list"`
}

// AddWishToMealPlan godoc
//
//	@ID				AddWishToMealPlan
//	@Summary		Add a wish to a meal plan
//	@Description	Adds a wish (recipe or free text) as an entry to a meal plan you can edit, turning an idea into a plan in one call. Pass fulfill=true to also mark the wish done on its list (it is being acted on) — the wish is kept as history, not deleted. You need access to both the wish list and the target meal plan. Returns whether the wish was fulfilled and the refreshed meal plan.
//	@Tags			Wish Lists
//	@Produce		json
//	@Security		Bearer
//	@Param			id			path		string	true	"wish list id"		format(uuid)
//	@Param			itemId		path		string	true	"wish id"			format(uuid)
//	@Param			mealPlanId	path		string	true	"meal plan id"		format(uuid)
//	@Param			fulfill		query		bool	false	"also mark the wish done on its list (default false)"
//	@Success		200			{object}	wishToMealPlanResult	"refreshed meal plan + fulfilled flag"
//	@Failure		401			{string}	string					"Unauthorized"
//	@Failure		403			{object}	render.ErrorResponse	"Forbidden / planning-forbidden / wish-list-forbidden"
//	@Failure		404			{string}	string					"Not Found"
//	@Failure		500			{object}	render.ErrorResponse	"Internal Server Error"
//	@Router			/api/v1/user/wish-lists/{id}/items/{itemId}/to-meal-plan/{mealPlanId} [post]
func AddWishToMealPlan(w http.ResponseWriter, r *http.Request) {
	actorID, ok := GetUserIDFromContext(r)
	if !ok {
		w.WriteHeader(http.StatusUnauthorized)
		return
	}
	listID, ok := ParseParamUUID(w, r, "id")
	if !ok {
		return
	}
	itemID, ok := ParseParamUUID(w, r, "itemId")
	if !ok {
		return
	}
	mealPlanID, ok := ParseParamUUID(w, r, "mealPlanId")
	if !ok {
		return
	}

	item, found, err := findWishItem(actorID, listID, itemID)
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
	entry := planning.MealPlanEntryInput{RecipeID: item.RecipeID, Label: item.Label}
	if _, err := planning.R().AddMealPlanEntry(actorID, mealPlanID, entry); err != nil {
		writeMealPlanEntryError(w, r, err, "Add wish to meal plan")
		return
	}

	fulfilled := false
	if r.URL.Query().Get("fulfill") == "true" {
		if err := wishlist.R().SetWishListItemFulfilled(actorID, listID, itemID, true); err != nil {
			writeWishItemError(w, r, err, "Fulfill wish after adding to meal plan")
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
//	@Description	Appends the ingredients of a recipe wish to a shopping list you can edit. Only recipe wishes are supported (a free-text wish has no ingredients → 400). Pass servings to scale the quantities and fulfill=true to also mark the wish done on its list (kept as history, not deleted). You need access to both the wish list and the target shopping list. Returns the fulfilled flag, the number of items added and the refreshed list.
//	@Tags			Wish Lists
//	@Produce		json
//	@Security		Bearer
//	@Param			id				path		string	true	"wish list id"		format(uuid)
//	@Param			itemId			path		string	true	"wish id"			format(uuid)
//	@Param			shoppingListId	path		string	true	"shopping list id"	format(uuid)
//	@Param			servings		query		integer	false	"number of persons to scale quantities to (defaults to the recipe's own servings)"
//	@Param			fulfill			query		bool	false	"also mark the wish done on its list (default false)"
//	@Success		200				{object}	wishToShoppingListResult	"refreshed list + added count + fulfilled flag"
//	@Failure		400				{object}	render.ErrorResponse	"Bad Request / wish-list-item-invalid"
//	@Failure		401				{string}	string					"Unauthorized"
//	@Failure		403				{object}	render.ErrorResponse	"Forbidden / planning-forbidden / wish-list-forbidden"
//	@Failure		404				{string}	string					"Not Found"
//	@Failure		500				{object}	render.ErrorResponse	"Internal Server Error"
//	@Router			/api/v1/user/wish-lists/{id}/items/{itemId}/to-shopping-list/{shoppingListId} [post]
func AddWishToShoppingList(w http.ResponseWriter, r *http.Request) {
	actorID, ok := GetUserIDFromContext(r)
	if !ok {
		w.WriteHeader(http.StatusUnauthorized)
		return
	}
	listID, ok := ParseParamUUID(w, r, "id")
	if !ok {
		return
	}
	itemID, ok := ParseParamUUID(w, r, "itemId")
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

	item, found, err := findWishItem(actorID, listID, itemID)
	if err != nil {
		render.Error(w, r, err, "Load wish for shopping list")
		return
	}
	if !found {
		w.WriteHeader(http.StatusNotFound)
		return
	}
	if item.RecipeID == nil {
		render.BadRequest(w, r, wishlist.ErrWishItemInvalid)
		return
	}

	rec, _, found, err := recipes.R().GetSharedRecipe(actorID, *item.RecipeID)
	if err != nil {
		render.Error(w, r, err, "Load recipe for shopping list")
		return
	}
	if !found {
		w.WriteHeader(http.StatusNotFound)
		return
	}

	effectiveServings := rec.Servings
	if servings != nil {
		effectiveServings = *servings
	}
	items := recipeToItems(rec, planning.ScaleFactor(servings, rec.Servings), effectiveServings)
	added, err := planning.R().AddShoppingListItems(actorID, shoppingListID, items)
	if err != nil {
		writeShoppingItemError(w, r, err, "Add wish ingredients to shopping list")
		return
	}

	fulfilled := false
	if r.URL.Query().Get("fulfill") == "true" {
		if err := wishlist.R().SetWishListItemFulfilled(actorID, listID, itemID, true); err != nil {
			writeWishItemError(w, r, err, "Fulfill wish after adding to shopping list")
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
