package handlers

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"strconv"

	"github.com/Zapharaos/flav-backend/internal/handlers/render"
	"github.com/Zapharaos/flav-backend/internal/imagesvc"
	"github.com/Zapharaos/flav-backend/internal/recipes"
	"github.com/google/uuid"
)

// mergeInput is the body for merging one library entry into another.
type mergeInput struct {
	TargetID uuid.UUID `json:"targetId"`
}

// parseLibraryFilter builds a recipes.LibraryFilter from the request query string.
func parseLibraryFilter(r *http.Request) recipes.LibraryFilter {
	q := r.URL.Query()
	f := recipes.LibraryFilter{
		Search:     q.Get("q"),
		UnusedOnly: q.Get("unused") == "true",
		SortBy:     q.Get("sortBy"),
		SortDir:    q.Get("sortDir"),
	}
	if v := q.Get("limit"); v != "" {
		if n, err := strconv.ParseUint(v, 10, 64); err == nil {
			f.Limit = n
		}
	}
	if v := q.Get("offset"); v != "" {
		if n, err := strconv.ParseUint(v, 10, 64); err == nil {
			f.Offset = n
		}
	}
	return f
}

// renderLibraryStats runs a listing function behind the given permission and writes
// the paginated result.
func renderLibraryStats(w http.ResponseWriter, r *http.Request, permission string, list func(recipes.LibraryFilter) ([]recipes.LibraryStat, int64, error)) {
	if !CheckPermission(w, r, permission) {
		return
	}
	f := parseLibraryFilter(r)
	items, total, err := list(f)
	if err != nil {
		render.Error(w, r, err, "List library stats")
		return
	}
	f.Normalize()
	render.JSON(w, r, recipes.LibraryStatList{Items: items, Total: total, Limit: f.Limit, Offset: f.Offset})
}

// renderLibraryStat runs a single-entry getter behind the given permission.
func renderLibraryStat(w http.ResponseWriter, r *http.Request, permission string, get func(uuid.UUID) (recipes.LibraryStat, bool, error)) {
	id, ok := ParseParamUUID(w, r, "id")
	if !ok {
		return
	}
	if !CheckPermission(w, r, permission) {
		return
	}
	stat, found, err := get(id)
	if err != nil {
		render.Error(w, r, err, "Get library stat")
		return
	}
	if !found {
		w.WriteHeader(http.StatusNotFound)
		return
	}
	render.JSON(w, r, stat)
}

// mergeLibraryEntry decodes the merge body and dispatches to the given merge
// function behind the permission, mapping domain errors to HTTP statuses.
func mergeLibraryEntry(w http.ResponseWriter, r *http.Request, permission string, merge func(source, target uuid.UUID) error) {
	sourceID, ok := ParseParamUUID(w, r, "id")
	if !ok {
		return
	}
	if !CheckPermission(w, r, permission) {
		return
	}
	var in mergeInput
	if err := json.NewDecoder(r.Body).Decode(&in); err != nil {
		render.BadRequest(w, r, nil)
		return
	}
	if in.TargetID == uuid.Nil {
		render.BadRequest(w, r, recipes.ErrLibraryMergeTargetNotFound)
		return
	}

	if err := merge(sourceID, in.TargetID); err != nil {
		switch {
		case errors.Is(err, recipes.ErrLibraryMergeSelf), errors.Is(err, recipes.ErrLibraryMergeTargetNotFound):
			render.BadRequest(w, r, err)
		case errors.Is(err, recipes.ErrIngredientNotFound), errors.Is(err, recipes.ErrUtensilNotFound):
			w.WriteHeader(http.StatusNotFound)
		default:
			render.Error(w, r, err, "Merge library entry")
		}
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// refetchLibraryImage triggers a synchronous web image lookup for a library entry
// behind the given permission. Returns 200 with {value:true} when an image was
// stored, {value:false} when the provider had no match.
func refetchLibraryImage(w http.ResponseWriter, r *http.Request, permission, kind string, getName func(uuid.UUID) (string, bool, error)) {
	id, ok := ParseParamUUID(w, r, "id")
	if !ok {
		return
	}
	if !CheckPermission(w, r, permission) {
		return
	}
	name, found, err := getName(id)
	if err != nil {
		render.Error(w, r, err, "Load library entry")
		return
	}
	if !found {
		w.WriteHeader(http.StatusNotFound)
		return
	}

	var adminID *uuid.UUID
	if uid, ok := GetUserIDFromContext(r); ok {
		adminID = &uid
	}
	stored, err := imagesvc.FetchLibraryImage(kind, id, name, recipes.ImageFetchTriggerAdmin, adminID)
	if err != nil {
		render.Error(w, r, err, "Refetch image")
		return
	}
	render.JSON(w, r, render.BooleanResponse{Value: stored})
}

// parseImageFetchEventFilter builds a recipes.ImageFetchEventFilter from the query.
func parseImageFetchEventFilter(r *http.Request) (recipes.ImageFetchEventFilter, error) {
	q := r.URL.Query()
	f := recipes.ImageFetchEventFilter{
		EntryKind: q.Get("entryKind"),
		Trigger:   q.Get("trigger"),
		Statuses:  splitCSV(q.Get("statuses")),
	}
	if v := q.Get("entryId"); v != "" {
		id, err := uuid.Parse(v)
		if err != nil {
			return f, fmt.Errorf("invalid entryId")
		}
		f.EntryID = &id
	}
	from, err := parseAuditTime(q.Get("from"))
	if err != nil {
		return f, err
	}
	to, err := parseAuditTime(q.Get("to"))
	if err != nil {
		return f, err
	}
	f.From, f.To = from, to
	f.Page, f.PageSize = parsePageParams(r)
	return f, nil
}

// ListImageFetchEventsAdmin godoc
//
//	@ID				ListImageFetchEventsAdmin
//	@Summary		List image-autofetch trace events (admin)
//	@Description	Returns a filterable, most-recent-first, paginated log of every Wikimedia image-autofetch attempt (auto and manual) for shared library entries, with the outcome, error text, matched source, timing and trigger. Use entryId to see a single entry's history. (Permission: <b>admin.library.images.read</b>)
//	@Tags			Ingredients, Utensils, Images
//	@Produce		json
//	@Security		Bearer
//	@Param			entryKind	query		string	false	"filter by kind: ingredient | utensil"
//	@Param			entryId		query		string	false	"scope to one entry's history"	format(uuid)
//	@Param			statuses	query		string	false	"comma-separated outcomes: succeeded, no_match, failed, unavailable"
//	@Param			trigger		query		string	false	"filter by trigger: autofetch | admin_refetch"
//	@Param			from		query		string	false	"inclusive lower bound (RFC3339 or YYYY-MM-DD)"
//	@Param			to			query		string	false	"inclusive upper bound (RFC3339 or YYYY-MM-DD)"
//	@Param			page		query		integer	false	"1-based page number"
//	@Param			pageSize	query		integer	false	"page size (default 50, max 200)"
//	@Success		200	{object}	recipes.ImageFetchEventPage	"page of fetch events"
//	@Failure		400	{object}	render.ErrorResponse	"Bad Request"
//	@Failure		401	{string}	string					"Permission denied"
//	@Failure		500	{object}	render.ErrorResponse	"Internal Server Error"
//	@Router			/api/v1/admin/library/image-fetch-events [get]
func ListImageFetchEventsAdmin(w http.ResponseWriter, r *http.Request) {
	if !CheckPermission(w, r, "admin.library.images.read") {
		return
	}
	f, err := parseImageFetchEventFilter(r)
	if err != nil {
		render.BadRequest(w, r, err)
		return
	}
	page, err := recipes.R().ListImageFetchEvents(f)
	if err != nil {
		render.Error(w, r, err, "List image fetch events")
		return
	}
	render.JSON(w, r, page)
}

// --- Ingredients (admin supervision) -----------------------------------------

// ListIngredientsAdmin godoc
//
//	@ID				ListIngredientsAdmin
//	@Summary		List ingredients with usage metrics (admin)
//	@Description	Lists shared ingredients with per-entry recipe-usage and image counts, for supervision. Supports name search, an "unused only" filter, sorting and pagination. (Permission: <b>admin.ingredients.list</b>)
//	@Tags			Ingredients
//	@Produce		json
//	@Security		Bearer
//	@Param			q			query		string	false	"case-insensitive name search"
//	@Param			unused		query		boolean	false	"keep only ingredients used by no recipe"
//	@Param			sortBy		query		string	false	"sort field: name (default), usage, created"
//	@Param			sortDir		query		string	false	"asc or desc"
//	@Param			limit		query		integer	false	"page size (default/max 200)"
//	@Param			offset		query		integer	false	"page offset"
//	@Success		200	{object}	recipes.LibraryStatList	"page of ingredients with metrics"
//	@Failure		401	{string}	string					"Permission denied"
//	@Failure		500	{object}	render.ErrorResponse	"Internal Server Error"
//	@Router			/api/v1/admin/ingredients [get]
func ListIngredientsAdmin(w http.ResponseWriter, r *http.Request) {
	renderLibraryStats(w, r, "admin.ingredients.list", recipes.R().ListIngredientStats)
}

// GetIngredientAdmin godoc
//
//	@ID				GetIngredientAdmin
//	@Summary		Get an ingredient with usage metrics (admin)
//	@Description	Returns a shared ingredient with its recipe-usage and image counts. (Permission: <b>admin.ingredients.list</b>)
//	@Tags			Ingredients
//	@Produce		json
//	@Security		Bearer
//	@Param			id	path		string	true	"ingredient id"	format(uuid)
//	@Success		200	{object}	recipes.LibraryStat		"ingredient with metrics"
//	@Failure		401	{string}	string					"Permission denied"
//	@Failure		404	{string}	string					"Not Found"
//	@Failure		500	{object}	render.ErrorResponse	"Internal Server Error"
//	@Router			/api/v1/admin/ingredients/{id} [get]
func GetIngredientAdmin(w http.ResponseWriter, r *http.Request) {
	renderLibraryStat(w, r, "admin.ingredients.list", recipes.R().GetIngredientStat)
}

// GetIngredientsCount godoc
//
//	@ID				GetIngredientsCount
//	@Summary		Count shared ingredients (admin)
//	@Description	Returns the total number of shared ingredients. (Permission: <b>admin.ingredients.list</b>)
//	@Tags			Ingredients
//	@Produce		json
//	@Security		Bearer
//	@Success		200	{object}	render.CountResponse	"count"
//	@Failure		401	{string}	string					"Permission denied"
//	@Failure		500	{object}	render.ErrorResponse	"Internal Server Error"
//	@Router			/api/v1/admin/ingredients/count [get]
func GetIngredientsCount(w http.ResponseWriter, r *http.Request) {
	if !CheckPermission(w, r, "admin.ingredients.list") {
		return
	}
	count, err := recipes.R().CountIngredients()
	if err != nil {
		render.Error(w, r, err, "Count ingredients")
		return
	}
	render.Count(w, r, count)
}

// MergeIngredient godoc
//
//	@ID				MergeIngredient
//	@Summary		Merge one ingredient into another (admin)
//	@Description	Reassigns every recipe line and image of the {id} ingredient to the target, then deletes {id}. Used to deduplicate the shared library. (Permission: <b>admin.ingredients.delete</b>)
//	@Tags			Ingredients
//	@Accept			json
//	@Security		Bearer
//	@Param			id		path	string		true	"source ingredient id (removed)"	format(uuid)
//	@Param			request	body	mergeInput	true	"merge target"
//	@Success		204
//	@Failure		400	{object}	render.ErrorResponse	"Bad Request / library-merge-self / library-merge-target-not-found"
//	@Failure		401	{string}	string					"Permission denied"
//	@Failure		404	{string}	string					"Not Found"
//	@Failure		500	{object}	render.ErrorResponse	"Internal Server Error"
//	@Router			/api/v1/admin/ingredients/{id}/merge [post]
func MergeIngredient(w http.ResponseWriter, r *http.Request) {
	mergeLibraryEntry(w, r, "admin.ingredients.delete", recipes.R().MergeIngredients)
}

// RefetchIngredientImage godoc
//
//	@ID				RefetchIngredientImage
//	@Summary		Fetch an illustrative image for an ingredient (admin)
//	@Description	Looks up an image for the ingredient on the configured web provider (Wikimedia) and attaches it. Returns {value:true} if an image was stored, {value:false} if none was found. (Permission: <b>admin.ingredients.update</b>)
//	@Tags			Ingredients, Images
//	@Produce		json
//	@Security		Bearer
//	@Param			id	path		string	true	"ingredient id"	format(uuid)
//	@Success		200	{object}	render.BooleanResponse	"whether an image was stored"
//	@Failure		401	{string}	string					"Permission denied"
//	@Failure		404	{string}	string					"Not Found"
//	@Failure		500	{object}	render.ErrorResponse	"Internal Server Error / image search not configured"
//	@Router			/api/v1/admin/ingredients/{id}/image/refetch [post]
func RefetchIngredientImage(w http.ResponseWriter, r *http.Request) {
	refetchLibraryImage(w, r, "admin.ingredients.update", recipes.LibraryIngredient,
		func(id uuid.UUID) (string, bool, error) {
			ing, found, err := recipes.R().GetIngredient(id)
			return ing.Name, found, err
		})
}

// --- Utensils (admin supervision) --------------------------------------------

// ListUtensilsAdmin godoc
//
//	@ID				ListUtensilsAdmin
//	@Summary		List utensils with usage metrics (admin)
//	@Description	Lists shared utensils with per-entry recipe-usage counts, for supervision. Supports name search, an "unused only" filter, sorting and pagination. (Permission: <b>admin.utensils.list</b>)
//	@Tags			Utensils
//	@Produce		json
//	@Security		Bearer
//	@Param			q			query		string	false	"case-insensitive name search"
//	@Param			unused		query		boolean	false	"keep only utensils used by no recipe"
//	@Param			sortBy		query		string	false	"sort field: name (default), usage, created"
//	@Param			sortDir		query		string	false	"asc or desc"
//	@Param			limit		query		integer	false	"page size (default/max 200)"
//	@Param			offset		query		integer	false	"page offset"
//	@Success		200	{object}	recipes.LibraryStatList	"page of utensils with metrics"
//	@Failure		401	{string}	string					"Permission denied"
//	@Failure		500	{object}	render.ErrorResponse	"Internal Server Error"
//	@Router			/api/v1/admin/utensils [get]
func ListUtensilsAdmin(w http.ResponseWriter, r *http.Request) {
	renderLibraryStats(w, r, "admin.utensils.list", recipes.R().ListUtensilStats)
}

// GetUtensilAdmin godoc
//
//	@ID				GetUtensilAdmin
//	@Summary		Get a utensil with usage metrics (admin)
//	@Description	Returns a shared utensil with its recipe-usage count. (Permission: <b>admin.utensils.list</b>)
//	@Tags			Utensils
//	@Produce		json
//	@Security		Bearer
//	@Param			id	path		string	true	"utensil id"	format(uuid)
//	@Success		200	{object}	recipes.LibraryStat		"utensil with metrics"
//	@Failure		401	{string}	string					"Permission denied"
//	@Failure		404	{string}	string					"Not Found"
//	@Failure		500	{object}	render.ErrorResponse	"Internal Server Error"
//	@Router			/api/v1/admin/utensils/{id} [get]
func GetUtensilAdmin(w http.ResponseWriter, r *http.Request) {
	renderLibraryStat(w, r, "admin.utensils.list", recipes.R().GetUtensilStat)
}

// GetUtensilsCount godoc
//
//	@ID				GetUtensilsCount
//	@Summary		Count shared utensils (admin)
//	@Description	Returns the total number of shared utensils. (Permission: <b>admin.utensils.list</b>)
//	@Tags			Utensils
//	@Produce		json
//	@Security		Bearer
//	@Success		200	{object}	render.CountResponse	"count"
//	@Failure		401	{string}	string					"Permission denied"
//	@Failure		500	{object}	render.ErrorResponse	"Internal Server Error"
//	@Router			/api/v1/admin/utensils/count [get]
func GetUtensilsCount(w http.ResponseWriter, r *http.Request) {
	if !CheckPermission(w, r, "admin.utensils.list") {
		return
	}
	count, err := recipes.R().CountUtensils()
	if err != nil {
		render.Error(w, r, err, "Count utensils")
		return
	}
	render.Count(w, r, count)
}

// MergeUtensil godoc
//
//	@ID				MergeUtensil
//	@Summary		Merge one utensil into another (admin)
//	@Description	Reassigns every recipe link of the {id} utensil to the target, then deletes {id}. Used to deduplicate the shared library. (Permission: <b>admin.utensils.delete</b>)
//	@Tags			Utensils
//	@Accept			json
//	@Security		Bearer
//	@Param			id		path	string		true	"source utensil id (removed)"	format(uuid)
//	@Param			request	body	mergeInput	true	"merge target"
//	@Success		204
//	@Failure		400	{object}	render.ErrorResponse	"Bad Request / library-merge-self / library-merge-target-not-found"
//	@Failure		401	{string}	string					"Permission denied"
//	@Failure		404	{string}	string					"Not Found"
//	@Failure		500	{object}	render.ErrorResponse	"Internal Server Error"
//	@Router			/api/v1/admin/utensils/{id}/merge [post]
func MergeUtensil(w http.ResponseWriter, r *http.Request) {
	mergeLibraryEntry(w, r, "admin.utensils.delete", recipes.R().MergeUtensils)
}

// RefetchUtensilImage godoc
//
//	@ID				RefetchUtensilImage
//	@Summary		Fetch an illustrative image for a utensil (admin)
//	@Description	Looks up an image for the utensil on the configured web provider (Wikimedia) and attaches it. Returns {value:true} if an image was stored, {value:false} if none was found. (Permission: <b>admin.utensils.update</b>)
//	@Tags			Utensils, Images
//	@Produce		json
//	@Security		Bearer
//	@Param			id	path		string	true	"utensil id"	format(uuid)
//	@Success		200	{object}	render.BooleanResponse	"whether an image was stored"
//	@Failure		401	{string}	string					"Permission denied"
//	@Failure		404	{string}	string					"Not Found"
//	@Failure		500	{object}	render.ErrorResponse	"Internal Server Error / image search not configured"
//	@Router			/api/v1/admin/utensils/{id}/image/refetch [post]
func RefetchUtensilImage(w http.ResponseWriter, r *http.Request) {
	refetchLibraryImage(w, r, "admin.utensils.update", recipes.LibraryUtensil,
		func(id uuid.UUID) (string, bool, error) {
			ut, found, err := recipes.R().GetUtensil(id)
			return ut.Name, found, err
		})
}
