package handlers

import (
	"net/http"

	"github.com/Zapharaos/flav/backend/internal/handlers/render"
	"github.com/Zapharaos/flav/backend/internal/recipes"
)

// GetSharingOverview godoc
//
//	@ID				GetSharingOverview
//	@Summary		Sharing supervision overview
//	@Description	Recipient-axis view of the authenticated user's sharing: every user and family group that reaches at least one of their recipes, collections, meal plans, shopping lists or (families only) wishes, each with a tally per kind, whether the whole notebook is shared, and the strongest permission held. Drill into a recipient with the /recipients/{userId} and /families/{familyId} sub-routes.
//	@Tags			Recipe Sharing
//	@Produce		json
//	@Security		Bearer
//	@Success		200	{object}	recipes.SharingOverview	"overview"
//	@Failure		401	{string}	string					"Unauthorized"
//	@Failure		500	{object}	render.ErrorResponse	"Internal Server Error"
//	@Router			/api/v1/user/sharing/overview [get]
func GetSharingOverview(w http.ResponseWriter, r *http.Request) {
	ownerID, ok := GetUserIDFromContext(r)
	if !ok {
		w.WriteHeader(http.StatusUnauthorized)
		return
	}

	overview, err := recipes.R().SharingOverview(ownerID)
	if err != nil {
		render.Error(w, r, err, "Sharing overview")
		return
	}
	render.JSON(w, r, overview)
}

// GetSharingWithUser godoc
//
//	@ID				GetSharingWithUser
//	@Summary		What one user reaches of yours
//	@Description	Lists every recipe, collection, meal plan and shopping list a given user reaches through the authenticated user's user-to-user grants, each tagged with the granting permission, plus whether the whole notebook is shared. Recipes reached only via the notebook grant are not enumerated: the notebook flag stands for all of them (revoke it via DELETE /user/notebook/shares/{userId}).
//	@Tags			Recipe Sharing
//	@Produce		json
//	@Security		Bearer
//	@Param			userId	path		string	true	"recipient user id"	format(uuid)
//	@Success		200	{object}	recipes.UserSharingDetail	"detail"
//	@Failure		401	{string}	string						"Unauthorized"
//	@Failure		500	{object}	render.ErrorResponse		"Internal Server Error"
//	@Router			/api/v1/user/sharing/recipients/{userId} [get]
func GetSharingWithUser(w http.ResponseWriter, r *http.Request) {
	ownerID, ok := GetUserIDFromContext(r)
	if !ok {
		w.WriteHeader(http.StatusUnauthorized)
		return
	}
	recipientID, ok := ParseParamUUID(w, r, "userId")
	if !ok {
		return
	}

	detail, err := recipes.R().SharingWithUser(ownerID, recipientID)
	if err != nil {
		render.Error(w, r, err, "Sharing with user")
		return
	}
	render.JSON(w, r, detail)
}

// GetSharingWithFamily godoc
//
//	@ID				GetSharingWithFamily
//	@Summary		What one family reaches of yours
//	@Description	Lists every recipe, collection, meal plan, shopping list and wish the authenticated user has granted to a given family group. A family grant has a fixed strength (read for recipes and collections, edit for the rest), so no permission is reported.
//	@Tags			Recipe Sharing
//	@Produce		json
//	@Security		Bearer
//	@Param			familyId	path		string	true	"family group id"	format(uuid)
//	@Success		200	{object}	recipes.FamilySharingDetail	"detail"
//	@Failure		401	{string}	string						"Unauthorized"
//	@Failure		500	{object}	render.ErrorResponse		"Internal Server Error"
//	@Router			/api/v1/user/sharing/families/{familyId} [get]
func GetSharingWithFamily(w http.ResponseWriter, r *http.Request) {
	ownerID, ok := GetUserIDFromContext(r)
	if !ok {
		w.WriteHeader(http.StatusUnauthorized)
		return
	}
	familyID, ok := ParseParamUUID(w, r, "familyId")
	if !ok {
		return
	}

	detail, err := recipes.R().SharingWithFamily(ownerID, familyID)
	if err != nil {
		render.Error(w, r, err, "Sharing with family")
		return
	}
	render.JSON(w, r, detail)
}
