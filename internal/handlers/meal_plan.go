package handlers

import (
	"encoding/json"
	"errors"
	"net/http"

	"github.com/Zapharaos/flav-backend/internal/handlers/render"
	"github.com/Zapharaos/flav-backend/internal/notifications"
	"github.com/Zapharaos/flav-backend/internal/planning"
	"github.com/Zapharaos/flav-backend/internal/recipes"
	"go.uber.org/zap"
)

// decodeMealPlanInput decodes and validates a meal-plan payload, writing the HTTP
// error and returning ok=false on any problem.
func decodeMealPlanInput(w http.ResponseWriter, r *http.Request) (planning.MealPlanInput, bool) {
	var input planning.MealPlanInput
	if err := json.NewDecoder(r.Body).Decode(&input); err != nil {
		zap.L().Warn("MealPlanInput json decode", zap.Error(err))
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

// decodeMealPlanEntryInput decodes and validates a meal-plan entry payload.
func decodeMealPlanEntryInput(w http.ResponseWriter, r *http.Request) (planning.MealPlanEntryInput, bool) {
	var input planning.MealPlanEntryInput
	if err := json.NewDecoder(r.Body).Decode(&input); err != nil {
		zap.L().Warn("MealPlanEntryInput json decode", zap.Error(err))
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

// CreateMealPlan godoc
//
//	@ID				CreateMealPlan
//	@Summary		Create a meal plan
//	@Description	Creates a named meal plan (an ordered list of recipe/free-text entries) for the authenticated user. Names are unique per user (case-insensitive).
//	@Tags			Meal Plans
//	@Accept			json
//	@Produce		json
//	@Security		Bearer
//	@Param			request	body		planning.MealPlanInput	true	"meal plan payload"
//	@Success		200		{object}	planning.MealPlanDetail	"created meal plan"
//	@Failure		400		{object}	render.ErrorResponse	"Bad Request / meal-plan-name-required / meal-plan-name-conflict"
//	@Failure		401		{string}	string					"Unauthorized"
//	@Failure		500		{object}	render.ErrorResponse	"Internal Server Error"
//	@Router			/api/v1/user/meal-plans [post]
func CreateMealPlan(w http.ResponseWriter, r *http.Request) {
	userID, ok := GetUserIDFromContext(r)
	if !ok {
		w.WriteHeader(http.StatusUnauthorized)
		return
	}
	input, ok := decodeMealPlanInput(w, r)
	if !ok {
		return
	}

	id, err := planning.R().CreateMealPlan(userID, input)
	if err != nil {
		if errors.Is(err, planning.ErrMealPlanNameConflict) {
			render.BadRequest(w, r, err)
			return
		}
		render.Error(w, r, err, "Create meal plan")
		return
	}

	detail, found, err := planning.R().GetMealPlan(userID, id)
	if err != nil || !found {
		zap.L().Error("Cannot load meal plan after creation", zap.String("uuid", id.String()), zap.Error(err))
		render.Error(w, r, nil, "")
		return
	}
	render.JSON(w, r, detail)
}

// ListMealPlans godoc
//
//	@ID				ListMealPlans
//	@Summary		List accessible meal plans
//	@Description	Returns a unified list of meal plans accessible to the viewer (own, family-shared, explicitly shared). Each plan carries source (mine/family/shared), ownerEmail, ownerName, permission and privateRecipeCount. Use archived=true for archived plans; use source= (comma-separated: mine,family,shared) to filter by origin.
//	@Tags			Meal Plans
//	@Produce		json
//	@Security		Bearer
//	@Param			archived	query		bool	false	"list archived plans instead of active ones"
//	@Param			source		query		string	false	"comma-separated source filter: mine, family, shared"
//	@Success		200	{array}		planning.MealPlan		"meal plans"
//	@Failure		401	{string}	string					"Unauthorized"
//	@Failure		500	{object}	render.ErrorResponse	"Internal Server Error"
//	@Router			/api/v1/user/meal-plans [get]
func ListMealPlans(w http.ResponseWriter, r *http.Request) {
	userID, ok := GetUserIDFromContext(r)
	if !ok {
		w.WriteHeader(http.StatusUnauthorized)
		return
	}
	filter := planning.MealPlanListFilter{
		Archived: queryArchived(r),
		Sources:  querySources(r),
	}
	list, err := planning.R().ListMealPlans(userID, filter)
	if err != nil {
		render.Error(w, r, err, "List meal plans")
		return
	}
	render.JSON(w, r, list)
}

// GetMealPlan godoc
//
//	@ID				GetMealPlan
//	@Summary		Get a meal plan
//	@Description	Gets a meal plan the authenticated user owns or has been given access to, with its ordered entries, the owner and your effective permission.
//	@Tags			Meal Plans
//	@Produce		json
//	@Security		Bearer
//	@Param			id	path		string	true	"meal plan id"	format(uuid)
//	@Success		200	{object}	planning.MealPlanDetail	"meal plan"
//	@Failure		401	{string}	string					"Unauthorized"
//	@Failure		404	{string}	string					"Not Found"
//	@Failure		500	{object}	render.ErrorResponse	"Internal Server Error"
//	@Router			/api/v1/user/meal-plans/{id} [get]
func GetMealPlan(w http.ResponseWriter, r *http.Request) {
	actorID, ok := GetUserIDFromContext(r)
	if !ok {
		w.WriteHeader(http.StatusUnauthorized)
		return
	}
	id, ok := ParseParamUUID(w, r, "id")
	if !ok {
		return
	}

	detail, found, err := planning.R().GetMealPlan(actorID, id)
	if err != nil {
		render.Error(w, r, err, "Get meal plan")
		return
	}
	if !found {
		w.WriteHeader(http.StatusNotFound)
		return
	}
	render.JSON(w, r, detail)
}

// UpdateMealPlan godoc
//
//	@ID				UpdateMealPlan
//	@Summary		Rename / update a meal plan
//	@Description	Updates the name and description of one of the authenticated user's meal plans (owner only).
//	@Tags			Meal Plans
//	@Accept			json
//	@Produce		json
//	@Security		Bearer
//	@Param			id		path		string					true	"meal plan id"	format(uuid)
//	@Param			request	body		planning.MealPlanInput	true	"meal plan payload"
//	@Success		200		{object}	planning.MealPlanDetail	"updated meal plan"
//	@Failure		400		{object}	render.ErrorResponse	"Bad Request / meal-plan-name-required / meal-plan-name-conflict"
//	@Failure		401		{string}	string					"Unauthorized"
//	@Failure		404		{string}	string					"Not Found"
//	@Failure		500		{object}	render.ErrorResponse	"Internal Server Error"
//	@Router			/api/v1/user/meal-plans/{id} [put]
func UpdateMealPlan(w http.ResponseWriter, r *http.Request) {
	userID, ok := GetUserIDFromContext(r)
	if !ok {
		w.WriteHeader(http.StatusUnauthorized)
		return
	}
	id, ok := ParseParamUUID(w, r, "id")
	if !ok {
		return
	}
	input, ok := decodeMealPlanInput(w, r)
	if !ok {
		return
	}

	if err := planning.R().UpdateMealPlan(userID, id, input); err != nil {
		switch {
		case errors.Is(err, planning.ErrMealPlanNotFound):
			w.WriteHeader(http.StatusNotFound)
		case errors.Is(err, planning.ErrMealPlanNameConflict):
			render.BadRequest(w, r, err)
		default:
			render.Error(w, r, err, "Update meal plan")
		}
		return
	}

	detail, found, err := planning.R().GetMealPlan(userID, id)
	if err != nil || !found {
		render.Error(w, r, nil, "")
		return
	}
	render.JSON(w, r, detail)
}

// DeleteMealPlan godoc
//
//	@ID				DeleteMealPlan
//	@Summary		Delete a meal plan
//	@Description	Deletes one of the authenticated user's meal plans (owner only). Entries and shares are removed; recipes are untouched.
//	@Tags			Meal Plans
//	@Security		Bearer
//	@Param			id	path	string	true	"meal plan id"	format(uuid)
//	@Success		204
//	@Failure		401	{string}	string					"Unauthorized"
//	@Failure		404	{string}	string					"Not Found"
//	@Failure		500	{object}	render.ErrorResponse	"Internal Server Error"
//	@Router			/api/v1/user/meal-plans/{id} [delete]
func DeleteMealPlan(w http.ResponseWriter, r *http.Request) {
	userID, ok := GetUserIDFromContext(r)
	if !ok {
		w.WriteHeader(http.StatusUnauthorized)
		return
	}
	id, ok := ParseParamUUID(w, r, "id")
	if !ok {
		return
	}

	if err := planning.R().DeleteMealPlan(userID, id); err != nil {
		if errors.Is(err, planning.ErrMealPlanNotFound) {
			w.WriteHeader(http.StatusNotFound)
			return
		}
		render.Error(w, r, err, "Delete meal plan")
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// setMealPlanArchived is the shared body of the archive/unarchive handlers.
func setMealPlanArchived(w http.ResponseWriter, r *http.Request, archived bool, ctx string) {
	userID, ok := GetUserIDFromContext(r)
	if !ok {
		w.WriteHeader(http.StatusUnauthorized)
		return
	}
	id, ok := ParseParamUUID(w, r, "id")
	if !ok {
		return
	}
	if err := planning.R().SetMealPlanArchived(userID, id, archived); err != nil {
		switch {
		case errors.Is(err, planning.ErrMealPlanNotFound):
			w.WriteHeader(http.StatusNotFound)
		case errors.Is(err, planning.ErrMealPlanNameConflict):
			render.BadRequest(w, r, err)
		default:
			render.Error(w, r, err, ctx)
		}
		return
	}
	detail, found, err := planning.R().GetMealPlan(userID, id)
	if err != nil || !found {
		render.Error(w, r, nil, "")
		return
	}
	render.JSON(w, r, detail)
}

// ArchiveMealPlan godoc
//
//	@ID				ArchiveMealPlan
//	@Summary		Archive a meal plan
//	@Description	Archives one of the authenticated user's meal plans (owner only). Archived plans drop out of the default listing and out of recipients' shared listings; idempotent. Returns the refreshed plan.
//	@Tags			Meal Plans
//	@Produce		json
//	@Security		Bearer
//	@Param			id	path		string	true	"meal plan id"	format(uuid)
//	@Success		200	{object}	planning.MealPlanDetail	"archived meal plan"
//	@Failure		401	{string}	string					"Unauthorized"
//	@Failure		404	{string}	string					"Not Found"
//	@Failure		500	{object}	render.ErrorResponse	"Internal Server Error"
//	@Router			/api/v1/user/meal-plans/{id}/archive [put]
func ArchiveMealPlan(w http.ResponseWriter, r *http.Request) {
	setMealPlanArchived(w, r, true, "Archive meal plan")
}

// UnarchiveMealPlan godoc
//
//	@ID				UnarchiveMealPlan
//	@Summary		Restore an archived meal plan
//	@Description	Restores one of the authenticated user's archived meal plans back to active (owner only); idempotent. Fails with a name conflict if an active plan already uses the same name. Returns the refreshed plan.
//	@Tags			Meal Plans
//	@Produce		json
//	@Security		Bearer
//	@Param			id	path		string	true	"meal plan id"	format(uuid)
//	@Success		200	{object}	planning.MealPlanDetail	"restored meal plan"
//	@Failure		400	{object}	render.ErrorResponse	"Bad Request / meal-plan-name-conflict"
//	@Failure		401	{string}	string					"Unauthorized"
//	@Failure		404	{string}	string					"Not Found"
//	@Failure		500	{object}	render.ErrorResponse	"Internal Server Error"
//	@Router			/api/v1/user/meal-plans/{id}/archive [delete]
func UnarchiveMealPlan(w http.ResponseWriter, r *http.Request) {
	setMealPlanArchived(w, r, false, "Unarchive meal plan")
}

// AddMealPlanEntry godoc
//
//	@ID				AddMealPlanEntry
//	@Summary		Add an entry to a meal plan
//	@Description	Appends an entry (a recipe of the plan owner, or free text) to a meal plan you own or can edit. Returns the refreshed plan.
//	@Tags			Meal Plans
//	@Accept			json
//	@Produce		json
//	@Security		Bearer
//	@Param			id		path		string						true	"meal plan id"	format(uuid)
//	@Param			request	body		planning.MealPlanEntryInput	true	"entry payload"
//	@Success		200		{object}	planning.MealPlanDetail		"updated meal plan"
//	@Failure		400		{object}	render.ErrorResponse	"Bad Request / meal-plan-entry-empty"
//	@Failure		401		{string}	string					"Unauthorized"
//	@Failure		403		{object}	render.ErrorResponse	"Forbidden / planning-forbidden"
//	@Failure		404		{string}	string					"Not Found / meal-plan-not-found / meal-plan-entry-not-found (recipe not owned)"
//	@Failure		500		{object}	render.ErrorResponse	"Internal Server Error"
//	@Router			/api/v1/user/meal-plans/{id}/entries [post]
func AddMealPlanEntry(w http.ResponseWriter, r *http.Request) {
	actorID, ok := GetUserIDFromContext(r)
	if !ok {
		w.WriteHeader(http.StatusUnauthorized)
		return
	}
	mealPlanID, ok := ParseParamUUID(w, r, "id")
	if !ok {
		return
	}
	input, ok := decodeMealPlanEntryInput(w, r)
	if !ok {
		return
	}

	if _, err := planning.R().AddMealPlanEntry(actorID, mealPlanID, input); err != nil {
		writeMealPlanEntryError(w, r, err, "Add meal plan entry")
		return
	}
	detail, found, err := planning.R().GetMealPlan(actorID, mealPlanID)
	if err != nil || !found {
		render.Error(w, r, nil, "")
		return
	}
	render.JSON(w, r, detail)
}

// UpdateMealPlanEntry godoc
//
//	@ID				UpdateMealPlanEntry
//	@Summary		Update a meal-plan entry
//	@Description	Updates an entry (recipe/label/position) of a meal plan you own or can edit. Returns the refreshed plan.
//	@Tags			Meal Plans
//	@Accept			json
//	@Produce		json
//	@Security		Bearer
//	@Param			id		path		string						true	"meal plan id"	format(uuid)
//	@Param			entryId	path		string						true	"entry id"		format(uuid)
//	@Param			request	body		planning.MealPlanEntryInput	true	"entry payload"
//	@Success		200		{object}	planning.MealPlanDetail		"updated meal plan"
//	@Failure		400		{object}	render.ErrorResponse	"Bad Request / meal-plan-entry-empty"
//	@Failure		401		{string}	string					"Unauthorized"
//	@Failure		403		{object}	render.ErrorResponse	"Forbidden / planning-forbidden"
//	@Failure		404		{string}	string					"Not Found"
//	@Failure		500		{object}	render.ErrorResponse	"Internal Server Error"
//	@Router			/api/v1/user/meal-plans/{id}/entries/{entryId} [put]
func UpdateMealPlanEntry(w http.ResponseWriter, r *http.Request) {
	actorID, ok := GetUserIDFromContext(r)
	if !ok {
		w.WriteHeader(http.StatusUnauthorized)
		return
	}
	mealPlanID, ok := ParseParamUUID(w, r, "id")
	if !ok {
		return
	}
	entryID, ok := ParseParamUUID(w, r, "entryId")
	if !ok {
		return
	}
	input, ok := decodeMealPlanEntryInput(w, r)
	if !ok {
		return
	}

	if err := planning.R().UpdateMealPlanEntry(actorID, mealPlanID, entryID, input); err != nil {
		writeMealPlanEntryError(w, r, err, "Update meal plan entry")
		return
	}
	detail, found, err := planning.R().GetMealPlan(actorID, mealPlanID)
	if err != nil || !found {
		render.Error(w, r, nil, "")
		return
	}
	render.JSON(w, r, detail)
}

// PatchMealPlanEntry godoc
//
//	@ID				PatchMealPlanEntry
//	@Summary		Update a meal-plan entry's status
//	@Description	Applies a partial status update to an entry — toggle the cooked checkbox and/or set its scheduled time — on a meal plan you own or can edit. A nil field is left unchanged; scheduledAt cannot be cleared here (use the full entry update). Returns the refreshed plan.
//	@Tags			Meal Plans
//	@Accept			json
//	@Produce		json
//	@Security		Bearer
//	@Param			id		path		string						true	"meal plan id"	format(uuid)
//	@Param			entryId	path		string						true	"entry id"		format(uuid)
//	@Param			request	body		planning.MealPlanEntryPatch	true	"partial status payload"
//	@Success		200		{object}	planning.MealPlanDetail		"updated meal plan"
//	@Failure		400		{object}	render.ErrorResponse	"Bad Request"
//	@Failure		401		{string}	string					"Unauthorized"
//	@Failure		403		{object}	render.ErrorResponse	"Forbidden / planning-forbidden"
//	@Failure		404		{string}	string					"Not Found"
//	@Failure		500		{object}	render.ErrorResponse	"Internal Server Error"
//	@Router			/api/v1/user/meal-plans/{id}/entries/{entryId}/status [put]
func PatchMealPlanEntry(w http.ResponseWriter, r *http.Request) {
	actorID, ok := GetUserIDFromContext(r)
	if !ok {
		w.WriteHeader(http.StatusUnauthorized)
		return
	}
	mealPlanID, ok := ParseParamUUID(w, r, "id")
	if !ok {
		return
	}
	entryID, ok := ParseParamUUID(w, r, "entryId")
	if !ok {
		return
	}
	var patch planning.MealPlanEntryPatch
	if err := json.NewDecoder(r.Body).Decode(&patch); err != nil {
		zap.L().Warn("MealPlanEntryPatch json decode", zap.Error(err))
		render.BadRequest(w, r, nil)
		return
	}

	if err := planning.R().PatchMealPlanEntry(actorID, mealPlanID, entryID, patch); err != nil {
		writeMealPlanEntryError(w, r, err, "Patch meal plan entry")
		return
	}
	detail, found, err := planning.R().GetMealPlan(actorID, mealPlanID)
	if err != nil || !found {
		render.Error(w, r, nil, "")
		return
	}
	render.JSON(w, r, detail)
}

// RemoveMealPlanEntry godoc
//
//	@ID				RemoveMealPlanEntry
//	@Summary		Remove a meal-plan entry
//	@Description	Removes an entry from a meal plan you own or can edit. Returns the refreshed plan.
//	@Tags			Meal Plans
//	@Produce		json
//	@Security		Bearer
//	@Param			id		path		string	true	"meal plan id"	format(uuid)
//	@Param			entryId	path		string	true	"entry id"		format(uuid)
//	@Success		200		{object}	planning.MealPlanDetail	"updated meal plan"
//	@Failure		401		{string}	string					"Unauthorized"
//	@Failure		403		{object}	render.ErrorResponse	"Forbidden / planning-forbidden"
//	@Failure		404		{string}	string					"Not Found"
//	@Failure		500		{object}	render.ErrorResponse	"Internal Server Error"
//	@Router			/api/v1/user/meal-plans/{id}/entries/{entryId} [delete]
func RemoveMealPlanEntry(w http.ResponseWriter, r *http.Request) {
	actorID, ok := GetUserIDFromContext(r)
	if !ok {
		w.WriteHeader(http.StatusUnauthorized)
		return
	}
	mealPlanID, ok := ParseParamUUID(w, r, "id")
	if !ok {
		return
	}
	entryID, ok := ParseParamUUID(w, r, "entryId")
	if !ok {
		return
	}

	if err := planning.R().RemoveMealPlanEntry(actorID, mealPlanID, entryID); err != nil {
		writeMealPlanEntryError(w, r, err, "Remove meal plan entry")
		return
	}
	detail, found, err := planning.R().GetMealPlan(actorID, mealPlanID)
	if err != nil || !found {
		render.Error(w, r, nil, "")
		return
	}
	render.JSON(w, r, detail)
}

// writeMealPlanEntryError maps meal-plan entry mutation errors to HTTP responses.
func writeMealPlanEntryError(w http.ResponseWriter, r *http.Request, err error, ctx string) {
	switch {
	case errors.Is(err, planning.ErrMealPlanNotFound), errors.Is(err, planning.ErrMealPlanEntryNotFound):
		w.WriteHeader(http.StatusNotFound)
	case errors.Is(err, planning.ErrForbidden):
		render.Forbidden(w, r, err)
	default:
		render.Error(w, r, err, ctx)
	}
}

// ShareMealPlan godoc
//
//	@ID				ShareMealPlan
//	@Summary		Share a meal plan with a user
//	@Description	Grants another user (addressed by email) read or edit access to one of the authenticated user's meal plans. Re-sharing updates the permission level.
//	@Tags			Meal Plans
//	@Accept			json
//	@Security		Bearer
//	@Param			id		path	string			true	"meal plan id"	format(uuid)
//	@Param			request	body	shareRequest	true	"target email + permission (read|edit)"
//	@Success		204
//	@Failure		400	{object}	render.ErrorResponse	"Bad Request / recipe-share-self / recipe-share-user-not-found / recipe-share-permission-invalid"
//	@Failure		401	{string}	string					"Unauthorized"
//	@Failure		404	{string}	string					"Not Found / meal-plan-not-found"
//	@Failure		500	{object}	render.ErrorResponse	"Internal Server Error"
//	@Router			/api/v1/user/meal-plans/{id}/shares [post]
func ShareMealPlan(w http.ResponseWriter, r *http.Request) {
	ownerID, ok := GetUserIDFromContext(r)
	if !ok {
		w.WriteHeader(http.StatusUnauthorized)
		return
	}
	mealPlanID, ok := ParseParamUUID(w, r, "id")
	if !ok {
		return
	}
	targetID, permission, _, ok := resolveShareTarget(w, r, ownerID)
	if !ok {
		return
	}

	created, err := planning.R().ShareMealPlan(ownerID, mealPlanID, targetID, permission)
	if err != nil {
		if errors.Is(err, planning.ErrMealPlanNotFound) {
			w.WriteHeader(http.StatusNotFound)
			return
		}
		render.Error(w, r, err, "Share meal plan")
		return
	}
	if created {
		mid := mealPlanID
		emitShareNotification(ownerID, targetID, notifications.TypeMealPlanShared, shareRefs{MealPlanID: &mid}, permission)
	}
	w.WriteHeader(http.StatusNoContent)
}

// ListMealPlanShares godoc
//
//	@ID				ListMealPlanShares
//	@Summary		List a meal plan's shares
//	@Description	Lists the users one of the authenticated user's meal plans is shared with.
//	@Tags			Meal Plans
//	@Produce		json
//	@Security		Bearer
//	@Param			id	path		string	true	"meal plan id"	format(uuid)
//	@Success		200	{array}		planning.MealPlanShare	"shares"
//	@Failure		401	{string}	string					"Unauthorized"
//	@Failure		500	{object}	render.ErrorResponse	"Internal Server Error"
//	@Router			/api/v1/user/meal-plans/{id}/shares [get]
func ListMealPlanShares(w http.ResponseWriter, r *http.Request) {
	ownerID, ok := GetUserIDFromContext(r)
	if !ok {
		w.WriteHeader(http.StatusUnauthorized)
		return
	}
	mealPlanID, ok := ParseParamUUID(w, r, "id")
	if !ok {
		return
	}
	shares, err := planning.R().ListMealPlanShares(ownerID, mealPlanID)
	if err != nil {
		render.Error(w, r, err, "List meal plan shares")
		return
	}
	render.JSON(w, r, shares)
}

// UnshareMealPlan godoc
//
//	@ID				UnshareMealPlan
//	@Summary		Revoke a meal plan share
//	@Description	Revokes a user's access to one of the authenticated user's meal plans.
//	@Tags			Meal Plans
//	@Security		Bearer
//	@Param			id		path	string	true	"meal plan id"						format(uuid)
//	@Param			userId	path	string	true	"user id the plan was shared with"	format(uuid)
//	@Success		204
//	@Failure		401	{string}	string					"Unauthorized"
//	@Failure		500	{object}	render.ErrorResponse	"Internal Server Error"
//	@Router			/api/v1/user/meal-plans/{id}/shares/{userId} [delete]
func UnshareMealPlan(w http.ResponseWriter, r *http.Request) {
	ownerID, ok := GetUserIDFromContext(r)
	if !ok {
		w.WriteHeader(http.StatusUnauthorized)
		return
	}
	mealPlanID, ok := ParseParamUUID(w, r, "id")
	if !ok {
		return
	}
	targetID, ok := ParseParamUUID(w, r, "userId")
	if !ok {
		return
	}
	if err := planning.R().UnshareMealPlan(ownerID, mealPlanID, targetID); err != nil {
		render.Error(w, r, err, "Unshare meal plan")
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// ListSharedMealPlans is kept for router compatibility but redirects to ListMealPlans
// filtered to non-mine sources. Deprecated: use GET /meal-plans?source=family,shared.
//
//	@ID				ListSharedMealPlans
//	@Summary		List meal plans shared with you (deprecated)
//	@Description	Deprecated — use GET /meal-plans?source=family,shared instead.
//	@Tags			Meal Plans
//	@Produce		json
//	@Security		Bearer
//	@Success		200	{array}		planning.MealPlan		"shared meal plans"
//	@Failure		401	{string}	string					"Unauthorized"
//	@Failure		500	{object}	render.ErrorResponse	"Internal Server Error"
//	@Router			/api/v1/user/shared/meal-plans [get]
func ListSharedMealPlans(w http.ResponseWriter, r *http.Request) {
	viewerID, ok := GetUserIDFromContext(r)
	if !ok {
		w.WriteHeader(http.StatusUnauthorized)
		return
	}
	filter := planning.MealPlanListFilter{
		Archived: false,
		Sources:  []string{recipes.SourceFamily, recipes.SourceShared},
	}
	list, err := planning.R().ListMealPlans(viewerID, filter)
	if err != nil {
		render.Error(w, r, err, "List shared meal plans")
		return
	}
	render.JSON(w, r, list)
}
