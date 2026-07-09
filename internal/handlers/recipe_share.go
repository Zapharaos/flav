package handlers

import (
	"encoding/json"
	"errors"
	"net/http"
	"strings"

	"github.com/Zapharaos/flav-backend/internal/auth/users"
	"github.com/Zapharaos/flav-backend/internal/handlers/render"
	"github.com/Zapharaos/flav-backend/internal/notifications"
	"github.com/Zapharaos/flav-backend/internal/recipes"
	"github.com/google/uuid"
)

// shareRequest is the body for sharing a recipe, notebook or collection with a user.
type shareRequest struct {
	Email      string `json:"email"`
	Permission string `json:"permission"`
	// IncludeNote opts into exposing the recipe's private note to the recipient.
	// Defaults to false: the note stays private unless explicitly shared.
	IncludeNote bool `json:"includeNote"`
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
