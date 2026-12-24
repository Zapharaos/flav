package handlers

import (
	"encoding/json"
	"net/http"

	"github.com/Zapharaos/flav/backend/internal/handlers/render"
	"github.com/Zapharaos/flav/backend/internal/recipes"
	"github.com/google/uuid"
)

// bulkShareRequest is the body for the bulk share/unshare endpoints: a set of entity ids to
// act on, and the recipients (users and/or family groups) to grant or revoke. Permission is
// used by the share endpoints only (user grants; family grants are always edit) and defaults
// to read.
type bulkShareRequest struct {
	RecipeIDs     []uuid.UUID `json:"recipeIds"`
	CollectionIDs []uuid.UUID `json:"collectionIds"`
	UserIDs       []uuid.UUID `json:"userIds"`
	FamilyIDs     []uuid.UUID `json:"familyIds"`
	Permission    string      `json:"permission"`
}

// decodeBulkShare decodes the body, validates the permission and the family membership (share
// path only: an owner can still revoke from a group they left), and rejects an empty
// recipient set. On any problem it writes the HTTP error and
// returns ok=false.
func decodeBulkShare(w http.ResponseWriter, r *http.Request, ownerID uuid.UUID, needPermission bool) (bulkShareRequest, bool) {
	var body bulkShareRequest
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		render.BadRequest(w, r, nil)
		return body, false
	}
	if len(body.UserIDs) == 0 && len(body.FamilyIDs) == 0 {
		render.BadRequest(w, r, recipes.ErrShareEmailRequired)
		return body, false
	}
	if needPermission {
		if body.Permission == "" {
			body.Permission = recipes.SharePermRead
		}
		if !recipes.IsValidSharePermission(body.Permission) {
			render.BadRequest(w, r, recipes.ErrSharePermissionInvalid)
			return body, false
		}
		if !validateFamilyIDs(w, r, ownerID, &body.FamilyIDs) {
			return body, false
		}
	}
	return body, true
}

// BulkShareRecipes godoc
//
//	@ID				BulkShareRecipes
//	@Summary		Share many recipes with many recipients
//	@Description	Grants the given users (at the given permission) and family groups access to every listed recipe in one call. Recipes the caller does not own are skipped. Family grants are always edit-strength; the caller must belong to each family group.
//	@Tags			Recipe Sharing
//	@Accept			json
//	@Produce		json
//	@Security		Bearer
//	@Param			request	body	bulkShareRequest	true	"recipeIds + userIds/familyIds + permission"
//	@Success		200	{object}	recipes.BulkShareResult	"applied/skipped tally"
//	@Failure		400	{object}	render.ErrorResponse	"Bad Request"
//	@Failure		401	{string}	string					"Unauthorized"
//	@Failure		500	{object}	render.ErrorResponse	"Internal Server Error"
//	@Router			/api/v1/user/recipes/shares/bulk [post]
func BulkShareRecipes(w http.ResponseWriter, r *http.Request) {
	ownerID, ok := GetUserIDFromContext(r)
	if !ok {
		w.WriteHeader(http.StatusUnauthorized)
		return
	}
	body, ok := decodeBulkShare(w, r, ownerID, true)
	if !ok {
		return
	}
	res, err := recipes.R().BulkShareRecipes(ownerID, body.RecipeIDs, body.UserIDs, body.FamilyIDs, body.Permission)
	if err != nil {
		render.Error(w, r, err, "Bulk share recipes")
		return
	}
	render.JSON(w, r, res)
}

// BulkUnshareRecipes godoc
//
//	@ID				BulkUnshareRecipes
//	@Summary		Revoke many recipes from many recipients
//	@Description	Revokes the given users' and family groups' access to every listed recipe in one call. Idempotent: a missing grant is a no-op. Recipes the caller does not own are ignored.
//	@Tags			Recipe Sharing
//	@Accept			json
//	@Produce		json
//	@Security		Bearer
//	@Param			request	body	bulkShareRequest	true	"recipeIds + userIds/familyIds"
//	@Success		200	{object}	recipes.BulkShareResult	"applied tally"
//	@Failure		400	{object}	render.ErrorResponse	"Bad Request"
//	@Failure		401	{string}	string					"Unauthorized"
//	@Failure		500	{object}	render.ErrorResponse	"Internal Server Error"
//	@Router			/api/v1/user/recipes/shares/bulk [delete]
func BulkUnshareRecipes(w http.ResponseWriter, r *http.Request) {
	ownerID, ok := GetUserIDFromContext(r)
	if !ok {
		w.WriteHeader(http.StatusUnauthorized)
		return
	}
	body, ok := decodeBulkShare(w, r, ownerID, false)
	if !ok {
		return
	}
	res, err := recipes.R().BulkUnshareRecipes(ownerID, body.RecipeIDs, body.UserIDs, body.FamilyIDs)
	if err != nil {
		render.Error(w, r, err, "Bulk unshare recipes")
		return
	}
	render.JSON(w, r, res)
}

// BulkShareCollections godoc
//
//	@ID				BulkShareCollections
//	@Summary		Share many collections with many recipients
//	@Description	Grants the given users (at the given permission) and family groups access to every listed collection in one call. Collections the caller does not own are skipped. The caller must belong to each family group.
//	@Tags			Recipe Collections
//	@Accept			json
//	@Produce		json
//	@Security		Bearer
//	@Param			request	body	bulkShareRequest	true	"collectionIds + userIds/familyIds + permission"
//	@Success		200	{object}	recipes.BulkShareResult	"applied/skipped tally"
//	@Failure		400	{object}	render.ErrorResponse	"Bad Request"
//	@Failure		401	{string}	string					"Unauthorized"
//	@Failure		500	{object}	render.ErrorResponse	"Internal Server Error"
//	@Router			/api/v1/user/collections/shares/bulk [post]
func BulkShareCollections(w http.ResponseWriter, r *http.Request) {
	ownerID, ok := GetUserIDFromContext(r)
	if !ok {
		w.WriteHeader(http.StatusUnauthorized)
		return
	}
	body, ok := decodeBulkShare(w, r, ownerID, true)
	if !ok {
		return
	}
	res, err := recipes.R().BulkShareCollections(ownerID, body.CollectionIDs, body.UserIDs, body.FamilyIDs, body.Permission)
	if err != nil {
		render.Error(w, r, err, "Bulk share collections")
		return
	}
	render.JSON(w, r, res)
}

// BulkUnshareCollections godoc
//
//	@ID				BulkUnshareCollections
//	@Summary		Revoke many collections from many recipients
//	@Description	Revokes the given users' and family groups' access to every listed collection in one call. Idempotent. Collections the caller does not own are ignored.
//	@Tags			Recipe Collections
//	@Accept			json
//	@Produce		json
//	@Security		Bearer
//	@Param			request	body	bulkShareRequest	true	"collectionIds + userIds/familyIds"
//	@Success		200	{object}	recipes.BulkShareResult	"applied tally"
//	@Failure		400	{object}	render.ErrorResponse	"Bad Request"
//	@Failure		401	{string}	string					"Unauthorized"
//	@Failure		500	{object}	render.ErrorResponse	"Internal Server Error"
//	@Router			/api/v1/user/collections/shares/bulk [delete]
func BulkUnshareCollections(w http.ResponseWriter, r *http.Request) {
	ownerID, ok := GetUserIDFromContext(r)
	if !ok {
		w.WriteHeader(http.StatusUnauthorized)
		return
	}
	body, ok := decodeBulkShare(w, r, ownerID, false)
	if !ok {
		return
	}
	res, err := recipes.R().BulkUnshareCollections(ownerID, body.CollectionIDs, body.UserIDs, body.FamilyIDs)
	if err != nil {
		render.Error(w, r, err, "Bulk unshare collections")
		return
	}
	render.JSON(w, r, res)
}
