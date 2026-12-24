package handlers

import (
	"encoding/json"
	"errors"
	"net/http"

	"github.com/Zapharaos/flav/backend/internal/handlers/render"
	"github.com/Zapharaos/flav/backend/internal/planning"
	"github.com/Zapharaos/flav/backend/internal/recipes"
	"github.com/Zapharaos/flav/backend/internal/wishes"
	"github.com/google/uuid"
)

// Family sharing is the counterpart of the per-user share sub-resources
// (/{id}/shares): a grant targets a whole family group instead of one user, has a
// fixed strength (read for recipes and collections, edit for the planning entities and
// wishes), and always exposes the owner's note. Absence of any grant means the
// entity is family-private.
//
// Each entity exposes the same three routes:
//
//	GET    /{id}/family-shares              → the family group ids it is shared with
//	PUT    /{id}/family-shares              → replace the whole set (body: {"familyIds": [...]})
//	PUT    /{id}/family-shares/{familyId}   → grant one group (idempotent)
//	DELETE /{id}/family-shares/{familyId}   → revoke one group (no-op when absent)
//
// The same set can also be written in one shot through the entity's create/update
// payload (`familyIds`); these routes exist so the UI can toggle a single family
// without re-sending the entity.

// familySharesRequest is the body of the PUT /{id}/family-shares replace route.
type familySharesRequest struct {
	FamilyIDs []uuid.UUID `json:"familyIds"`
}

// decodeFamilySharesRequest reads the replace body and validates that the caller belongs
// to every newly listed group (see validateFamilyIDsUpdate).
func decodeFamilySharesRequest(w http.ResponseWriter, r *http.Request, ownerID, entityID uuid.UUID,
	listGrants func(ownerID, entityID uuid.UUID) ([]uuid.UUID, error)) ([]uuid.UUID, bool) {
	var body familySharesRequest
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		render.BadRequest(w, r, errors.New("invalid body"))
		return nil, false
	}
	if body.FamilyIDs == nil {
		body.FamilyIDs = []uuid.UUID{}
	}
	if !validateFamilyIDsUpdate(w, r, ownerID, entityID, &body.FamilyIDs, listGrants) {
		return nil, false
	}
	return body.FamilyIDs, true
}

// parseEntityAndFamily parses the {id} and {familyId} path params. Revoking needs nothing
// more: an owner can still revoke a grant to a group they left.
func parseEntityAndFamily(w http.ResponseWriter, r *http.Request) (entityID, familyID uuid.UUID, ok bool) {
	entityID, ok = ParseParamUUID(w, r, "id")
	if !ok {
		return uuid.Nil, uuid.Nil, false
	}
	familyID, ok = ParseParamUUID(w, r, "familyId")
	return entityID, familyID, ok
}

// parseEntityAndOwnFamily is parseEntityAndFamily for a new grant: the caller must belong
// to the family group.
func parseEntityAndOwnFamily(w http.ResponseWriter, r *http.Request, viewerID uuid.UUID) (entityID, familyID uuid.UUID, ok bool) {
	entityID, familyID, ok = parseEntityAndFamily(w, r)
	if !ok {
		return uuid.Nil, uuid.Nil, false
	}
	return entityID, familyID, validateFamilyIDs(w, r, viewerID, &[]uuid.UUID{familyID})
}

// renderFamilyShares writes a list result, mapping a not-found error to 404.
func renderFamilyShares(w http.ResponseWriter, r *http.Request, ids []uuid.UUID, err error, op string) {
	if err != nil {
		if isNotFoundErr(err) {
			w.WriteHeader(http.StatusNotFound)
			return
		}
		render.Error(w, r, err, op)
		return
	}
	render.JSON(w, r, ids)
}

// renderFamilyShareMutation writes 204, mapping a not-found error to 404.
func renderFamilyShareMutation(w http.ResponseWriter, r *http.Request, err error, op string) {
	if err != nil {
		if isNotFoundErr(err) {
			w.WriteHeader(http.StatusNotFound)
			return
		}
		render.Error(w, r, err, op)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// isNotFoundErr reports whether err is one of the domains' "entity not found / not
// owned" sentinels, which the family-share routes surface as 404.
func isNotFoundErr(err error) bool {
	return errors.Is(err, recipes.ErrNotFound) ||
		errors.Is(err, recipes.ErrCollectionNotFound) ||
		errors.Is(err, planning.ErrMealPlanNotFound) ||
		errors.Is(err, planning.ErrShoppingListNotFound) ||
		errors.Is(err, wishes.ErrWishNotFound)
}

// --- Recipes --------------------------------------------------------------------

// ListRecipeFamilyShares godoc
//
//	@ID				ListRecipeFamilyShares
//	@Summary		List a recipe's family shares
//	@Description	Returns the ids of the family groups this recipe is shared with. Owner-scoped: a non-owner gets an empty list.
//	@Tags			Recipe Sharing
//	@Produce		json
//	@Security		Bearer
//	@Param			id	path		string	true	"recipe id"	format(uuid)
//	@Success		200	{array}		string					"family group ids"
//	@Failure		401	{string}	string					"Unauthorized"
//	@Failure		500	{object}	render.ErrorResponse	"Internal Server Error"
//	@Router			/api/v1/user/recipes/{id}/family-shares [get]
func ListRecipeFamilyShares(w http.ResponseWriter, r *http.Request) {
	ownerID, ok := GetUserIDFromContext(r)
	if !ok {
		w.WriteHeader(http.StatusUnauthorized)
		return
	}
	recipeID, ok := ParseParamUUID(w, r, "id")
	if !ok {
		return
	}
	ids, err := recipes.R().ListRecipeFamilyShares(ownerID, recipeID)
	renderFamilyShares(w, r, ids, err, "List recipe family shares")
}

// SetRecipeFamilyShares godoc
//
//	@ID				SetRecipeFamilyShares
//	@Summary		Replace a recipe's family shares
//	@Description	Replaces the set of family groups this recipe is shared with. An empty list makes the recipe family-private. Every id must be a group the owner belongs to.
//	@Tags			Recipe Sharing
//	@Accept			json
//	@Security		Bearer
//	@Param			id		path	string				true	"recipe id"	format(uuid)
//	@Param			request	body	familySharesRequest	true	"family group ids"
//	@Success		204
//	@Failure		400	{object}	render.ErrorResponse	"Bad Request — not a member of one of the groups"
//	@Failure		401	{string}	string					"Unauthorized"
//	@Failure		404	{string}	string					"Not Found"
//	@Failure		500	{object}	render.ErrorResponse	"Internal Server Error"
//	@Router			/api/v1/user/recipes/{id}/family-shares [put]
func SetRecipeFamilyShares(w http.ResponseWriter, r *http.Request) {
	ownerID, ok := GetUserIDFromContext(r)
	if !ok {
		w.WriteHeader(http.StatusUnauthorized)
		return
	}
	recipeID, ok := ParseParamUUID(w, r, "id")
	if !ok {
		return
	}
	ids, ok := decodeFamilySharesRequest(w, r, ownerID, recipeID, recipes.R().ListRecipeFamilyShares)
	if !ok {
		return
	}
	err := recipes.R().SetRecipeFamilyShares(ownerID, recipeID, ids)
	renderFamilyShareMutation(w, r, err, "Set recipe family shares")
}

// ShareRecipeWithFamily godoc
//
//	@ID				ShareRecipeWithFamily
//	@Summary		Share a recipe with one family group
//	@Description	Grants a single family group access to the recipe. Idempotent.
//	@Tags			Recipe Sharing
//	@Security		Bearer
//	@Param			id			path	string	true	"recipe id"			format(uuid)
//	@Param			familyId	path	string	true	"family group id"	format(uuid)
//	@Success		204
//	@Failure		400	{object}	render.ErrorResponse	"Bad Request — not a member of the group"
//	@Failure		401	{string}	string					"Unauthorized"
//	@Failure		404	{string}	string					"Not Found"
//	@Failure		500	{object}	render.ErrorResponse	"Internal Server Error"
//	@Router			/api/v1/user/recipes/{id}/family-shares/{familyId} [put]
func ShareRecipeWithFamily(w http.ResponseWriter, r *http.Request) {
	ownerID, ok := GetUserIDFromContext(r)
	if !ok {
		w.WriteHeader(http.StatusUnauthorized)
		return
	}
	recipeID, familyID, ok := parseEntityAndOwnFamily(w, r, ownerID)
	if !ok {
		return
	}
	_, err := recipes.R().ShareRecipeWithFamily(ownerID, recipeID, familyID)
	renderFamilyShareMutation(w, r, err, "Share recipe with family")
}

// UnshareRecipeFromFamily godoc
//
//	@ID				UnshareRecipeFromFamily
//	@Summary		Revoke a recipe's family share
//	@Description	Revokes a single family group's access to the recipe. No-op when no grant exists.
//	@Tags			Recipe Sharing
//	@Security		Bearer
//	@Param			id			path	string	true	"recipe id"			format(uuid)
//	@Param			familyId	path	string	true	"family group id"	format(uuid)
//	@Success		204
//	@Failure		400	{object}	render.ErrorResponse	"Bad Request"
//	@Failure		401	{string}	string					"Unauthorized"
//	@Failure		500	{object}	render.ErrorResponse	"Internal Server Error"
//	@Router			/api/v1/user/recipes/{id}/family-shares/{familyId} [delete]
func UnshareRecipeFromFamily(w http.ResponseWriter, r *http.Request) {
	ownerID, ok := GetUserIDFromContext(r)
	if !ok {
		w.WriteHeader(http.StatusUnauthorized)
		return
	}
	recipeID, familyID, ok := parseEntityAndFamily(w, r)
	if !ok {
		return
	}
	err := recipes.R().UnshareRecipeFromFamily(ownerID, recipeID, familyID)
	renderFamilyShareMutation(w, r, err, "Unshare recipe from family")
}

// --- Collections ----------------------------------------------------------------

// ListCollectionFamilyShares godoc
//
//	@ID				ListCollectionFamilyShares
//	@Summary		List a collection's family shares
//	@Description	Returns the ids of the family groups this collection is shared with (owner-scoped).
//	@Tags			Collections
//	@Produce		json
//	@Security		Bearer
//	@Param			id	path		string	true	"collection id"	format(uuid)
//	@Success		200	{array}		string					"family group ids"
//	@Failure		401	{string}	string					"Unauthorized"
//	@Failure		500	{object}	render.ErrorResponse	"Internal Server Error"
//	@Router			/api/v1/user/collections/{id}/family-shares [get]
func ListCollectionFamilyShares(w http.ResponseWriter, r *http.Request) {
	ownerID, ok := GetUserIDFromContext(r)
	if !ok {
		w.WriteHeader(http.StatusUnauthorized)
		return
	}
	collectionID, ok := ParseParamUUID(w, r, "id")
	if !ok {
		return
	}
	ids, err := recipes.R().ListCollectionFamilyShares(ownerID, collectionID)
	renderFamilyShares(w, r, ids, err, "List collection family shares")
}

// SetCollectionFamilyShares godoc
//
//	@ID				SetCollectionFamilyShares
//	@Summary		Replace a collection's family shares
//	@Description	Replaces the set of family groups this collection is shared with. An empty list makes it family-private.
//	@Tags			Collections
//	@Accept			json
//	@Security		Bearer
//	@Param			id		path	string				true	"collection id"	format(uuid)
//	@Param			request	body	familySharesRequest	true	"family group ids"
//	@Success		204
//	@Failure		400	{object}	render.ErrorResponse	"Bad Request"
//	@Failure		401	{string}	string					"Unauthorized"
//	@Failure		404	{string}	string					"Not Found"
//	@Failure		500	{object}	render.ErrorResponse	"Internal Server Error"
//	@Router			/api/v1/user/collections/{id}/family-shares [put]
func SetCollectionFamilyShares(w http.ResponseWriter, r *http.Request) {
	ownerID, ok := GetUserIDFromContext(r)
	if !ok {
		w.WriteHeader(http.StatusUnauthorized)
		return
	}
	collectionID, ok := ParseParamUUID(w, r, "id")
	if !ok {
		return
	}
	ids, ok := decodeFamilySharesRequest(w, r, ownerID, collectionID, recipes.R().ListCollectionFamilyShares)
	if !ok {
		return
	}
	err := recipes.R().SetCollectionFamilyShares(ownerID, collectionID, ids)
	renderFamilyShareMutation(w, r, err, "Set collection family shares")
}

// ShareCollectionWithFamily godoc
//
//	@ID				ShareCollectionWithFamily
//	@Summary		Share a collection with one family group
//	@Description	Grants a single family group access to the collection. Idempotent.
//	@Tags			Collections
//	@Security		Bearer
//	@Param			id			path	string	true	"collection id"		format(uuid)
//	@Param			familyId	path	string	true	"family group id"	format(uuid)
//	@Success		204
//	@Failure		400	{object}	render.ErrorResponse	"Bad Request"
//	@Failure		401	{string}	string					"Unauthorized"
//	@Failure		404	{string}	string					"Not Found"
//	@Failure		500	{object}	render.ErrorResponse	"Internal Server Error"
//	@Router			/api/v1/user/collections/{id}/family-shares/{familyId} [put]
func ShareCollectionWithFamily(w http.ResponseWriter, r *http.Request) {
	ownerID, ok := GetUserIDFromContext(r)
	if !ok {
		w.WriteHeader(http.StatusUnauthorized)
		return
	}
	collectionID, familyID, ok := parseEntityAndOwnFamily(w, r, ownerID)
	if !ok {
		return
	}
	_, err := recipes.R().ShareCollectionWithFamily(ownerID, collectionID, familyID)
	renderFamilyShareMutation(w, r, err, "Share collection with family")
}

// UnshareCollectionFromFamily godoc
//
//	@ID				UnshareCollectionFromFamily
//	@Summary		Revoke a collection's family share
//	@Description	Revokes a single family group's access to the collection. No-op when absent.
//	@Tags			Collections
//	@Security		Bearer
//	@Param			id			path	string	true	"collection id"		format(uuid)
//	@Param			familyId	path	string	true	"family group id"	format(uuid)
//	@Success		204
//	@Failure		400	{object}	render.ErrorResponse	"Bad Request"
//	@Failure		401	{string}	string					"Unauthorized"
//	@Failure		500	{object}	render.ErrorResponse	"Internal Server Error"
//	@Router			/api/v1/user/collections/{id}/family-shares/{familyId} [delete]
func UnshareCollectionFromFamily(w http.ResponseWriter, r *http.Request) {
	ownerID, ok := GetUserIDFromContext(r)
	if !ok {
		w.WriteHeader(http.StatusUnauthorized)
		return
	}
	collectionID, familyID, ok := parseEntityAndFamily(w, r)
	if !ok {
		return
	}
	err := recipes.R().UnshareCollectionFromFamily(ownerID, collectionID, familyID)
	renderFamilyShareMutation(w, r, err, "Unshare collection from family")
}

// --- Meal plans -----------------------------------------------------------------

// ListMealPlanFamilyShares godoc
//
//	@ID				ListMealPlanFamilyShares
//	@Summary		List a meal plan's family shares
//	@Description	Returns the ids of the family groups this meal plan is shared with (owner-scoped).
//	@Tags			Meal Plans
//	@Produce		json
//	@Security		Bearer
//	@Param			id	path		string	true	"meal plan id"	format(uuid)
//	@Success		200	{array}		string					"family group ids"
//	@Failure		401	{string}	string					"Unauthorized"
//	@Failure		500	{object}	render.ErrorResponse	"Internal Server Error"
//	@Router			/api/v1/user/meal-plans/{id}/family-shares [get]
func ListMealPlanFamilyShares(w http.ResponseWriter, r *http.Request) {
	ownerID, ok := GetUserIDFromContext(r)
	if !ok {
		w.WriteHeader(http.StatusUnauthorized)
		return
	}
	planID, ok := ParseParamUUID(w, r, "id")
	if !ok {
		return
	}
	ids, err := planning.R().ListMealPlanFamilyShares(ownerID, planID)
	renderFamilyShares(w, r, ids, err, "List meal plan family shares")
}

// SetMealPlanFamilyShares godoc
//
//	@ID				SetMealPlanFamilyShares
//	@Summary		Replace a meal plan's family shares
//	@Description	Replaces the set of family groups this meal plan is shared with. An empty list makes it family-private.
//	@Tags			Meal Plans
//	@Accept			json
//	@Security		Bearer
//	@Param			id		path	string				true	"meal plan id"	format(uuid)
//	@Param			request	body	familySharesRequest	true	"family group ids"
//	@Success		204
//	@Failure		400	{object}	render.ErrorResponse	"Bad Request"
//	@Failure		401	{string}	string					"Unauthorized"
//	@Failure		404	{string}	string					"Not Found"
//	@Failure		500	{object}	render.ErrorResponse	"Internal Server Error"
//	@Router			/api/v1/user/meal-plans/{id}/family-shares [put]
func SetMealPlanFamilyShares(w http.ResponseWriter, r *http.Request) {
	ownerID, ok := GetUserIDFromContext(r)
	if !ok {
		w.WriteHeader(http.StatusUnauthorized)
		return
	}
	planID, ok := ParseParamUUID(w, r, "id")
	if !ok {
		return
	}
	ids, ok := decodeFamilySharesRequest(w, r, ownerID, planID, planning.R().ListMealPlanFamilyShares)
	if !ok {
		return
	}
	err := planning.R().SetMealPlanFamilyShares(ownerID, planID, ids)
	renderFamilyShareMutation(w, r, err, "Set meal plan family shares")
}

// ShareMealPlanWithFamily godoc
//
//	@ID				ShareMealPlanWithFamily
//	@Summary		Share a meal plan with one family group
//	@Description	Grants a single family group access to the meal plan. Idempotent.
//	@Tags			Meal Plans
//	@Security		Bearer
//	@Param			id			path	string	true	"meal plan id"		format(uuid)
//	@Param			familyId	path	string	true	"family group id"	format(uuid)
//	@Success		204
//	@Failure		400	{object}	render.ErrorResponse	"Bad Request"
//	@Failure		401	{string}	string					"Unauthorized"
//	@Failure		404	{string}	string					"Not Found"
//	@Failure		500	{object}	render.ErrorResponse	"Internal Server Error"
//	@Router			/api/v1/user/meal-plans/{id}/family-shares/{familyId} [put]
func ShareMealPlanWithFamily(w http.ResponseWriter, r *http.Request) {
	ownerID, ok := GetUserIDFromContext(r)
	if !ok {
		w.WriteHeader(http.StatusUnauthorized)
		return
	}
	planID, familyID, ok := parseEntityAndOwnFamily(w, r, ownerID)
	if !ok {
		return
	}
	_, err := planning.R().ShareMealPlanWithFamily(ownerID, planID, familyID)
	renderFamilyShareMutation(w, r, err, "Share meal plan with family")
}

// UnshareMealPlanFromFamily godoc
//
//	@ID				UnshareMealPlanFromFamily
//	@Summary		Revoke a meal plan's family share
//	@Description	Revokes a single family group's access to the meal plan. No-op when absent.
//	@Tags			Meal Plans
//	@Security		Bearer
//	@Param			id			path	string	true	"meal plan id"		format(uuid)
//	@Param			familyId	path	string	true	"family group id"	format(uuid)
//	@Success		204
//	@Failure		400	{object}	render.ErrorResponse	"Bad Request"
//	@Failure		401	{string}	string					"Unauthorized"
//	@Failure		500	{object}	render.ErrorResponse	"Internal Server Error"
//	@Router			/api/v1/user/meal-plans/{id}/family-shares/{familyId} [delete]
func UnshareMealPlanFromFamily(w http.ResponseWriter, r *http.Request) {
	ownerID, ok := GetUserIDFromContext(r)
	if !ok {
		w.WriteHeader(http.StatusUnauthorized)
		return
	}
	planID, familyID, ok := parseEntityAndFamily(w, r)
	if !ok {
		return
	}
	err := planning.R().UnshareMealPlanFromFamily(ownerID, planID, familyID)
	renderFamilyShareMutation(w, r, err, "Unshare meal plan from family")
}

// --- Shopping lists -------------------------------------------------------------

// ListShoppingListFamilyShares godoc
//
//	@ID				ListShoppingListFamilyShares
//	@Summary		List a shopping list's family shares
//	@Description	Returns the ids of the family groups this shopping list is shared with (owner-scoped).
//	@Tags			Shopping Lists
//	@Produce		json
//	@Security		Bearer
//	@Param			id	path		string	true	"shopping list id"	format(uuid)
//	@Success		200	{array}		string					"family group ids"
//	@Failure		401	{string}	string					"Unauthorized"
//	@Failure		500	{object}	render.ErrorResponse	"Internal Server Error"
//	@Router			/api/v1/user/shopping-lists/{id}/family-shares [get]
func ListShoppingListFamilyShares(w http.ResponseWriter, r *http.Request) {
	ownerID, ok := GetUserIDFromContext(r)
	if !ok {
		w.WriteHeader(http.StatusUnauthorized)
		return
	}
	listID, ok := ParseParamUUID(w, r, "id")
	if !ok {
		return
	}
	ids, err := planning.R().ListShoppingListFamilyShares(ownerID, listID)
	renderFamilyShares(w, r, ids, err, "List shopping list family shares")
}

// SetShoppingListFamilyShares godoc
//
//	@ID				SetShoppingListFamilyShares
//	@Summary		Replace a shopping list's family shares
//	@Description	Replaces the set of family groups this shopping list is shared with. An empty list makes it family-private.
//	@Tags			Shopping Lists
//	@Accept			json
//	@Security		Bearer
//	@Param			id		path	string				true	"shopping list id"	format(uuid)
//	@Param			request	body	familySharesRequest	true	"family group ids"
//	@Success		204
//	@Failure		400	{object}	render.ErrorResponse	"Bad Request"
//	@Failure		401	{string}	string					"Unauthorized"
//	@Failure		404	{string}	string					"Not Found"
//	@Failure		500	{object}	render.ErrorResponse	"Internal Server Error"
//	@Router			/api/v1/user/shopping-lists/{id}/family-shares [put]
func SetShoppingListFamilyShares(w http.ResponseWriter, r *http.Request) {
	ownerID, ok := GetUserIDFromContext(r)
	if !ok {
		w.WriteHeader(http.StatusUnauthorized)
		return
	}
	listID, ok := ParseParamUUID(w, r, "id")
	if !ok {
		return
	}
	ids, ok := decodeFamilySharesRequest(w, r, ownerID, listID, planning.R().ListShoppingListFamilyShares)
	if !ok {
		return
	}
	err := planning.R().SetShoppingListFamilyShares(ownerID, listID, ids)
	renderFamilyShareMutation(w, r, err, "Set shopping list family shares")
}

// ShareShoppingListWithFamily godoc
//
//	@ID				ShareShoppingListWithFamily
//	@Summary		Share a shopping list with one family group
//	@Description	Grants a single family group access to the shopping list. Idempotent.
//	@Tags			Shopping Lists
//	@Security		Bearer
//	@Param			id			path	string	true	"shopping list id"	format(uuid)
//	@Param			familyId	path	string	true	"family group id"	format(uuid)
//	@Success		204
//	@Failure		400	{object}	render.ErrorResponse	"Bad Request"
//	@Failure		401	{string}	string					"Unauthorized"
//	@Failure		404	{string}	string					"Not Found"
//	@Failure		500	{object}	render.ErrorResponse	"Internal Server Error"
//	@Router			/api/v1/user/shopping-lists/{id}/family-shares/{familyId} [put]
func ShareShoppingListWithFamily(w http.ResponseWriter, r *http.Request) {
	ownerID, ok := GetUserIDFromContext(r)
	if !ok {
		w.WriteHeader(http.StatusUnauthorized)
		return
	}
	listID, familyID, ok := parseEntityAndOwnFamily(w, r, ownerID)
	if !ok {
		return
	}
	_, err := planning.R().ShareShoppingListWithFamily(ownerID, listID, familyID)
	renderFamilyShareMutation(w, r, err, "Share shopping list with family")
}

// UnshareShoppingListFromFamily godoc
//
//	@ID				UnshareShoppingListFromFamily
//	@Summary		Revoke a shopping list's family share
//	@Description	Revokes a single family group's access to the shopping list. No-op when absent.
//	@Tags			Shopping Lists
//	@Security		Bearer
//	@Param			id			path	string	true	"shopping list id"	format(uuid)
//	@Param			familyId	path	string	true	"family group id"	format(uuid)
//	@Success		204
//	@Failure		400	{object}	render.ErrorResponse	"Bad Request"
//	@Failure		401	{string}	string					"Unauthorized"
//	@Failure		500	{object}	render.ErrorResponse	"Internal Server Error"
//	@Router			/api/v1/user/shopping-lists/{id}/family-shares/{familyId} [delete]
func UnshareShoppingListFromFamily(w http.ResponseWriter, r *http.Request) {
	ownerID, ok := GetUserIDFromContext(r)
	if !ok {
		w.WriteHeader(http.StatusUnauthorized)
		return
	}
	listID, familyID, ok := parseEntityAndFamily(w, r)
	if !ok {
		return
	}
	err := planning.R().UnshareShoppingListFromFamily(ownerID, listID, familyID)
	renderFamilyShareMutation(w, r, err, "Unshare shopping list from family")
}

// --- Wishes ---------------------------------------------------------------------
//
// A wish is mutable by anyone who can see it, so these two routes are viewer-scoped
// rather than owner-scoped, and the repository filters the grants against the wish
// AUTHOR's memberships. There is no per-group PUT/DELETE: a wish is a small object,
// the replace route is enough.

// ListWishFamilyShares godoc
//
//	@ID				ListWishFamilyShares
//	@Summary		List a wish's family shares
//	@Description	Returns the ids of the family groups this wish is shared with. An empty list means the wish is private to its author.
//	@Tags			Wishes
//	@Produce		json
//	@Security		Bearer
//	@Param			id	path		string	true	"wish id"	format(uuid)
//	@Success		200	{array}		string					"family group ids"
//	@Failure		401	{string}	string					"Unauthorized"
//	@Failure		404	{string}	string					"Not Found"
//	@Failure		500	{object}	render.ErrorResponse	"Internal Server Error"
//	@Router			/api/v1/user/wishes/{id}/family-shares [get]
func ListWishFamilyShares(w http.ResponseWriter, r *http.Request) {
	viewerID, ok := GetUserIDFromContext(r)
	if !ok {
		w.WriteHeader(http.StatusUnauthorized)
		return
	}
	wishID, ok := ParseParamUUID(w, r, "id")
	if !ok {
		return
	}
	ids, err := wishes.R().ListWishFamilyShares(viewerID, wishID)
	renderFamilyShares(w, r, ids, err, "List wish family shares")
}

// SetWishFamilyShares godoc
//
//	@ID				SetWishFamilyShares
//	@Summary		Replace a wish's family shares
//	@Description	Replaces the set of family groups this wish is shared with. An empty list makes it private to its author. Groups the author does not belong to are ignored.
//	@Tags			Wishes
//	@Accept			json
//	@Security		Bearer
//	@Param			id		path	string				true	"wish id"	format(uuid)
//	@Param			request	body	familySharesRequest	true	"family group ids"
//	@Success		204
//	@Failure		400	{object}	render.ErrorResponse	"Bad Request"
//	@Failure		401	{string}	string					"Unauthorized"
//	@Failure		404	{string}	string					"Not Found"
//	@Failure		500	{object}	render.ErrorResponse	"Internal Server Error"
//	@Router			/api/v1/user/wishes/{id}/family-shares [put]
func SetWishFamilyShares(w http.ResponseWriter, r *http.Request) {
	viewerID, ok := GetUserIDFromContext(r)
	if !ok {
		w.WriteHeader(http.StatusUnauthorized)
		return
	}
	wishID, ok := ParseParamUUID(w, r, "id")
	if !ok {
		return
	}
	var body familySharesRequest
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		render.BadRequest(w, r, errors.New("invalid body"))
		return
	}
	// No membership check here: the grants are filtered against the wish's author, who
	// may not be the caller.
	err := wishes.R().SetWishFamilyShares(viewerID, wishID, body.FamilyIDs)
	renderFamilyShareMutation(w, r, err, "Set wish family shares")
}
