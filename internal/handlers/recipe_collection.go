package handlers

import (
	"encoding/json"
	"errors"
	"net/http"

	"github.com/Zapharaos/flav-backend/internal/handlers/render"
	"github.com/Zapharaos/flav-backend/internal/notifications"
	"github.com/Zapharaos/flav-backend/internal/recipes"
	"go.uber.org/zap"
)

// sharedCollectionResponse is a collection shared with a recipient, carrying the
// viewer's effective permission and a filtered/paginated page of its recipes.
type sharedCollectionResponse struct {
	recipes.SharedCollection
	Recipes []recipes.RecipeWithRelations `json:"recipes"`
	Total   int64                         `json:"total"`
	Limit   uint64                        `json:"limit"`
	Offset  uint64                        `json:"offset"`
}

// decodeCollectionInput decodes and validates a collection payload, writing the
// HTTP error and returning ok=false on any problem.
func decodeCollectionInput(w http.ResponseWriter, r *http.Request) (recipes.CollectionInput, bool) {
	var input recipes.CollectionInput
	if err := json.NewDecoder(r.Body).Decode(&input); err != nil {
		zap.L().Warn("CollectionInput json decode", zap.Error(err))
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

// CreateCollection godoc
//
//	@ID				CreateCollection
//	@Summary		Create a named collection
//	@Description	Creates a named collection (folder) for the authenticated user. Collection names are unique per user (case-insensitive).
//	@Tags			Recipe Collections
//	@Accept			json
//	@Produce		json
//	@Security		Bearer
//	@Param			request	body		recipes.CollectionInput	true	"collection payload"
//	@Success		200		{object}	recipes.Collection		"created collection"
//	@Failure		400		{object}	render.ErrorResponse	"Bad Request / recipe-collection-name-required / recipe-collection-name-conflict"
//	@Failure		401		{string}	string					"Unauthorized"
//	@Failure		500		{object}	render.ErrorResponse	"Internal Server Error"
//	@Router			/api/v1/user/collections [post]
func CreateCollection(w http.ResponseWriter, r *http.Request) {
	userID, ok := GetUserIDFromContext(r)
	if !ok {
		w.WriteHeader(http.StatusUnauthorized)
		return
	}
	input, ok := decodeCollectionInput(w, r)
	if !ok {
		return
	}

	id, err := recipes.R().CreateCollection(userID, input)
	if err != nil {
		if errors.Is(err, recipes.ErrCollectionNameConflict) {
			render.BadRequest(w, r, err)
			return
		}
		render.Error(w, r, err, "Create collection")
		return
	}

	created, found, err := recipes.R().GetCollection(userID, id)
	if err != nil || !found {
		zap.L().Error("Cannot load collection after creation", zap.String("uuid", id.String()), zap.Error(err))
		render.Error(w, r, nil, "")
		return
	}
	render.JSON(w, r, created)
}

// ListCollections godoc
//
//	@ID				ListCollections
//	@Summary		List your collections
//	@Description	Lists the authenticated user's named collections, each with its recipe count.
//	@Tags			Recipe Collections
//	@Produce		json
//	@Security		Bearer
//	@Success		200	{array}		recipes.Collection		"collections"
//	@Failure		401	{string}	string					"Unauthorized"
//	@Failure		500	{object}	render.ErrorResponse	"Internal Server Error"
//	@Router			/api/v1/user/collections [get]
func ListCollections(w http.ResponseWriter, r *http.Request) {
	userID, ok := GetUserIDFromContext(r)
	if !ok {
		w.WriteHeader(http.StatusUnauthorized)
		return
	}

	list, err := recipes.R().ListCollections(userID)
	if err != nil {
		render.Error(w, r, err, "List collections")
		return
	}
	render.JSON(w, r, list)
}

// GetCollection godoc
//
//	@ID				GetCollection
//	@Summary		Get a collection
//	@Description	Gets one of the authenticated user's collections by id (metadata + recipe count). Use the recipes sub-resource for its recipes.
//	@Tags			Recipe Collections
//	@Produce		json
//	@Security		Bearer
//	@Param			id	path		string	true	"collection id"	format(uuid)
//	@Success		200	{object}	recipes.Collection		"collection"
//	@Failure		401	{string}	string					"Unauthorized"
//	@Failure		404	{string}	string					"Not Found"
//	@Failure		500	{object}	render.ErrorResponse	"Internal Server Error"
//	@Router			/api/v1/user/collections/{id} [get]
func GetCollection(w http.ResponseWriter, r *http.Request) {
	userID, ok := GetUserIDFromContext(r)
	if !ok {
		w.WriteHeader(http.StatusUnauthorized)
		return
	}
	id, ok := ParseParamUUID(w, r, "id")
	if !ok {
		return
	}

	col, found, err := recipes.R().GetCollection(userID, id)
	if err != nil {
		render.Error(w, r, err, "Get collection")
		return
	}
	if !found {
		w.WriteHeader(http.StatusNotFound)
		return
	}
	render.JSON(w, r, col)
}

// UpdateCollection godoc
//
//	@ID				UpdateCollection
//	@Summary		Rename / update a collection
//	@Description	Updates the name and description of one of the authenticated user's collections.
//	@Tags			Recipe Collections
//	@Accept			json
//	@Produce		json
//	@Security		Bearer
//	@Param			id		path		string					true	"collection id"	format(uuid)
//	@Param			request	body		recipes.CollectionInput	true	"collection payload"
//	@Success		200		{object}	recipes.Collection		"updated collection"
//	@Failure		400		{object}	render.ErrorResponse	"Bad Request / recipe-collection-name-required / recipe-collection-name-conflict"
//	@Failure		401		{string}	string					"Unauthorized"
//	@Failure		404		{string}	string					"Not Found"
//	@Failure		500		{object}	render.ErrorResponse	"Internal Server Error"
//	@Router			/api/v1/user/collections/{id} [put]
func UpdateCollection(w http.ResponseWriter, r *http.Request) {
	userID, ok := GetUserIDFromContext(r)
	if !ok {
		w.WriteHeader(http.StatusUnauthorized)
		return
	}
	id, ok := ParseParamUUID(w, r, "id")
	if !ok {
		return
	}
	input, ok := decodeCollectionInput(w, r)
	if !ok {
		return
	}

	if err := recipes.R().UpdateCollection(userID, id, input); err != nil {
		switch {
		case errors.Is(err, recipes.ErrCollectionNotFound):
			w.WriteHeader(http.StatusNotFound)
		case errors.Is(err, recipes.ErrCollectionNameConflict):
			render.BadRequest(w, r, err)
		default:
			render.Error(w, r, err, "Update collection")
		}
		return
	}

	updated, found, err := recipes.R().GetCollection(userID, id)
	if err != nil || !found {
		render.Error(w, r, nil, "")
		return
	}
	render.JSON(w, r, updated)
}

// DeleteCollection godoc
//
//	@ID				DeleteCollection
//	@Summary		Delete a collection
//	@Description	Deletes one of the authenticated user's collections. The recipes themselves are not deleted; memberships and shares of this collection are removed.
//	@Tags			Recipe Collections
//	@Security		Bearer
//	@Param			id	path	string	true	"collection id"	format(uuid)
//	@Success		204
//	@Failure		401	{string}	string					"Unauthorized"
//	@Failure		404	{string}	string					"Not Found"
//	@Failure		500	{object}	render.ErrorResponse	"Internal Server Error"
//	@Router			/api/v1/user/collections/{id} [delete]
func DeleteCollection(w http.ResponseWriter, r *http.Request) {
	userID, ok := GetUserIDFromContext(r)
	if !ok {
		w.WriteHeader(http.StatusUnauthorized)
		return
	}
	id, ok := ParseParamUUID(w, r, "id")
	if !ok {
		return
	}

	if err := recipes.R().DeleteCollection(userID, id); err != nil {
		if errors.Is(err, recipes.ErrCollectionNotFound) {
			w.WriteHeader(http.StatusNotFound)
			return
		}
		render.Error(w, r, err, "Delete collection")
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// ListCollectionRecipes godoc
//
//	@ID				ListCollectionRecipes
//	@Summary		List a collection's recipes
//	@Description	Lists the recipes belonging to one of the authenticated user's collections, with all their relations. Supports the same filters, sorting and pagination as GET /recipes.
//	@Tags			Recipe Collections
//	@Produce		json
//	@Security		Bearer
//	@Param			id				path		string	true	"collection id"	format(uuid)
//	@Param			status			query		string	false	"comma-separated statuses (draft, published, archived)"
//	@Param			difficulty		query		string	false	"comma-separated difficulties (easy, medium, hard)"
//	@Param			priceLevel		query		string	false	"comma-separated price levels (low, medium, high)"
//	@Param			course			query		string	false	"comma-separated courses"
//	@Param			diet			query		string	false	"comma-separated diets; a recipe must match ALL"
//	@Param			nutriScore		query		string	false	"comma-separated nutri-scores (A-E)"
//	@Param			greenScore		query		string	false	"comma-separated green-scores (A-E)"
//	@Param			categoryIds		query		string	false	"comma-separated category reference ids"
//	@Param			tagIds			query		string	false	"comma-separated tag reference ids"
//	@Param			utensilIds		query		string	false	"comma-separated utensil ids"
//	@Param			cuisineId		query		string	false	"cuisine reference id"
//	@Param			maxPrepTime		query		integer	false	"maximum prep time in minutes"
//	@Param			maxTotalTime	query		integer	false	"maximum total time in minutes"
//	@Param			q				query		string	false	"free-text search (title, description, note)"
//	@Param			sortBy			query		string	false	"sort field: createdAt, title, prepTimeMinutes, cookTimeMinutes, difficulty, status, course"
//	@Param			sortDir			query		string	false	"asc or desc"
//	@Param			limit			query		integer	false	"page size (default 25, max 200)"
//	@Param			offset			query		integer	false	"page offset"
//	@Success		200	{object}	recipes.ListResult		"page of recipes"
//	@Failure		400	{object}	render.ErrorResponse	"Bad Request"
//	@Failure		401	{string}	string					"Unauthorized"
//	@Failure		404	{string}	string					"Not Found"
//	@Failure		500	{object}	render.ErrorResponse	"Internal Server Error"
//	@Router			/api/v1/user/collections/{id}/recipes [get]
func ListCollectionRecipes(w http.ResponseWriter, r *http.Request) {
	userID, ok := GetUserIDFromContext(r)
	if !ok {
		w.WriteHeader(http.StatusUnauthorized)
		return
	}
	id, ok := ParseParamUUID(w, r, "id")
	if !ok {
		return
	}
	filter, err := parseRecipeFilter(r)
	if err != nil {
		render.BadRequest(w, r, err)
		return
	}

	items, total, err := recipes.R().ListCollectionRecipes(userID, id, filter)
	if err != nil {
		if errors.Is(err, recipes.ErrCollectionNotFound) {
			w.WriteHeader(http.StatusNotFound)
			return
		}
		render.Error(w, r, err, "List collection recipes")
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

// AddRecipeToCollection godoc
//
//	@ID				AddRecipeToCollection
//	@Summary		Add a recipe to a collection
//	@Description	Adds one of the authenticated user's recipes to one of their collections (idempotent).
//	@Tags			Recipe Collections
//	@Security		Bearer
//	@Param			id			path	string	true	"collection id"	format(uuid)
//	@Param			recipeId	path	string	true	"recipe id"		format(uuid)
//	@Success		204
//	@Failure		401	{string}	string					"Unauthorized"
//	@Failure		404	{string}	string					"Not Found / recipe-collection-not-found / recipe-not-found"
//	@Failure		500	{object}	render.ErrorResponse	"Internal Server Error"
//	@Router			/api/v1/user/collections/{id}/recipes/{recipeId} [put]
func AddRecipeToCollection(w http.ResponseWriter, r *http.Request) {
	userID, ok := GetUserIDFromContext(r)
	if !ok {
		w.WriteHeader(http.StatusUnauthorized)
		return
	}
	collectionID, ok := ParseParamUUID(w, r, "id")
	if !ok {
		return
	}
	recipeID, ok := ParseParamUUID(w, r, "recipeId")
	if !ok {
		return
	}

	if err := recipes.R().AddRecipeToCollection(userID, collectionID, recipeID); err != nil {
		if errors.Is(err, recipes.ErrCollectionNotFound) || errors.Is(err, recipes.ErrNotFound) {
			w.WriteHeader(http.StatusNotFound)
			return
		}
		render.Error(w, r, err, "Add recipe to collection")
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// RemoveRecipeFromCollection godoc
//
//	@ID				RemoveRecipeFromCollection
//	@Summary		Remove a recipe from a collection
//	@Description	Removes a recipe from one of the authenticated user's collections. No-op if the recipe was not in it.
//	@Tags			Recipe Collections
//	@Security		Bearer
//	@Param			id			path	string	true	"collection id"	format(uuid)
//	@Param			recipeId	path	string	true	"recipe id"		format(uuid)
//	@Success		204
//	@Failure		401	{string}	string					"Unauthorized"
//	@Failure		404	{string}	string					"Not Found / recipe-collection-not-found"
//	@Failure		500	{object}	render.ErrorResponse	"Internal Server Error"
//	@Router			/api/v1/user/collections/{id}/recipes/{recipeId} [delete]
func RemoveRecipeFromCollection(w http.ResponseWriter, r *http.Request) {
	userID, ok := GetUserIDFromContext(r)
	if !ok {
		w.WriteHeader(http.StatusUnauthorized)
		return
	}
	collectionID, ok := ParseParamUUID(w, r, "id")
	if !ok {
		return
	}
	recipeID, ok := ParseParamUUID(w, r, "recipeId")
	if !ok {
		return
	}

	if err := recipes.R().RemoveRecipeFromCollection(userID, collectionID, recipeID); err != nil {
		if errors.Is(err, recipes.ErrCollectionNotFound) {
			w.WriteHeader(http.StatusNotFound)
			return
		}
		render.Error(w, r, err, "Remove recipe from collection")
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// ShareCollection godoc
//
//	@ID				ShareCollection
//	@Summary		Share a collection with a user
//	@Description	Grants another user (addressed by email) read or edit access to every recipe currently in one of the authenticated user's collections. Re-sharing updates the permission level.
//	@Tags			Recipe Collections
//	@Accept			json
//	@Security		Bearer
//	@Param			id		path	string			true	"collection id"	format(uuid)
//	@Param			request	body	shareRequest	true	"target email + permission (read|edit)"
//	@Success		204
//	@Failure		400	{object}	render.ErrorResponse	"Bad Request / recipe-share-self / recipe-share-user-not-found / recipe-share-permission-invalid"
//	@Failure		401	{string}	string					"Unauthorized"
//	@Failure		404	{string}	string					"Not Found / recipe-collection-not-found"
//	@Failure		500	{object}	render.ErrorResponse	"Internal Server Error"
//	@Router			/api/v1/user/collections/{id}/shares [post]
func ShareCollection(w http.ResponseWriter, r *http.Request) {
	ownerID, ok := GetUserIDFromContext(r)
	if !ok {
		w.WriteHeader(http.StatusUnauthorized)
		return
	}
	collectionID, ok := ParseParamUUID(w, r, "id")
	if !ok {
		return
	}
	targetID, permission, includeNote, ok := resolveShareTarget(w, r, ownerID)
	if !ok {
		return
	}

	created, err := recipes.R().ShareCollection(ownerID, collectionID, targetID, permission, includeNote)
	if err != nil {
		if errors.Is(err, recipes.ErrCollectionNotFound) {
			w.WriteHeader(http.StatusNotFound)
			return
		}
		render.Error(w, r, err, "Share collection")
		return
	}
	if created {
		cid := collectionID
		emitShareNotification(ownerID, targetID, notifications.TypeCollectionShared, shareRefs{CollectionID: &cid}, permission)
	}
	w.WriteHeader(http.StatusNoContent)
}

// ListCollectionShares godoc
//
//	@ID				ListCollectionShares
//	@Summary		List a collection's shares
//	@Description	Lists the users one of the authenticated user's collections is shared with.
//	@Tags			Recipe Collections
//	@Produce		json
//	@Security		Bearer
//	@Param			id	path		string	true	"collection id"	format(uuid)
//	@Success		200	{array}		recipes.CollectionShare	"shares"
//	@Failure		401	{string}	string					"Unauthorized"
//	@Failure		500	{object}	render.ErrorResponse	"Internal Server Error"
//	@Router			/api/v1/user/collections/{id}/shares [get]
func ListCollectionShares(w http.ResponseWriter, r *http.Request) {
	ownerID, ok := GetUserIDFromContext(r)
	if !ok {
		w.WriteHeader(http.StatusUnauthorized)
		return
	}
	collectionID, ok := ParseParamUUID(w, r, "id")
	if !ok {
		return
	}

	shares, err := recipes.R().ListCollectionShares(ownerID, collectionID)
	if err != nil {
		render.Error(w, r, err, "List collection shares")
		return
	}
	render.JSON(w, r, shares)
}

// UnshareCollection godoc
//
//	@ID				UnshareCollection
//	@Summary		Revoke a collection share
//	@Description	Revokes a user's access to one of the authenticated user's collections.
//	@Tags			Recipe Collections
//	@Security		Bearer
//	@Param			id		path	string	true	"collection id"							format(uuid)
//	@Param			userId	path	string	true	"user id the collection was shared with"	format(uuid)
//	@Success		204
//	@Failure		401	{string}	string					"Unauthorized"
//	@Failure		500	{object}	render.ErrorResponse	"Internal Server Error"
//	@Router			/api/v1/user/collections/{id}/shares/{userId} [delete]
func UnshareCollection(w http.ResponseWriter, r *http.Request) {
	ownerID, ok := GetUserIDFromContext(r)
	if !ok {
		w.WriteHeader(http.StatusUnauthorized)
		return
	}
	collectionID, ok := ParseParamUUID(w, r, "id")
	if !ok {
		return
	}
	targetID, ok := ParseParamUUID(w, r, "userId")
	if !ok {
		return
	}

	if err := recipes.R().UnshareCollection(ownerID, collectionID, targetID); err != nil {
		render.Error(w, r, err, "Unshare collection")
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// ListSharedCollections godoc
//
//	@ID				ListSharedCollections
//	@Summary		List collections shared with you
//	@Description	Lists every named collection other users have shared with the authenticated user, annotated with the owner, your effective permission and the recipe count.
//	@Tags			Recipe Collections
//	@Produce		json
//	@Security		Bearer
//	@Success		200	{array}		recipes.SharedCollection	"shared collections"
//	@Failure		401	{string}	string					"Unauthorized"
//	@Failure		500	{object}	render.ErrorResponse	"Internal Server Error"
//	@Router			/api/v1/user/shared/collections [get]
func ListSharedCollections(w http.ResponseWriter, r *http.Request) {
	viewerID, ok := GetUserIDFromContext(r)
	if !ok {
		w.WriteHeader(http.StatusUnauthorized)
		return
	}

	list, err := recipes.R().ListSharedCollections(viewerID)
	if err != nil {
		render.Error(w, r, err, "List shared collections")
		return
	}
	render.JSON(w, r, list)
}

// GetSharedCollection godoc
//
//	@ID				GetSharedCollection
//	@Summary		Get a collection shared with you
//	@Description	Returns a collection shared with the authenticated user, a filtered/paginated page of its recipes and your effective permission. Supports the same filters, sorting and pagination as GET /recipes.
//	@Tags			Recipe Collections
//	@Produce		json
//	@Security		Bearer
//	@Param			id				path		string	true	"collection id"	format(uuid)
//	@Param			status			query		string	false	"comma-separated statuses (draft, published, archived)"
//	@Param			difficulty		query		string	false	"comma-separated difficulties (easy, medium, hard)"
//	@Param			priceLevel		query		string	false	"comma-separated price levels (low, medium, high)"
//	@Param			course			query		string	false	"comma-separated courses"
//	@Param			diet			query		string	false	"comma-separated diets; a recipe must match ALL"
//	@Param			nutriScore		query		string	false	"comma-separated nutri-scores (A-E)"
//	@Param			greenScore		query		string	false	"comma-separated green-scores (A-E)"
//	@Param			categoryIds		query		string	false	"comma-separated category reference ids"
//	@Param			tagIds			query		string	false	"comma-separated tag reference ids"
//	@Param			utensilIds		query		string	false	"comma-separated utensil ids"
//	@Param			cuisineId		query		string	false	"cuisine reference id"
//	@Param			maxPrepTime		query		integer	false	"maximum prep time in minutes"
//	@Param			maxTotalTime	query		integer	false	"maximum total time in minutes"
//	@Param			q				query		string	false	"free-text search (title, description, note)"
//	@Param			sortBy			query		string	false	"sort field: createdAt, title, prepTimeMinutes, cookTimeMinutes, difficulty, status, course"
//	@Param			sortDir			query		string	false	"asc or desc"
//	@Param			limit			query		integer	false	"page size (default 25, max 200)"
//	@Param			offset			query		integer	false	"page offset"
//	@Success		200	{object}	sharedCollectionResponse	"shared collection"
//	@Failure		400	{object}	render.ErrorResponse	"Bad Request"
//	@Failure		401	{string}	string					"Unauthorized"
//	@Failure		404	{string}	string					"Not Found"
//	@Failure		500	{object}	render.ErrorResponse	"Internal Server Error"
//	@Router			/api/v1/user/shared/collections/{id} [get]
func GetSharedCollection(w http.ResponseWriter, r *http.Request) {
	viewerID, ok := GetUserIDFromContext(r)
	if !ok {
		w.WriteHeader(http.StatusUnauthorized)
		return
	}
	id, ok := ParseParamUUID(w, r, "id")
	if !ok {
		return
	}
	filter, err := parseRecipeFilter(r)
	if err != nil {
		render.BadRequest(w, r, err)
		return
	}

	col, recipeList, total, found, err := recipes.R().GetSharedCollection(viewerID, id, filter)
	if err != nil {
		render.Error(w, r, err, "Get shared collection")
		return
	}
	if !found {
		w.WriteHeader(http.StatusNotFound)
		return
	}
	filter.Normalize()
	render.JSON(w, r, sharedCollectionResponse{
		SharedCollection: col,
		Recipes:          recipeList,
		Total:            total,
		Limit:            filter.Limit,
		Offset:           filter.Offset,
	})
}
