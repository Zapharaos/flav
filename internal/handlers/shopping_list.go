package handlers

import (
	"encoding/json"
	"errors"
	"net/http"

	"github.com/Zapharaos/flav-backend/internal/handlers/render"
	"github.com/Zapharaos/flav-backend/internal/notifications"
	"github.com/Zapharaos/flav-backend/internal/planning"
	"github.com/Zapharaos/flav-backend/internal/recipes"
	"github.com/google/uuid"
	"go.uber.org/zap"
)

// decodeShoppingListInput decodes and validates a shopping-list payload.
func decodeShoppingListInput(w http.ResponseWriter, r *http.Request) (planning.ShoppingListInput, bool) {
	var input planning.ShoppingListInput
	if err := json.NewDecoder(r.Body).Decode(&input); err != nil {
		zap.L().Warn("ShoppingListInput json decode", zap.Error(err))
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

// decodeShoppingItemInput decodes and validates a shopping-item payload.
func decodeShoppingItemInput(w http.ResponseWriter, r *http.Request) (planning.ShoppingListItemInput, bool) {
	var input planning.ShoppingListItemInput
	if err := json.NewDecoder(r.Body).Decode(&input); err != nil {
		zap.L().Warn("ShoppingListItemInput json decode", zap.Error(err))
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

// recipeToItems flattens a recipe's ingredient lines into shopping-list item inputs,
// carrying each line's source (the global ingredient id and the recipe id + title
// snapshot) so the read side can group by recipe and aggregate by ingredient. Positions
// are assigned by AddShoppingListItems (appended after the list's existing items). Each
// known quantity is multiplied by scale (1 = unchanged) so the list can be generated for
// a different number of persons than the recipe's own servings; a nil quantity ("to
// taste") stays nil. effectiveServings is the actual person count used (the meal-plan
// entry's override if set, otherwise the recipe's own servings).
func recipeToItems(rec recipes.RecipeWithRelations, scale float64, effectiveServings int) []planning.ShoppingListItemInput {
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
	sv := effectiveServings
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
			SourceRecipeServings: &sv,
		})
	}
	return items
}

// writeShoppingItemError maps shopping-list item mutation errors to HTTP responses.
func writeShoppingItemError(w http.ResponseWriter, r *http.Request, err error, ctx string) {
	switch {
	case errors.Is(err, planning.ErrShoppingListNotFound), errors.Is(err, planning.ErrShoppingItemNotFound):
		w.WriteHeader(http.StatusNotFound)
	case errors.Is(err, planning.ErrForbidden):
		render.Forbidden(w, r, err)
	default:
		render.Error(w, r, err, ctx)
	}
}

// writeShoppingListDetail loads and writes a list the actor can access after a
// mutation.
func writeShoppingListDetail(w http.ResponseWriter, r *http.Request, actorID, listID uuid.UUID) {
	detail, found, err := planning.R().GetShoppingList(actorID, listID)
	if err != nil || !found {
		render.Error(w, r, nil, "")
		return
	}
	render.JSON(w, r, detail)
}

// shoppingListGenerationResult is returned by the recipe/meal-plan generators: the
// refreshed list plus how many items were appended (0 when nothing was accessible).
type shoppingListGenerationResult struct {
	AddedCount int                         `json:"addedCount"`
	List       planning.ShoppingListDetail `json:"list"`
}

// writeShoppingListGeneration loads the list the actor can access after a generation
// and writes it alongside the number of items appended.
func writeShoppingListGeneration(w http.ResponseWriter, r *http.Request, actorID, listID uuid.UUID, added int) {
	detail, found, err := planning.R().GetShoppingList(actorID, listID)
	if err != nil || !found {
		render.Error(w, r, nil, "")
		return
	}
	render.JSON(w, r, shoppingListGenerationResult{AddedCount: added, List: detail})
}

// shoppingListRemovalResult is returned when a whole recipe is removed from a list: the
// refreshed list plus how many items were removed.
type shoppingListRemovalResult struct {
	RemovedCount int                         `json:"removedCount"`
	List         planning.ShoppingListDetail `json:"list"`
}

// shoppingListReplaceResult is returned when a recipe's items are re-generated at a new
// serving count: the refreshed list plus how many items were removed and re-added.
type shoppingListReplaceResult struct {
	RemovedCount int                         `json:"removedCount"`
	AddedCount   int                         `json:"addedCount"`
	List         planning.ShoppingListDetail `json:"list"`
}

// writeShoppingListReplacement loads the list the actor can access after a recipe's items
// were replaced and writes it alongside the removed/added counts.
func writeShoppingListReplacement(w http.ResponseWriter, r *http.Request, actorID, listID uuid.UUID, removed, added int) {
	detail, found, err := planning.R().GetShoppingList(actorID, listID)
	if err != nil || !found {
		render.Error(w, r, nil, "")
		return
	}
	render.JSON(w, r, shoppingListReplaceResult{RemovedCount: removed, AddedCount: added, List: detail})
}

// writeShoppingListRemoval loads the list the actor can access after a bulk removal and
// writes it alongside the number of items removed.
func writeShoppingListRemoval(w http.ResponseWriter, r *http.Request, actorID, listID uuid.UUID, removed int) {
	detail, found, err := planning.R().GetShoppingList(actorID, listID)
	if err != nil || !found {
		render.Error(w, r, nil, "")
		return
	}
	render.JSON(w, r, shoppingListRemovalResult{RemovedCount: removed, List: detail})
}

// CreateShoppingList godoc
//
//	@ID				CreateShoppingList
//	@Summary		Create a shopping list
//	@Description	Creates a named shopping list for the authenticated user. Names are unique per user (case-insensitive).
//	@Tags			Shopping Lists
//	@Accept			json
//	@Produce		json
//	@Security		Bearer
//	@Param			request	body		planning.ShoppingListInput	true	"shopping list payload"
//	@Success		200		{object}	planning.ShoppingListDetail	"created shopping list"
//	@Failure		400		{object}	render.ErrorResponse	"Bad Request / shopping-list-name-required / shopping-list-name-conflict"
//	@Failure		401		{string}	string					"Unauthorized"
//	@Failure		500		{object}	render.ErrorResponse	"Internal Server Error"
//	@Router			/api/v1/user/shopping-lists [post]
func CreateShoppingList(w http.ResponseWriter, r *http.Request) {
	userID, ok := GetUserIDFromContext(r)
	if !ok {
		w.WriteHeader(http.StatusUnauthorized)
		return
	}
	input, ok := decodeShoppingListInput(w, r)
	if !ok {
		return
	}

	id, err := planning.R().CreateShoppingList(userID, input)
	if err != nil {
		if errors.Is(err, planning.ErrShoppingListNameConflict) {
			render.BadRequest(w, r, err)
			return
		}
		render.Error(w, r, err, "Create shopping list")
		return
	}
	writeShoppingListDetail(w, r, userID, id)
}

// ListShoppingLists godoc
//
//	@ID				ListShoppingLists
//	@Summary		List shopping lists
//	@Description	Lists shopping lists accessible to the authenticated user (own, family, and explicitly shared). By default all sources and active lists are returned; filter with source (comma-separated: mine,family,shared) and archived=true.
//	@Tags			Shopping Lists
//	@Produce		json
//	@Security		Bearer
//	@Param			archived	query		bool	false	"list archived lists instead of active ones"
//	@Param			source		query		string	false	"comma-separated source filter: mine,family,shared"
//	@Success		200	{array}		planning.ShoppingList	"shopping lists"
//	@Failure		401	{string}	string					"Unauthorized"
//	@Failure		500	{object}	render.ErrorResponse	"Internal Server Error"
//	@Router			/api/v1/user/shopping-lists [get]
func ListShoppingLists(w http.ResponseWriter, r *http.Request) {
	userID, ok := GetUserIDFromContext(r)
	if !ok {
		w.WriteHeader(http.StatusUnauthorized)
		return
	}
	filter := planning.ShoppingListListFilter{
		Archived: queryArchived(r),
		Sources:  querySources(r),
	}
	list, err := planning.R().ListShoppingLists(userID, filter)
	if err != nil {
		render.Error(w, r, err, "List shopping lists")
		return
	}
	render.JSON(w, r, list)
}

// GetShoppingList godoc
//
//	@ID				GetShoppingList
//	@Summary		Get a shopping list
//	@Description	Gets a shopping list the authenticated user owns or has been given access to, with its ordered items, the owner and your effective permission.
//	@Tags			Shopping Lists
//	@Produce		json
//	@Security		Bearer
//	@Param			id	path		string	true	"shopping list id"	format(uuid)
//	@Success		200	{object}	planning.ShoppingListDetail	"shopping list"
//	@Failure		401	{string}	string					"Unauthorized"
//	@Failure		404	{string}	string					"Not Found"
//	@Failure		500	{object}	render.ErrorResponse	"Internal Server Error"
//	@Router			/api/v1/user/shopping-lists/{id} [get]
func GetShoppingList(w http.ResponseWriter, r *http.Request) {
	actorID, ok := GetUserIDFromContext(r)
	if !ok {
		w.WriteHeader(http.StatusUnauthorized)
		return
	}
	id, ok := ParseParamUUID(w, r, "id")
	if !ok {
		return
	}
	detail, found, err := planning.R().GetShoppingList(actorID, id)
	if err != nil {
		render.Error(w, r, err, "Get shopping list")
		return
	}
	if !found {
		w.WriteHeader(http.StatusNotFound)
		return
	}
	render.JSON(w, r, detail)
}

// UpdateShoppingList godoc
//
//	@ID				UpdateShoppingList
//	@Summary		Rename / update a shopping list
//	@Description	Updates the name and description of one of the authenticated user's shopping lists (owner only).
//	@Tags			Shopping Lists
//	@Accept			json
//	@Produce		json
//	@Security		Bearer
//	@Param			id		path		string						true	"shopping list id"	format(uuid)
//	@Param			request	body		planning.ShoppingListInput	true	"shopping list payload"
//	@Success		200		{object}	planning.ShoppingListDetail	"updated shopping list"
//	@Failure		400		{object}	render.ErrorResponse	"Bad Request / shopping-list-name-required / shopping-list-name-conflict"
//	@Failure		401		{string}	string					"Unauthorized"
//	@Failure		404		{string}	string					"Not Found"
//	@Failure		500		{object}	render.ErrorResponse	"Internal Server Error"
//	@Router			/api/v1/user/shopping-lists/{id} [put]
func UpdateShoppingList(w http.ResponseWriter, r *http.Request) {
	userID, ok := GetUserIDFromContext(r)
	if !ok {
		w.WriteHeader(http.StatusUnauthorized)
		return
	}
	id, ok := ParseParamUUID(w, r, "id")
	if !ok {
		return
	}
	input, ok := decodeShoppingListInput(w, r)
	if !ok {
		return
	}

	if err := planning.R().UpdateShoppingList(userID, id, input); err != nil {
		switch {
		case errors.Is(err, planning.ErrShoppingListNotFound):
			w.WriteHeader(http.StatusNotFound)
		case errors.Is(err, planning.ErrShoppingListNameConflict):
			render.BadRequest(w, r, err)
		default:
			render.Error(w, r, err, "Update shopping list")
		}
		return
	}
	writeShoppingListDetail(w, r, userID, id)
}

// DeleteShoppingList godoc
//
//	@ID				DeleteShoppingList
//	@Summary		Delete a shopping list
//	@Description	Deletes one of the authenticated user's shopping lists (owner only). Items and shares are removed.
//	@Tags			Shopping Lists
//	@Security		Bearer
//	@Param			id	path	string	true	"shopping list id"	format(uuid)
//	@Success		204
//	@Failure		401	{string}	string					"Unauthorized"
//	@Failure		404	{string}	string					"Not Found"
//	@Failure		500	{object}	render.ErrorResponse	"Internal Server Error"
//	@Router			/api/v1/user/shopping-lists/{id} [delete]
func DeleteShoppingList(w http.ResponseWriter, r *http.Request) {
	userID, ok := GetUserIDFromContext(r)
	if !ok {
		w.WriteHeader(http.StatusUnauthorized)
		return
	}
	id, ok := ParseParamUUID(w, r, "id")
	if !ok {
		return
	}
	if err := planning.R().DeleteShoppingList(userID, id); err != nil {
		if errors.Is(err, planning.ErrShoppingListNotFound) {
			w.WriteHeader(http.StatusNotFound)
			return
		}
		render.Error(w, r, err, "Delete shopping list")
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// setShoppingListArchived is the shared body of the archive/unarchive handlers.
func setShoppingListArchived(w http.ResponseWriter, r *http.Request, archived bool, ctx string) {
	userID, ok := GetUserIDFromContext(r)
	if !ok {
		w.WriteHeader(http.StatusUnauthorized)
		return
	}
	id, ok := ParseParamUUID(w, r, "id")
	if !ok {
		return
	}
	if err := planning.R().SetShoppingListArchived(userID, id, archived); err != nil {
		switch {
		case errors.Is(err, planning.ErrShoppingListNotFound):
			w.WriteHeader(http.StatusNotFound)
		case errors.Is(err, planning.ErrShoppingListNameConflict):
			render.BadRequest(w, r, err)
		default:
			render.Error(w, r, err, ctx)
		}
		return
	}
	writeShoppingListDetail(w, r, userID, id)
}

// ArchiveShoppingList godoc
//
//	@ID				ArchiveShoppingList
//	@Summary		Archive a shopping list
//	@Description	Archives one of the authenticated user's shopping lists (owner only). Archived lists drop out of the default listing and out of recipients' shared listings; idempotent. Returns the refreshed list.
//	@Tags			Shopping Lists
//	@Produce		json
//	@Security		Bearer
//	@Param			id	path		string	true	"shopping list id"	format(uuid)
//	@Success		200	{object}	planning.ShoppingListDetail	"archived shopping list"
//	@Failure		401	{string}	string					"Unauthorized"
//	@Failure		404	{string}	string					"Not Found"
//	@Failure		500	{object}	render.ErrorResponse	"Internal Server Error"
//	@Router			/api/v1/user/shopping-lists/{id}/archive [put]
func ArchiveShoppingList(w http.ResponseWriter, r *http.Request) {
	setShoppingListArchived(w, r, true, "Archive shopping list")
}

// UnarchiveShoppingList godoc
//
//	@ID				UnarchiveShoppingList
//	@Summary		Restore an archived shopping list
//	@Description	Restores one of the authenticated user's archived shopping lists back to active (owner only); idempotent. Fails with a name conflict if an active list already uses the same name. Returns the refreshed list.
//	@Tags			Shopping Lists
//	@Produce		json
//	@Security		Bearer
//	@Param			id	path		string	true	"shopping list id"	format(uuid)
//	@Success		200	{object}	planning.ShoppingListDetail	"restored shopping list"
//	@Failure		400	{object}	render.ErrorResponse	"Bad Request / shopping-list-name-conflict"
//	@Failure		401	{string}	string					"Unauthorized"
//	@Failure		404	{string}	string					"Not Found"
//	@Failure		500	{object}	render.ErrorResponse	"Internal Server Error"
//	@Router			/api/v1/user/shopping-lists/{id}/archive [delete]
func UnarchiveShoppingList(w http.ResponseWriter, r *http.Request) {
	setShoppingListArchived(w, r, false, "Unarchive shopping list")
}

// AddShoppingListItem godoc
//
//	@ID				AddShoppingListItem
//	@Summary		Add an item to a shopping list
//	@Description	Appends an item to a shopping list you own or can edit. Returns the refreshed list.
//	@Tags			Shopping Lists
//	@Accept			json
//	@Produce		json
//	@Security		Bearer
//	@Param			id		path		string							true	"shopping list id"	format(uuid)
//	@Param			request	body		planning.ShoppingListItemInput	true	"item payload"
//	@Success		200		{object}	planning.ShoppingListDetail		"updated shopping list"
//	@Failure		400		{object}	render.ErrorResponse	"Bad Request / shopping-list-item-name-required"
//	@Failure		401		{string}	string					"Unauthorized"
//	@Failure		403		{object}	render.ErrorResponse	"Forbidden / planning-forbidden"
//	@Failure		404		{string}	string					"Not Found"
//	@Failure		500		{object}	render.ErrorResponse	"Internal Server Error"
//	@Router			/api/v1/user/shopping-lists/{id}/items [post]
func AddShoppingListItem(w http.ResponseWriter, r *http.Request) {
	actorID, ok := GetUserIDFromContext(r)
	if !ok {
		w.WriteHeader(http.StatusUnauthorized)
		return
	}
	listID, ok := ParseParamUUID(w, r, "id")
	if !ok {
		return
	}
	input, ok := decodeShoppingItemInput(w, r)
	if !ok {
		return
	}
	if _, err := planning.R().AddShoppingListItem(actorID, listID, input); err != nil {
		writeShoppingItemError(w, r, err, "Add shopping list item")
		return
	}
	writeShoppingListDetail(w, r, actorID, listID)
}

// UpdateShoppingListItem godoc
//
//	@ID				UpdateShoppingListItem
//	@Summary		Update a shopping-list item
//	@Description	Applies a partial update to an item (e.g. toggle checked) on a list you own or can edit. Returns the refreshed list.
//	@Tags			Shopping Lists
//	@Accept			json
//	@Produce		json
//	@Security		Bearer
//	@Param			id		path		string							true	"shopping list id"	format(uuid)
//	@Param			itemId	path		string							true	"item id"			format(uuid)
//	@Param			request	body		planning.ShoppingListItemPatch	true	"partial item payload"
//	@Success		200		{object}	planning.ShoppingListDetail		"updated shopping list"
//	@Failure		400		{object}	render.ErrorResponse	"Bad Request"
//	@Failure		401		{string}	string					"Unauthorized"
//	@Failure		403		{object}	render.ErrorResponse	"Forbidden / planning-forbidden"
//	@Failure		404		{string}	string					"Not Found"
//	@Failure		500		{object}	render.ErrorResponse	"Internal Server Error"
//	@Router			/api/v1/user/shopping-lists/{id}/items/{itemId} [put]
func UpdateShoppingListItem(w http.ResponseWriter, r *http.Request) {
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
	var patch planning.ShoppingListItemPatch
	if err := json.NewDecoder(r.Body).Decode(&patch); err != nil {
		zap.L().Warn("ShoppingListItemPatch json decode", zap.Error(err))
		render.BadRequest(w, r, nil)
		return
	}
	if err := planning.R().UpdateShoppingListItem(actorID, listID, itemID, patch); err != nil {
		writeShoppingItemError(w, r, err, "Update shopping list item")
		return
	}
	writeShoppingListDetail(w, r, actorID, listID)
}

// RemoveShoppingListItem godoc
//
//	@ID				RemoveShoppingListItem
//	@Summary		Remove a shopping-list item
//	@Description	Removes an item from a list you own or can edit. Returns the refreshed list.
//	@Tags			Shopping Lists
//	@Produce		json
//	@Security		Bearer
//	@Param			id		path		string	true	"shopping list id"	format(uuid)
//	@Param			itemId	path		string	true	"item id"			format(uuid)
//	@Success		200		{object}	planning.ShoppingListDetail	"updated shopping list"
//	@Failure		401		{string}	string					"Unauthorized"
//	@Failure		403		{object}	render.ErrorResponse	"Forbidden / planning-forbidden"
//	@Failure		404		{string}	string					"Not Found"
//	@Failure		500		{object}	render.ErrorResponse	"Internal Server Error"
//	@Router			/api/v1/user/shopping-lists/{id}/items/{itemId} [delete]
func RemoveShoppingListItem(w http.ResponseWriter, r *http.Request) {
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
	if err := planning.R().RemoveShoppingListItem(actorID, listID, itemID); err != nil {
		writeShoppingItemError(w, r, err, "Remove shopping list item")
		return
	}
	writeShoppingListDetail(w, r, actorID, listID)
}

// RemoveShoppingListRecipe godoc
//
//	@ID				RemoveShoppingListRecipe
//	@Summary		Remove a whole recipe's items from a shopping list
//	@Description	Removes every item of a list that was generated from the given recipe, in one call, on a list you own or can edit. Returns the refreshed list and the number of items removed (0 if the recipe contributed nothing).
//	@Tags			Shopping Lists
//	@Produce		json
//	@Security		Bearer
//	@Param			id			path		string	true	"shopping list id"	format(uuid)
//	@Param			recipeId	path		string	true	"recipe id"			format(uuid)
//	@Success		200			{object}	shoppingListRemovalResult	"refreshed list + number of items removed"
//	@Failure		401			{string}	string					"Unauthorized"
//	@Failure		403			{object}	render.ErrorResponse	"Forbidden / planning-forbidden"
//	@Failure		404			{string}	string					"Not Found"
//	@Failure		500			{object}	render.ErrorResponse	"Internal Server Error"
//	@Router			/api/v1/user/shopping-lists/{id}/items/from-recipe/{recipeId} [delete]
func RemoveShoppingListRecipe(w http.ResponseWriter, r *http.Request) {
	actorID, ok := GetUserIDFromContext(r)
	if !ok {
		w.WriteHeader(http.StatusUnauthorized)
		return
	}
	listID, ok := ParseParamUUID(w, r, "id")
	if !ok {
		return
	}
	recipeID, ok := ParseParamUUID(w, r, "recipeId")
	if !ok {
		return
	}
	removed, err := planning.R().RemoveShoppingListItemsByRecipe(actorID, listID, recipeID)
	if err != nil {
		writeShoppingItemError(w, r, err, "Remove recipe from shopping list")
		return
	}
	writeShoppingListRemoval(w, r, actorID, listID, removed)
}

// AddShoppingListItemsFromRecipe godoc
//
//	@ID				AddShoppingListItemsFromRecipe
//	@Summary		Add a recipe's ingredients to a shopping list
//	@Description	Appends the ingredients of a recipe you can access (owned or shared) as items to a shopping list you own or can edit. Pass servings to scale the quantities for a different number of persons than the recipe's own servings. Returns the refreshed list.
//	@Tags			Shopping Lists
//	@Produce		json
//	@Security		Bearer
//	@Param			id			path		string	true	"shopping list id"	format(uuid)
//	@Param			recipeId	path		string	true	"recipe id"			format(uuid)
//	@Param			servings	query		integer	false	"number of persons to scale quantities to (defaults to the recipe's own servings)"
//	@Success		200			{object}	shoppingListGenerationResult	"refreshed list + number of items added"
//	@Failure		400			{object}	render.ErrorResponse	"Bad Request"
//	@Failure		401			{string}	string					"Unauthorized"
//	@Failure		403			{object}	render.ErrorResponse	"Forbidden / planning-forbidden"
//	@Failure		404			{string}	string					"Not Found"
//	@Failure		500			{object}	render.ErrorResponse	"Internal Server Error"
//	@Router			/api/v1/user/shopping-lists/{id}/items/from-recipe/{recipeId} [post]
func AddShoppingListItemsFromRecipe(w http.ResponseWriter, r *http.Request) {
	actorID, ok := GetUserIDFromContext(r)
	if !ok {
		w.WriteHeader(http.StatusUnauthorized)
		return
	}
	listID, ok := ParseParamUUID(w, r, "id")
	if !ok {
		return
	}
	recipeID, ok := ParseParamUUID(w, r, "recipeId")
	if !ok {
		return
	}
	servings, err := parseOptInt(r.URL.Query().Get("servings"))
	if err != nil {
		render.BadRequest(w, r, err)
		return
	}

	rec, _, found, err := recipes.R().GetSharedRecipe(actorID, recipeID)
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
	added, err := planning.R().AddShoppingListItems(actorID, listID, items)
	if err != nil {
		writeShoppingItemError(w, r, err, "Add recipe ingredients to shopping list")
		return
	}
	writeShoppingListGeneration(w, r, actorID, listID, added)
}

// ReplaceShoppingListItemsFromRecipe godoc
//
//	@ID				ReplaceShoppingListItemsFromRecipe
//	@Summary		Re-generate a recipe's items at a new serving count
//	@Description	Replaces every item a recipe contributed to a shopping list with a freshly-scaled set for the given number of persons (remove + re-add in one call), on a list you own or can edit. This is how the number of persons is changed for a recipe already in the list: an in-place re-scale is deliberately not offered, because it cannot reconcile items already checked off. The checked state of THIS recipe's items is reset (you are redefining what to buy); other recipes are untouched. Omit servings to reset to the recipe's own servings. Returns the refreshed list with the removed and added counts.
//	@Tags			Shopping Lists
//	@Produce		json
//	@Security		Bearer
//	@Param			id			path		string	true	"shopping list id"	format(uuid)
//	@Param			recipeId	path		string	true	"recipe id"			format(uuid)
//	@Param			servings	query		integer	false	"number of persons to scale quantities to (defaults to the recipe's own servings)"
//	@Success		200			{object}	shoppingListReplaceResult	"refreshed list + removed/added counts"
//	@Failure		400			{object}	render.ErrorResponse	"Bad Request"
//	@Failure		401			{string}	string					"Unauthorized"
//	@Failure		403			{object}	render.ErrorResponse	"Forbidden / planning-forbidden"
//	@Failure		404			{string}	string					"Not Found"
//	@Failure		500			{object}	render.ErrorResponse	"Internal Server Error"
//	@Router			/api/v1/user/shopping-lists/{id}/items/from-recipe/{recipeId} [put]
func ReplaceShoppingListItemsFromRecipe(w http.ResponseWriter, r *http.Request) {
	actorID, ok := GetUserIDFromContext(r)
	if !ok {
		w.WriteHeader(http.StatusUnauthorized)
		return
	}
	listID, ok := ParseParamUUID(w, r, "id")
	if !ok {
		return
	}
	recipeID, ok := ParseParamUUID(w, r, "recipeId")
	if !ok {
		return
	}
	servings, err := parseOptInt(r.URL.Query().Get("servings"))
	if err != nil {
		render.BadRequest(w, r, err)
		return
	}

	// Load the recipe first: if it is no longer accessible we must not destroy the existing
	// items (we could not re-add them).
	rec, _, found, err := recipes.R().GetSharedRecipe(actorID, recipeID)
	if err != nil {
		render.Error(w, r, err, "Load recipe for shopping list")
		return
	}
	if !found {
		w.WriteHeader(http.StatusNotFound)
		return
	}

	removed, err := planning.R().RemoveShoppingListItemsByRecipe(actorID, listID, recipeID)
	if err != nil {
		writeShoppingItemError(w, r, err, "Replace recipe in shopping list")
		return
	}

	effectiveServings := rec.Servings
	if servings != nil {
		effectiveServings = *servings
	}
	items := recipeToItems(rec, planning.ScaleFactor(servings, rec.Servings), effectiveServings)
	added, err := planning.R().AddShoppingListItems(actorID, listID, items)
	if err != nil {
		writeShoppingItemError(w, r, err, "Replace recipe in shopping list")
		return
	}
	writeShoppingListReplacement(w, r, actorID, listID, removed, added)
}

// AddShoppingListItemsFromMealPlan godoc
//
//	@ID				AddShoppingListItemsFromMealPlan
//	@Summary		Add a meal plan's recipe ingredients to a shopping list
//	@Description	Appends the ingredients of every recipe entry in a meal plan you can access, as items, to a shopping list you own or can edit. Free-text entries are ignored. Returns the refreshed list and the number of items added.
//	@Tags			Shopping Lists
//	@Produce		json
//	@Security		Bearer
//	@Param			id			path		string	true	"shopping list id"	format(uuid)
//	@Param			mealPlanId	path		string	true	"meal plan id"		format(uuid)
//	@Success		200			{object}	shoppingListGenerationResult	"refreshed list + number of items added"
//	@Failure		401			{string}	string					"Unauthorized"
//	@Failure		403			{object}	render.ErrorResponse	"Forbidden / planning-forbidden"
//	@Failure		404			{string}	string					"Not Found"
//	@Failure		500			{object}	render.ErrorResponse	"Internal Server Error"
//	@Router			/api/v1/user/shopping-lists/{id}/items/from-meal-plan/{mealPlanId} [post]
func AddShoppingListItemsFromMealPlan(w http.ResponseWriter, r *http.Request) {
	actorID, ok := GetUserIDFromContext(r)
	if !ok {
		w.WriteHeader(http.StatusUnauthorized)
		return
	}
	listID, ok := ParseParamUUID(w, r, "id")
	if !ok {
		return
	}
	mealPlanID, ok := ParseParamUUID(w, r, "mealPlanId")
	if !ok {
		return
	}

	plan, found, err := planning.R().GetMealPlan(actorID, mealPlanID)
	if err != nil {
		render.Error(w, r, err, "Load meal plan for shopping list")
		return
	}
	if !found {
		w.WriteHeader(http.StatusNotFound)
		return
	}

	items, ok := mealPlanItems(w, r, plan)
	if !ok {
		return
	}
	added, err := planning.R().AddShoppingListItems(actorID, listID, items)
	if err != nil {
		writeShoppingItemError(w, r, err, "Add meal plan ingredients to shopping list")
		return
	}
	writeShoppingListGeneration(w, r, actorID, listID, added)
}

// mealPlanItems resolves every recipe entry of a meal plan (with the plan owner's access,
// which covers the owner's own and shared recipes referenced by the plan) into enriched
// shopping-list item inputs. Each recipe's quantities are scaled to the entry's servings
// override when set (otherwise the recipe's own servings). Free-text entries and recipes
// the owner can no longer access are skipped.
func mealPlanItems(w http.ResponseWriter, r *http.Request, plan planning.MealPlanDetail) ([]planning.ShoppingListItemInput, bool) {
	var items []planning.ShoppingListItemInput
	for _, e := range plan.Entries {
		if e.RecipeID == nil {
			continue
		}
		rec, _, ok, err := recipes.R().GetSharedRecipe(plan.UserID, *e.RecipeID)
		if err != nil {
			render.Error(w, r, err, "Load recipe for shopping list")
			return nil, false
		}
		if !ok {
			continue
		}
		entryServings := rec.Servings
		if e.Servings != nil {
			entryServings = *e.Servings
		}
		items = append(items, recipeToItems(rec, planning.ScaleFactor(e.Servings, rec.Servings), entryServings)...)
	}
	return items, true
}

// CreateShoppingListFromMealPlan godoc
//
//	@ID				CreateShoppingListFromMealPlan
//	@Summary		Create a shopping list from a meal plan
//	@Description	Creates a new shopping list and populates it with the ingredients of every recipe entry in a meal plan you can access, in one call. Free-text entries are ignored. The optional body sets the name/description; when the name is empty it defaults to the meal plan's name. Returns the created list and the number of items added.
//	@Tags			Shopping Lists
//	@Accept			json
//	@Produce		json
//	@Security		Bearer
//	@Param			mealPlanId	path		string						true	"meal plan id"	format(uuid)
//	@Param			request		body		planning.ShoppingListInput	false	"optional name/description"
//	@Success		200			{object}	shoppingListGenerationResult	"created list + number of items added"
//	@Failure		400			{object}	render.ErrorResponse	"Bad Request / shopping-list-name-conflict"
//	@Failure		401			{string}	string					"Unauthorized"
//	@Failure		404			{string}	string					"Not Found"
//	@Failure		500			{object}	render.ErrorResponse	"Internal Server Error"
//	@Router			/api/v1/user/shopping-lists/from-meal-plan/{mealPlanId} [post]
func CreateShoppingListFromMealPlan(w http.ResponseWriter, r *http.Request) {
	actorID, ok := GetUserIDFromContext(r)
	if !ok {
		w.WriteHeader(http.StatusUnauthorized)
		return
	}
	mealPlanID, ok := ParseParamUUID(w, r, "mealPlanId")
	if !ok {
		return
	}

	plan, found, err := planning.R().GetMealPlan(actorID, mealPlanID)
	if err != nil {
		render.Error(w, r, err, "Load meal plan for shopping list")
		return
	}
	if !found {
		w.WriteHeader(http.StatusNotFound)
		return
	}

	// Body is optional; an empty/absent name falls back to the meal plan's name.
	var input planning.ShoppingListInput
	if r.Body != nil {
		_ = json.NewDecoder(r.Body).Decode(&input)
	}
	input.Normalize()
	if input.Name == "" {
		input.Name = plan.Name
	}

	listID, err := planning.R().CreateShoppingList(actorID, input)
	if err != nil {
		if errors.Is(err, planning.ErrShoppingListNameConflict) {
			render.BadRequest(w, r, err)
			return
		}
		render.Error(w, r, err, "Create shopping list from meal plan")
		return
	}

	items, ok := mealPlanItems(w, r, plan)
	if !ok {
		return
	}
	added, err := planning.R().AddShoppingListItems(actorID, listID, items)
	if err != nil {
		writeShoppingItemError(w, r, err, "Add meal plan ingredients to shopping list")
		return
	}
	writeShoppingListGeneration(w, r, actorID, listID, added)
}

// ShareShoppingList godoc
//
//	@ID				ShareShoppingList
//	@Summary		Share a shopping list with a user
//	@Description	Grants another user (addressed by email) read or edit access to one of the authenticated user's shopping lists. Edit lets them check off and add items. Re-sharing updates the level.
//	@Tags			Shopping Lists
//	@Accept			json
//	@Security		Bearer
//	@Param			id		path	string			true	"shopping list id"	format(uuid)
//	@Param			request	body	shareRequest	true	"target email + permission (read|edit)"
//	@Success		204
//	@Failure		400	{object}	render.ErrorResponse	"Bad Request / recipe-share-self / recipe-share-user-not-found / recipe-share-permission-invalid"
//	@Failure		401	{string}	string					"Unauthorized"
//	@Failure		404	{string}	string					"Not Found / shopping-list-not-found"
//	@Failure		500	{object}	render.ErrorResponse	"Internal Server Error"
//	@Router			/api/v1/user/shopping-lists/{id}/shares [post]
func ShareShoppingList(w http.ResponseWriter, r *http.Request) {
	ownerID, ok := GetUserIDFromContext(r)
	if !ok {
		w.WriteHeader(http.StatusUnauthorized)
		return
	}
	listID, ok := ParseParamUUID(w, r, "id")
	if !ok {
		return
	}
	targetID, permission, _, ok := resolveShareTarget(w, r, ownerID)
	if !ok {
		return
	}
	created, err := planning.R().ShareShoppingList(ownerID, listID, targetID, permission)
	if err != nil {
		if errors.Is(err, planning.ErrShoppingListNotFound) {
			w.WriteHeader(http.StatusNotFound)
			return
		}
		render.Error(w, r, err, "Share shopping list")
		return
	}
	if created {
		lid := listID
		emitShareNotification(ownerID, targetID, notifications.TypeShoppingListShared, shareRefs{ShoppingListID: &lid}, permission)
	}
	w.WriteHeader(http.StatusNoContent)
}

// ListShoppingListShares godoc
//
//	@ID				ListShoppingListShares
//	@Summary		List a shopping list's shares
//	@Description	Lists the users one of the authenticated user's shopping lists is shared with.
//	@Tags			Shopping Lists
//	@Produce		json
//	@Security		Bearer
//	@Param			id	path		string	true	"shopping list id"	format(uuid)
//	@Success		200	{array}		planning.ShoppingListShare	"shares"
//	@Failure		401	{string}	string					"Unauthorized"
//	@Failure		500	{object}	render.ErrorResponse	"Internal Server Error"
//	@Router			/api/v1/user/shopping-lists/{id}/shares [get]
func ListShoppingListShares(w http.ResponseWriter, r *http.Request) {
	ownerID, ok := GetUserIDFromContext(r)
	if !ok {
		w.WriteHeader(http.StatusUnauthorized)
		return
	}
	listID, ok := ParseParamUUID(w, r, "id")
	if !ok {
		return
	}
	shares, err := planning.R().ListShoppingListShares(ownerID, listID)
	if err != nil {
		render.Error(w, r, err, "List shopping list shares")
		return
	}
	render.JSON(w, r, shares)
}

// UnshareShoppingList godoc
//
//	@ID				UnshareShoppingList
//	@Summary		Revoke a shopping list share
//	@Description	Revokes a user's access to one of the authenticated user's shopping lists.
//	@Tags			Shopping Lists
//	@Security		Bearer
//	@Param			id		path	string	true	"shopping list id"					format(uuid)
//	@Param			userId	path	string	true	"user id the list was shared with"	format(uuid)
//	@Success		204
//	@Failure		401	{string}	string					"Unauthorized"
//	@Failure		500	{object}	render.ErrorResponse	"Internal Server Error"
//	@Router			/api/v1/user/shopping-lists/{id}/shares/{userId} [delete]
func UnshareShoppingList(w http.ResponseWriter, r *http.Request) {
	ownerID, ok := GetUserIDFromContext(r)
	if !ok {
		w.WriteHeader(http.StatusUnauthorized)
		return
	}
	listID, ok := ParseParamUUID(w, r, "id")
	if !ok {
		return
	}
	targetID, ok := ParseParamUUID(w, r, "userId")
	if !ok {
		return
	}
	if err := planning.R().UnshareShoppingList(ownerID, listID, targetID); err != nil {
		render.Error(w, r, err, "Unshare shopping list")
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// ListSharedShoppingLists godoc
//
//	@ID				ListSharedShoppingLists
//	@Summary		List shopping lists shared with you (deprecated)
//	@Description	Deprecated: use GET /shopping-lists?source=family,shared instead.
//	@Tags			Shopping Lists
//	@Produce		json
//	@Security		Bearer
//	@Success		200	{array}		planning.ShoppingList	"shared shopping lists"
//	@Failure		401	{string}	string					"Unauthorized"
//	@Failure		500	{object}	render.ErrorResponse	"Internal Server Error"
//	@Router			/api/v1/user/shared/shopping-lists [get]
func ListSharedShoppingLists(w http.ResponseWriter, r *http.Request) {
	viewerID, ok := GetUserIDFromContext(r)
	if !ok {
		w.WriteHeader(http.StatusUnauthorized)
		return
	}
	filter := planning.ShoppingListListFilter{
		Archived: false,
		Sources:  []string{recipes.SourceFamily, recipes.SourceShared},
	}
	list, err := planning.R().ListShoppingLists(viewerID, filter)
	if err != nil {
		render.Error(w, r, err, "List shared shopping lists")
		return
	}
	render.JSON(w, r, list)
}
