package handlers

import (
	"encoding/json"
	"errors"
	"net/http"
	"strings"

	"github.com/Zapharaos/flav-backend/internal/auth/users"
	"github.com/Zapharaos/flav-backend/internal/handlers/render"
	"github.com/Zapharaos/flav-backend/internal/imagesvc"
	"github.com/Zapharaos/flav-backend/internal/notifications"
	"github.com/Zapharaos/flav-backend/internal/recipes"
	"github.com/google/uuid"
	"go.uber.org/zap"
)

// shareRequest is the body for sharing a recipe, notebook or collection with a user.
type shareRequest struct {
	Email      string `json:"email"`
	Permission string `json:"permission"`
	// IncludeNote opts into exposing the recipe's private note to the recipient.
	// Defaults to false: the note stays private unless explicitly shared.
	IncludeNote bool `json:"includeNote"`
}

// sharedRecipeResponse is a shared recipe returned to a recipient, carrying the
// viewer's effective permission alongside the recipe.
type sharedRecipeResponse struct {
	recipes.RecipeWithRelations
	Permission string `json:"permission"`
}

// resolveShareTarget decodes a shareRequest, validates the permission, resolves the
// target user by email and rejects self-shares. It also returns the includeNote
// preference. On any problem it writes the HTTP error and returns ok=false.
func resolveShareTarget(w http.ResponseWriter, r *http.Request, ownerID uuid.UUID) (targetID uuid.UUID, permission string, includeNote bool, ok bool) {
	var body shareRequest
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		render.BadRequest(w, r, nil)
		return targetID, "", false, false
	}

	email := strings.TrimSpace(body.Email)
	if email == "" {
		render.BadRequest(w, r, recipes.ErrShareEmailRequired)
		return targetID, "", false, false
	}

	permission = body.Permission
	if permission == "" {
		permission = recipes.SharePermRead
	}
	if !recipes.IsValidSharePermission(permission) {
		render.BadRequest(w, r, recipes.ErrSharePermissionInvalid)
		return targetID, "", false, false
	}

	target, found, err := users.R().GetByEmail(email)
	if err != nil {
		render.Error(w, r, err, "resolve share target")
		return targetID, "", false, false
	}
	if !found {
		render.BadRequest(w, r, recipes.ErrShareUserNotFound)
		return targetID, "", false, false
	}
	if target.ID == ownerID {
		render.BadRequest(w, r, recipes.ErrShareSelf)
		return targetID, "", false, false
	}

	return target.ID, permission, body.IncludeNote, true
}

// ShareRecipe godoc
//
//	@ID				ShareRecipe
//	@Summary		Share a recipe with a user
//	@Description	Grants another user (addressed by email) read or edit access to one of the authenticated user's recipes. Re-sharing updates the permission level.
//	@Tags			Recipe Sharing
//	@Accept			json
//	@Security		Bearer
//	@Param			id		path	string			true	"recipe id"	format(uuid)
//	@Param			request	body	shareRequest	true	"target email + permission (read|edit)"
//	@Success		204
//	@Failure		400	{object}	render.ErrorResponse	"Bad Request / recipe-share-self / recipe-share-user-not-found / recipe-share-permission-invalid"
//	@Failure		401	{string}	string					"Unauthorized"
//	@Failure		404	{string}	string					"Not Found"
//	@Failure		500	{object}	render.ErrorResponse	"Internal Server Error"
//	@Router			/api/v1/user/recipes/{id}/shares [post]
func ShareRecipe(w http.ResponseWriter, r *http.Request) {
	ownerID, ok := GetUserIDFromContext(r)
	if !ok {
		w.WriteHeader(http.StatusUnauthorized)
		return
	}
	recipeID, ok := ParseParamUUID(w, r, "id")
	if !ok {
		return
	}
	targetID, permission, includeNote, ok := resolveShareTarget(w, r, ownerID)
	if !ok {
		return
	}

	created, err := recipes.R().ShareRecipe(ownerID, recipeID, targetID, permission, includeNote)
	if err != nil {
		if errors.Is(err, recipes.ErrNotFound) {
			w.WriteHeader(http.StatusNotFound)
			return
		}
		render.Error(w, r, err, "Share recipe")
		return
	}
	if created {
		rid := recipeID
		emitShareNotification(ownerID, targetID, notifications.TypeRecipeShared, shareRefs{RecipeID: &rid}, permission)
	}
	w.WriteHeader(http.StatusNoContent)
}

// ListRecipeShares godoc
//
//	@ID				ListRecipeShares
//	@Summary		List a recipe's shares
//	@Description	Lists the users one of the authenticated user's recipes is shared with.
//	@Tags			Recipe Sharing
//	@Produce		json
//	@Security		Bearer
//	@Param			id	path		string	true	"recipe id"	format(uuid)
//	@Success		200	{array}		recipes.RecipeShare	"shares"
//	@Failure		401	{string}	string				"Unauthorized"
//	@Failure		500	{object}	render.ErrorResponse	"Internal Server Error"
//	@Router			/api/v1/user/recipes/{id}/shares [get]
func ListRecipeShares(w http.ResponseWriter, r *http.Request) {
	ownerID, ok := GetUserIDFromContext(r)
	if !ok {
		w.WriteHeader(http.StatusUnauthorized)
		return
	}
	recipeID, ok := ParseParamUUID(w, r, "id")
	if !ok {
		return
	}

	shares, err := recipes.R().ListRecipeShares(ownerID, recipeID)
	if err != nil {
		render.Error(w, r, err, "List recipe shares")
		return
	}
	render.JSON(w, r, shares)
}

// UnshareRecipe godoc
//
//	@ID				UnshareRecipe
//	@Summary		Revoke a recipe share
//	@Description	Revokes a user's access to one of the authenticated user's recipes.
//	@Tags			Recipe Sharing
//	@Security		Bearer
//	@Param			id		path	string	true	"recipe id"	format(uuid)
//	@Param			userId	path	string	true	"user id the recipe was shared with"	format(uuid)
//	@Success		204
//	@Failure		401	{string}	string					"Unauthorized"
//	@Failure		500	{object}	render.ErrorResponse	"Internal Server Error"
//	@Router			/api/v1/user/recipes/{id}/shares/{userId} [delete]
func UnshareRecipe(w http.ResponseWriter, r *http.Request) {
	ownerID, ok := GetUserIDFromContext(r)
	if !ok {
		w.WriteHeader(http.StatusUnauthorized)
		return
	}
	recipeID, ok := ParseParamUUID(w, r, "id")
	if !ok {
		return
	}
	targetID, ok := ParseParamUUID(w, r, "userId")
	if !ok {
		return
	}

	if err := recipes.R().UnshareRecipe(ownerID, recipeID, targetID); err != nil {
		render.Error(w, r, err, "Unshare recipe")
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// ShareNotebook godoc
//
//	@ID				ShareNotebook
//	@Summary		Share your whole recipe notebook with a user
//	@Description	Grants another user (addressed by email) read or edit access to every recipe of the authenticated user, including recipes created later. Re-sharing updates the permission level.
//	@Tags			Recipe Sharing
//	@Accept			json
//	@Security		Bearer
//	@Param			request	body	shareRequest	true	"target email + permission (read|edit)"
//	@Success		204
//	@Failure		400	{object}	render.ErrorResponse	"Bad Request / recipe-share-self / recipe-share-user-not-found / recipe-share-permission-invalid"
//	@Failure		401	{string}	string					"Unauthorized"
//	@Failure		500	{object}	render.ErrorResponse	"Internal Server Error"
//	@Router			/api/v1/user/notebook/shares [post]
func ShareNotebook(w http.ResponseWriter, r *http.Request) {
	ownerID, ok := GetUserIDFromContext(r)
	if !ok {
		w.WriteHeader(http.StatusUnauthorized)
		return
	}
	targetID, permission, includeNote, ok := resolveShareTarget(w, r, ownerID)
	if !ok {
		return
	}

	created, err := recipes.R().ShareNotebook(ownerID, targetID, permission, includeNote)
	if err != nil {
		render.Error(w, r, err, "Share notebook")
		return
	}
	if created {
		emitShareNotification(ownerID, targetID, notifications.TypeNotebookShared, shareRefs{}, permission)
	}
	w.WriteHeader(http.StatusNoContent)
}

// ListNotebookShares godoc
//
//	@ID				ListNotebookShares
//	@Summary		List your notebook shares
//	@Description	Lists the users the authenticated user's whole notebook is shared with.
//	@Tags			Recipe Sharing
//	@Produce		json
//	@Security		Bearer
//	@Success		200	{array}		recipes.NotebookShare	"shares"
//	@Failure		401	{string}	string					"Unauthorized"
//	@Failure		500	{object}	render.ErrorResponse	"Internal Server Error"
//	@Router			/api/v1/user/notebook/shares [get]
func ListNotebookShares(w http.ResponseWriter, r *http.Request) {
	ownerID, ok := GetUserIDFromContext(r)
	if !ok {
		w.WriteHeader(http.StatusUnauthorized)
		return
	}

	shares, err := recipes.R().ListNotebookShares(ownerID)
	if err != nil {
		render.Error(w, r, err, "List notebook shares")
		return
	}
	render.JSON(w, r, shares)
}

// UnshareNotebook godoc
//
//	@ID				UnshareNotebook
//	@Summary		Revoke a notebook share
//	@Description	Revokes a user's access to the authenticated user's whole notebook. Recipe- and collection-level shares are unaffected.
//	@Tags			Recipe Sharing
//	@Security		Bearer
//	@Param			userId	path	string	true	"user id the notebook was shared with"	format(uuid)
//	@Success		204
//	@Failure		401	{string}	string					"Unauthorized"
//	@Failure		500	{object}	render.ErrorResponse	"Internal Server Error"
//	@Router			/api/v1/user/notebook/shares/{userId} [delete]
func UnshareNotebook(w http.ResponseWriter, r *http.Request) {
	ownerID, ok := GetUserIDFromContext(r)
	if !ok {
		w.WriteHeader(http.StatusUnauthorized)
		return
	}
	targetID, ok := ParseParamUUID(w, r, "userId")
	if !ok {
		return
	}

	if err := recipes.R().UnshareNotebook(ownerID, targetID); err != nil {
		render.Error(w, r, err, "Unshare notebook")
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// sharedRecipeListResponse is a filtered/paginated page of recipes shared with the
// authenticated user, plus the total match count.
type sharedRecipeListResponse struct {
	Items  []recipes.SharedRecipe `json:"items"`
	Total  int64                  `json:"total"`
	Limit  uint64                 `json:"limit"`
	Offset uint64                 `json:"offset"`
}

// ListSharedRecipes godoc
//
//	@ID				ListSharedRecipes
//	@Summary		List recipes shared with you
//	@Description	Lists the recipes other users have shared with the authenticated user (individually, via a whole-notebook share or via a named-collection share), annotated with the owner and your effective permission. Supports the same filters, sorting and pagination as GET /recipes.
//	@Tags			Recipe Sharing
//	@Produce		json
//	@Security		Bearer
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
//	@Success		200	{object}	sharedRecipeListResponse	"page of shared recipes"
//	@Failure		400	{object}	render.ErrorResponse	"Bad Request"
//	@Failure		401	{string}	string					"Unauthorized"
//	@Failure		500	{object}	render.ErrorResponse	"Internal Server Error"
//	@Router			/api/v1/user/shared/recipes [get]
func ListSharedRecipes(w http.ResponseWriter, r *http.Request) {
	viewerID, ok := GetUserIDFromContext(r)
	if !ok {
		w.WriteHeader(http.StatusUnauthorized)
		return
	}

	filter, err := parseRecipeFilter(r)
	if err != nil {
		render.BadRequest(w, r, err)
		return
	}

	items, total, err := recipes.R().ListSharedWithMe(viewerID, filter)
	if err != nil {
		render.Error(w, r, err, "List shared recipes")
		return
	}

	filter.Normalize()
	render.JSON(w, r, sharedRecipeListResponse{
		Items:  items,
		Total:  total,
		Limit:  filter.Limit,
		Offset: filter.Offset,
	})
}

// GetSharedRecipe godoc
//
//	@ID				GetSharedRecipe
//	@Summary		Get a recipe shared with you
//	@Description	Returns a recipe shared with the authenticated user, with all its relations and your effective permission.
//	@Tags			Recipe Sharing
//	@Produce		json
//	@Security		Bearer
//	@Param			id	path		string	true	"recipe id"	format(uuid)
//	@Success		200	{object}	sharedRecipeResponse	"shared recipe"
//	@Failure		401	{string}	string					"Unauthorized"
//	@Failure		404	{string}	string					"Not Found"
//	@Failure		500	{object}	render.ErrorResponse	"Internal Server Error"
//	@Router			/api/v1/user/shared/recipes/{id} [get]
func GetSharedRecipe(w http.ResponseWriter, r *http.Request) {
	viewerID, ok := GetUserIDFromContext(r)
	if !ok {
		w.WriteHeader(http.StatusUnauthorized)
		return
	}
	id, ok := ParseParamUUID(w, r, "id")
	if !ok {
		return
	}

	rec, permission, found, err := recipes.R().GetSharedRecipe(viewerID, id)
	if err != nil {
		render.Error(w, r, err, "Get shared recipe")
		return
	}
	if !found {
		w.WriteHeader(http.StatusNotFound)
		return
	}
	render.JSON(w, r, sharedRecipeResponse{RecipeWithRelations: rec, Permission: permission})
}

// PatchSharedRecipe godoc
//
//	@ID				PatchSharedRecipe
//	@Summary		Edit a recipe shared with you
//	@Description	Applies a partial update to a recipe shared with the authenticated user. Requires an 'edit' grant; read-only recipients get 403. The recipe stays owned by its author.
//	@Tags			Recipe Sharing
//	@Accept			json
//	@Produce		json
//	@Security		Bearer
//	@Param			id		path		string				true	"recipe id"	format(uuid)
//	@Param			request	body		recipes.RecipePatch	true	"partial recipe payload"
//	@Success		200		{object}	sharedRecipeResponse	"updated recipe"
//	@Failure		400		{object}	render.ErrorResponse	"Bad Request"
//	@Failure		401		{string}	string					"Unauthorized"
//	@Failure		403		{object}	render.ErrorResponse	"Forbidden / recipe-share-forbidden"
//	@Failure		404		{string}	string					"Not Found"
//	@Failure		500		{object}	render.ErrorResponse	"Internal Server Error"
//	@Router			/api/v1/user/shared/recipes/{id} [patch]
func PatchSharedRecipe(w http.ResponseWriter, r *http.Request) {
	editorID, ok := GetUserIDFromContext(r)
	if !ok {
		w.WriteHeader(http.StatusUnauthorized)
		return
	}
	id, ok := ParseParamUUID(w, r, "id")
	if !ok {
		return
	}

	var patch recipes.RecipePatch
	if err := json.NewDecoder(r.Body).Decode(&patch); err != nil {
		zap.L().Warn("RecipePatch json decode", zap.Error(err))
		render.BadRequest(w, r, nil)
		return
	}
	if ok, err := patch.IsValid(); !ok {
		render.BadRequest(w, r, err)
		return
	}

	if err := recipes.R().PatchShared(editorID, id, patch); err != nil {
		switch {
		case errors.Is(err, recipes.ErrNotFound):
			w.WriteHeader(http.StatusNotFound)
		case errors.Is(err, recipes.ErrShareForbidden):
			render.Forbidden(w, r, err)
		default:
			render.Error(w, r, err, "Patch shared recipe")
		}
		return
	}

	rec, permission, found, err := recipes.R().GetSharedRecipe(editorID, id)
	if err != nil || !found {
		render.Error(w, r, nil, "")
		return
	}
	render.JSON(w, r, sharedRecipeResponse{RecipeWithRelations: rec, Permission: permission})
}

// CopySharedRecipe godoc
//
//	@ID				CopySharedRecipe
//	@Summary		Copy a recipe into your collection
//	@Description	Deep-copies a recipe accessible to the authenticated user (shared with them, or their own) into their own collection as a new, independent recipe, including its images.
//	@Tags			Recipe Sharing
//	@Produce		json
//	@Security		Bearer
//	@Param			id	path		string	true	"recipe id"	format(uuid)
//	@Success		200	{object}	recipes.RecipeWithRelations	"the created copy"
//	@Failure		401	{string}	string					"Unauthorized"
//	@Failure		404	{string}	string					"Not Found"
//	@Failure		500	{object}	render.ErrorResponse	"Internal Server Error"
//	@Router			/api/v1/user/shared/recipes/{id}/copy [post]
func CopySharedRecipe(w http.ResponseWriter, r *http.Request) {
	viewerID, ok := GetUserIDFromContext(r)
	if !ok {
		w.WriteHeader(http.StatusUnauthorized)
		return
	}
	id, ok := ParseParamUUID(w, r, "id")
	if !ok {
		return
	}

	newID, err := imagesvc.CopyRecipe(viewerID, id)
	if err != nil {
		if errors.Is(err, recipes.ErrNotFound) {
			w.WriteHeader(http.StatusNotFound)
			return
		}
		render.Error(w, r, err, "Copy recipe")
		return
	}

	created, found, err := recipes.R().Get(viewerID, newID)
	if err != nil || !found {
		zap.L().Error("Cannot load recipe after copy", zap.String("uuid", newID.String()), zap.Error(err))
		render.Error(w, r, nil, "")
		return
	}
	render.JSON(w, r, created)
}
