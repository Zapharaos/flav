package handlers

import (
	"encoding/json"
	"errors"
	"net/http"
	"strconv"
	"strings"

	"github.com/Zapharaos/flav-backend/internal/handlers/render"
	"github.com/Zapharaos/flav-backend/internal/recipes"
	"github.com/google/uuid"
	"go.uber.org/zap"
)

// CreateRecipe godoc
//
//	@ID				CreateRecipe
//	@Summary		Create a recipe
//	@Description	Creates a recipe for the currently authenticated user. Cuisine, categories, tags, utensils and ingredients are passed by name and resolved/created automatically.
//	@Tags			Recipes
//	@Accept			json
//	@Produce		json
//	@Security		Bearer
//	@Param			request	body		recipes.RecipeInput	true	"recipe payload"
//	@Success		200		{object}	recipes.RecipeWithRelations	"created recipe"
//	@Failure		400		{object}	render.ErrorResponse	"Bad Request"
//	@Failure		401		{string}	string					"Unauthorized"
//	@Failure		500		{object}	render.ErrorResponse	"Internal Server Error"
//	@Router			/api/v1/user/recipes [post]
func CreateRecipe(w http.ResponseWriter, r *http.Request) {
	userID, ok := GetUserIDFromContext(r)
	if !ok {
		w.WriteHeader(http.StatusUnauthorized)
		return
	}

	var input recipes.RecipeInput
	if err := json.NewDecoder(r.Body).Decode(&input); err != nil {
		zap.L().Warn("RecipeInput json decode", zap.Error(err))
		render.BadRequest(w, r, nil)
		return
	}

	input.Normalize()
	if ok, err := input.IsValid(); !ok {
		render.BadRequest(w, r, err)
		return
	}

	id, err := recipes.R().Create(userID, input)
	if err != nil {
		render.Error(w, r, err, "Create recipe")
		return
	}

	created, found, err := recipes.R().Get(userID, id)
	if err != nil || !found {
		zap.L().Error("Cannot load recipe after creation", zap.String("uuid", id.String()), zap.Error(err))
		render.Error(w, r, nil, "")
		return
	}

	render.JSON(w, r, created)
}

// GetRecipe godoc
//
//	@ID				GetRecipe
//	@Summary		Get a recipe
//	@Description	Gets one of the authenticated user's recipes by id, with all its relations.
//	@Tags			Recipes
//	@Produce		json
//	@Security		Bearer
//	@Param			id	path		string	true	"recipe id"	format(uuid)
//	@Success		200	{object}	recipes.RecipeWithRelations	"recipe"
//	@Failure		401	{string}	string					"Unauthorized"
//	@Failure		404	{string}	string					"Not Found"
//	@Failure		500	{object}	render.ErrorResponse	"Internal Server Error"
//	@Router			/api/v1/user/recipes/{id} [get]
func GetRecipe(w http.ResponseWriter, r *http.Request) {
	userID, ok := GetUserIDFromContext(r)
	if !ok {
		w.WriteHeader(http.StatusUnauthorized)
		return
	}
	id, ok := ParseParamUUID(w, r, "id")
	if !ok {
		return
	}

	recipe, found, err := recipes.R().Get(userID, id)
	if err != nil {
		render.Error(w, r, err, "Get recipe")
		return
	}
	if !found {
		w.WriteHeader(http.StatusNotFound)
		return
	}

	render.JSON(w, r, recipe)
}

// GetRecipePreview godoc
//
//	@ID				GetRecipePreview
//	@Summary		Preview a recipe scaled to a number of servings
//	@Description	Returns a recipe the authenticated user can access (owned or shared with them), with its ingredient quantities and nutrition values rescaled to the requested number of servings. Pass servings to scale; omit it (or pass a non-positive value) to get the recipe at its own servings. Nothing is persisted — this is a read-only projection. Other owners' private notes are never exposed.
//	@Tags			Recipes
//	@Produce		json
//	@Security		Bearer
//	@Param			id			path		string	true	"recipe id"	format(uuid)
//	@Param			servings	query		integer	false	"number of persons to scale quantities to (defaults to the recipe's own servings)"
//	@Success		200	{object}	recipes.RecipeWithRelations	"scaled recipe"
//	@Failure		400	{object}	render.ErrorResponse	"Bad Request"
//	@Failure		401	{string}	string					"Unauthorized"
//	@Failure		404	{string}	string					"Not Found"
//	@Failure		500	{object}	render.ErrorResponse	"Internal Server Error"
//	@Router			/api/v1/user/recipes/{id}/preview [get]
func GetRecipePreview(w http.ResponseWriter, r *http.Request) {
	viewerID, ok := GetUserIDFromContext(r)
	if !ok {
		w.WriteHeader(http.StatusUnauthorized)
		return
	}
	id, ok := ParseParamUUID(w, r, "id")
	if !ok {
		return
	}
	servings, err := parseOptInt(r.URL.Query().Get("servings"))
	if err != nil {
		render.BadRequest(w, r, err)
		return
	}

	// Owner-or-shared resolution, mirroring the planning domain: GetSharedRecipe returns
	// the recipe for its owner and for anyone it is shared with, blanking private notes
	// for non-owners.
	rec, _, found, err := recipes.R().GetSharedRecipe(viewerID, id)
	if err != nil {
		render.Error(w, r, err, "Get recipe preview")
		return
	}
	if !found {
		w.WriteHeader(http.StatusNotFound)
		return
	}

	target := 0
	if servings != nil {
		target = *servings
	}
	render.JSON(w, r, rec.Scaled(target))
}

// ListRecipes godoc
//
//	@ID				ListRecipes
//	@Summary		List recipes
//	@Description	Lists the authenticated user's recipes with filtering, sorting and pagination.
//	@Tags			Recipes
//	@Produce		json
//	@Security		Bearer
//	@Param			status			query		string	false	"comma-separated statuses (draft, published, archived)"
//	@Param			difficulty		query		string	false	"comma-separated difficulties (easy, medium, hard)"
//	@Param			priceLevel		query		string	false	"comma-separated price levels (low, medium, high)"
//	@Param			course			query		string	false	"comma-separated courses (aperitif, starter, main, dessert, side, drink, breakfast, snack)"
//	@Param			diet			query		string	false	"comma-separated diets; a recipe must match ALL (vegan, vegetarian, pescatarian, meat, fish, seafood, gluten_free, dairy_free)"
//	@Param			nutriScore		query		string	false	"comma-separated nutri-scores (A-E)"
//	@Param			greenScore		query		string	false	"comma-separated green-scores (A-E)"
//	@Param			categoryIds		query		string	false	"comma-separated category reference ids"
//	@Param			tagIds			query		string	false	"comma-separated tag reference ids"
//	@Param			utensilIds		query		string	false	"comma-separated utensil ids"
//	@Param			cuisineId		query		string	false	"cuisine reference id"
//	@Param			maxPrepTime		query		integer	false	"maximum prep time in minutes"
//	@Param			maxTotalTime	query		integer	false	"maximum total time (prep+cook+rest) in minutes"
//	@Param			q				query		string	false	"free-text search (title, description, note)"
//	@Param			sortBy			query		string	false	"sort field: createdAt, title, prepTimeMinutes, cookTimeMinutes, difficulty, status"
//	@Param			sortDir			query		string	false	"asc or desc"
//	@Param			limit			query		integer	false	"page size (default 25, max 200)"
//	@Param			offset			query		integer	false	"page offset"
//	@Success		200	{object}	recipes.ListResult		"page of recipes"
//	@Failure		400	{object}	render.ErrorResponse	"Bad Request"
//	@Failure		401	{string}	string					"Unauthorized"
//	@Failure		500	{object}	render.ErrorResponse	"Internal Server Error"
//	@Router			/api/v1/user/recipes [get]
func ListRecipes(w http.ResponseWriter, r *http.Request) {
	userID, ok := GetUserIDFromContext(r)
	if !ok {
		w.WriteHeader(http.StatusUnauthorized)
		return
	}

	filter, err := parseRecipeFilter(r)
	if err != nil {
		render.BadRequest(w, r, err)
		return
	}

	items, total, err := recipes.R().List(userID, filter)
	if err != nil {
		render.Error(w, r, err, "List recipes")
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

// ListAccessibleRecipes godoc
//
//	@ID				ListAccessibleRecipes
//	@Summary		List all accessible recipes (owned + shared)
//	@Description	Lists every recipe the authenticated user can access — the ones they own and the ones shared with them (single-recipe, notebook or collection grant) — with the same filtering, sorting and pagination as the recipes list. Powers the suggestion feed for meal plans and shopping lists. Pass exclude to drop recipes already used, and sortBy=random to shuffle. Others' private notes are never exposed.
//	@Tags			Recipes
//	@Produce		json
//	@Security		Bearer
//	@Param			status			query		string	false	"comma-separated statuses (draft, published, archived)"
//	@Param			difficulty		query		string	false	"comma-separated difficulties (easy, medium, hard)"
//	@Param			priceLevel		query		string	false	"comma-separated price levels (low, medium, high)"
//	@Param			course			query		string	false	"comma-separated courses (aperitif, starter, main, dessert, side, drink, breakfast, snack)"
//	@Param			diet			query		string	false	"comma-separated diets; a recipe must match ALL (vegan, vegetarian, pescatarian, meat, fish, seafood, gluten_free, dairy_free)"
//	@Param			nutriScore		query		string	false	"comma-separated nutri-scores (A-E)"
//	@Param			greenScore		query		string	false	"comma-separated green-scores (A-E)"
//	@Param			categoryIds		query		string	false	"comma-separated category reference ids"
//	@Param			tagIds			query		string	false	"comma-separated tag reference ids"
//	@Param			utensilIds		query		string	false	"comma-separated utensil ids"
//	@Param			cuisineId		query		string	false	"cuisine reference id"
//	@Param			maxPrepTime		query		integer	false	"maximum prep time in minutes"
//	@Param			maxTotalTime	query		integer	false	"maximum total time (prep+cook+rest) in minutes"
//	@Param			q				query		string	false	"free-text search (title, description)"
//	@Param			exclude			query		string	false	"comma-separated recipe ids to exclude (e.g. already added)"
//	@Param			sortBy			query		string	false	"sort field: createdAt, title, prepTimeMinutes, cookTimeMinutes, difficulty, status, course, random"
//	@Param			sortDir			query		string	false	"asc or desc"
//	@Param			limit			query		integer	false	"page size (default 25, max 200)"
//	@Param			offset			query		integer	false	"page offset"
//	@Success		200	{object}	recipes.ListResult		"page of accessible recipes"
//	@Failure		400	{object}	render.ErrorResponse	"Bad Request"
//	@Failure		401	{string}	string					"Unauthorized"
//	@Failure		500	{object}	render.ErrorResponse	"Internal Server Error"
//	@Router			/api/v1/user/recipes/accessible [get]
func ListAccessibleRecipes(w http.ResponseWriter, r *http.Request) {
	userID, ok := GetUserIDFromContext(r)
	if !ok {
		w.WriteHeader(http.StatusUnauthorized)
		return
	}

	filter, err := parseRecipeFilter(r)
	if err != nil {
		render.BadRequest(w, r, err)
		return
	}
	exclude, err := parseUUIDCSV(r.URL.Query().Get("exclude"))
	if err != nil {
		render.BadRequest(w, r, err)
		return
	}

	items, total, err := recipes.R().ListAccessibleRecipes(userID, filter, exclude)
	if err != nil {
		render.Error(w, r, err, "List accessible recipes")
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

// RandomRecipe godoc
//
//	@ID				RandomRecipe
//	@Summary		Draw a random accessible recipe
//	@Description	Returns one recipe drawn at random among all recipes the authenticated user can access (owned + shared). Honors the same filters as the accessible list plus exclude, so the randomizer can respect the current course/diet/time constraints and skip recipes already added. Returns 404 when no accessible recipe matches.
//	@Tags			Recipes
//	@Produce		json
//	@Security		Bearer
//	@Param			status			query		string	false	"comma-separated statuses (draft, published, archived)"
//	@Param			difficulty		query		string	false	"comma-separated difficulties (easy, medium, hard)"
//	@Param			priceLevel		query		string	false	"comma-separated price levels (low, medium, high)"
//	@Param			course			query		string	false	"comma-separated courses (aperitif, starter, main, dessert, side, drink, breakfast, snack)"
//	@Param			diet			query		string	false	"comma-separated diets; a recipe must match ALL"
//	@Param			nutriScore		query		string	false	"comma-separated nutri-scores (A-E)"
//	@Param			greenScore		query		string	false	"comma-separated green-scores (A-E)"
//	@Param			categoryIds		query		string	false	"comma-separated category reference ids"
//	@Param			tagIds			query		string	false	"comma-separated tag reference ids"
//	@Param			utensilIds		query		string	false	"comma-separated utensil ids"
//	@Param			cuisineId		query		string	false	"cuisine reference id"
//	@Param			maxPrepTime		query		integer	false	"maximum prep time in minutes"
//	@Param			maxTotalTime	query		integer	false	"maximum total time (prep+cook+rest) in minutes"
//	@Param			q				query		string	false	"free-text search (title, description)"
//	@Param			exclude			query		string	false	"comma-separated recipe ids to exclude (e.g. already added)"
//	@Success		200	{object}	recipes.RecipeWithRelations	"a random accessible recipe"
//	@Failure		400	{object}	render.ErrorResponse	"Bad Request"
//	@Failure		401	{string}	string					"Unauthorized"
//	@Failure		404	{string}	string					"Not Found / no accessible recipe"
//	@Failure		500	{object}	render.ErrorResponse	"Internal Server Error"
//	@Router			/api/v1/user/recipes/random [get]
func RandomRecipe(w http.ResponseWriter, r *http.Request) {
	userID, ok := GetUserIDFromContext(r)
	if !ok {
		w.WriteHeader(http.StatusUnauthorized)
		return
	}

	filter, err := parseRecipeFilter(r)
	if err != nil {
		render.BadRequest(w, r, err)
		return
	}
	exclude, err := parseUUIDCSV(r.URL.Query().Get("exclude"))
	if err != nil {
		render.BadRequest(w, r, err)
		return
	}
	// Draw a single row at random over the accessible scope.
	filter.SortBy = recipes.SortRandom
	filter.Limit = 1
	filter.Offset = 0

	items, _, err := recipes.R().ListAccessibleRecipes(userID, filter, exclude)
	if err != nil {
		render.Error(w, r, err, "Draw random recipe")
		return
	}
	if len(items) == 0 {
		w.WriteHeader(http.StatusNotFound)
		return
	}
	render.JSON(w, r, items[0])
}

// PatchRecipe godoc
//
//	@ID				PatchRecipe
//	@Summary		Partially update a recipe
//	@Description	Updates only the provided fields of a recipe. Collections (ingredients, utensils, steps, categories, tags) replace the whole set when present. Steps keep their id to preserve their images.
//	@Tags			Recipes
//	@Accept			json
//	@Produce		json
//	@Security		Bearer
//	@Param			id		path		string				true	"recipe id"	format(uuid)
//	@Param			request	body		recipes.RecipePatch	true	"partial recipe payload"
//	@Success		200		{object}	recipes.RecipeWithRelations	"updated recipe"
//	@Failure		400		{object}	render.ErrorResponse	"Bad Request"
//	@Failure		401		{string}	string					"Unauthorized"
//	@Failure		404		{string}	string					"Not Found"
//	@Failure		500		{object}	render.ErrorResponse	"Internal Server Error"
//	@Router			/api/v1/user/recipes/{id} [patch]
func PatchRecipe(w http.ResponseWriter, r *http.Request) {
	userID, ok := GetUserIDFromContext(r)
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

	if err := recipes.R().Patch(userID, id, patch); err != nil {
		if errors.Is(err, recipes.ErrNotFound) {
			w.WriteHeader(http.StatusNotFound)
			return
		}
		render.Error(w, r, err, "Patch recipe")
		return
	}

	updated, found, err := recipes.R().Get(userID, id)
	if err != nil || !found {
		render.Error(w, r, nil, "")
		return
	}
	render.JSON(w, r, updated)
}

// DeleteRecipe godoc
//
//	@ID				DeleteRecipe
//	@Summary		Delete a recipe
//	@Description	Soft-deletes one of the authenticated user's recipes.
//	@Tags			Recipes
//	@Security		Bearer
//	@Param			id	path	string	true	"recipe id"	format(uuid)
//	@Success		204
//	@Failure		401	{string}	string					"Unauthorized"
//	@Failure		404	{string}	string					"Not Found"
//	@Failure		500	{object}	render.ErrorResponse	"Internal Server Error"
//	@Router			/api/v1/user/recipes/{id} [delete]
func DeleteRecipe(w http.ResponseWriter, r *http.Request) {
	userID, ok := GetUserIDFromContext(r)
	if !ok {
		w.WriteHeader(http.StatusUnauthorized)
		return
	}
	id, ok := ParseParamUUID(w, r, "id")
	if !ok {
		return
	}

	if err := recipes.R().Delete(userID, id); err != nil {
		if errors.Is(err, recipes.ErrNotFound) {
			w.WriteHeader(http.StatusNotFound)
			return
		}
		render.Error(w, r, err, "Delete recipe")
		return
	}

	w.WriteHeader(http.StatusNoContent)
}

// GetRecipeVocabulary godoc
//
//	@ID				GetRecipeVocabulary
//	@Summary		Recipe vocabulary
//	@Description	Returns the controlled/suggested value lists a client needs to build recipe pickers and filters (statuses, difficulties, price levels, courses, diets, units, scores, reference kinds, image roles, sort fields). Courses and diets are closed vocabularies; units are locale-independent suggestions (the unit field itself stays free-form).
//	@Tags			Recipes
//	@Produce		json
//	@Security		Bearer
//	@Success		200	{object}	recipes.Vocabulary	"vocabulary"
//	@Failure		401	{string}	string				"Unauthorized"
//	@Router			/api/v1/user/recipes/vocabulary [get]
func GetRecipeVocabulary(w http.ResponseWriter, r *http.Request) {
	if _, ok := GetUserIDFromContext(r); !ok {
		w.WriteHeader(http.StatusUnauthorized)
		return
	}
	render.JSON(w, r, recipes.BuildVocabulary())
}

// GetRecipeStats godoc
//
//	@ID				GetRecipeStats
//	@Summary		Aggregated recipe statistics
//	@Description	Returns simple aggregates (count, average prep/cook/total time, average calories) over the filtered set. Accepts the same filters as the list endpoint (pagination/sort ignored).
//	@Tags			Recipes
//	@Produce		json
//	@Security		Bearer
//	@Param			status			query		string	false	"comma-separated statuses (draft, published, archived)"
//	@Param			difficulty		query		string	false	"comma-separated difficulties (easy, medium, hard)"
//	@Param			priceLevel		query		string	false	"comma-separated price levels (low, medium, high)"
//	@Param			course			query		string	false	"comma-separated courses (aperitif, starter, main, dessert, side, drink, breakfast, snack)"
//	@Param			diet			query		string	false	"comma-separated diets; a recipe must match ALL (vegan, vegetarian, pescatarian, meat, fish, seafood, gluten_free, dairy_free)"
//	@Param			nutriScore		query		string	false	"comma-separated nutri-scores (A-E)"
//	@Param			greenScore		query		string	false	"comma-separated green-scores (A-E)"
//	@Param			categoryIds		query		string	false	"comma-separated category reference ids"
//	@Param			tagIds			query		string	false	"comma-separated tag reference ids"
//	@Param			utensilIds		query		string	false	"comma-separated utensil ids"
//	@Param			cuisineId		query		string	false	"cuisine reference id"
//	@Param			maxPrepTime		query		integer	false	"maximum prep time in minutes"
//	@Param			maxTotalTime	query		integer	false	"maximum total time (prep+cook+rest) in minutes"
//	@Param			q				query		string	false	"free-text search (title, description, note)"
//	@Success		200	{object}	recipes.Stats			"aggregated stats"
//	@Failure		400	{object}	render.ErrorResponse	"Bad Request"
//	@Failure		401	{string}	string					"Unauthorized"
//	@Failure		500	{object}	render.ErrorResponse	"Internal Server Error"
//	@Router			/api/v1/user/recipes/stats [get]
func GetRecipeStats(w http.ResponseWriter, r *http.Request) {
	userID, ok := GetUserIDFromContext(r)
	if !ok {
		w.WriteHeader(http.StatusUnauthorized)
		return
	}

	filter, err := parseRecipeFilter(r)
	if err != nil {
		render.BadRequest(w, r, err)
		return
	}

	stats, err := recipes.R().Stats(userID, filter)
	if err != nil {
		render.Error(w, r, err, "Recipe stats")
		return
	}
	render.JSON(w, r, stats)
}

// parseRecipeFilter builds a ListFilter from the request query string.
func parseRecipeFilter(r *http.Request) (recipes.ListFilter, error) {
	q := r.URL.Query()
	var f recipes.ListFilter

	f.Statuses = splitCSV(q.Get("status"))
	f.Difficulties = splitCSV(q.Get("difficulty"))
	f.PriceLevels = splitCSV(q.Get("priceLevel"))
	f.Courses = splitCSV(q.Get("course"))
	f.Diets = splitCSV(q.Get("diet"))
	f.NutriScores = splitCSV(q.Get("nutriScore"))
	f.GreenScores = splitCSV(q.Get("greenScore"))

	var err error
	if f.CategoryIDs, err = parseUUIDCSV(q.Get("categoryIds")); err != nil {
		return f, err
	}
	if f.TagIDs, err = parseUUIDCSV(q.Get("tagIds")); err != nil {
		return f, err
	}
	if f.UtensilIDs, err = parseUUIDCSV(q.Get("utensilIds")); err != nil {
		return f, err
	}
	if f.CuisineID, err = parseOptUUID(q.Get("cuisineId")); err != nil {
		return f, err
	}
	if f.MaxPrepTime, err = parseOptInt(q.Get("maxPrepTime")); err != nil {
		return f, err
	}
	if f.MaxTotalTime, err = parseOptInt(q.Get("maxTotalTime")); err != nil {
		return f, err
	}

	f.Search = q.Get("q")
	f.SortBy = q.Get("sortBy")
	f.SortDir = q.Get("sortDir")

	if v := q.Get("limit"); v != "" {
		n, perr := strconv.ParseUint(v, 10, 64)
		if perr != nil {
			return f, errors.New("invalid limit")
		}
		f.Limit = n
	}
	if v := q.Get("offset"); v != "" {
		n, perr := strconv.ParseUint(v, 10, 64)
		if perr != nil {
			return f, errors.New("invalid offset")
		}
		f.Offset = n
	}

	return f, nil
}

// splitCSV splits a comma-separated value into trimmed, non-empty tokens.
func splitCSV(raw string) []string {
	if raw == "" {
		return nil
	}
	parts := strings.Split(raw, ",")
	out := make([]string, 0, len(parts))
	for _, p := range parts {
		if p = strings.TrimSpace(p); p != "" {
			out = append(out, p)
		}
	}
	return out
}

func parseUUIDCSV(raw string) ([]uuid.UUID, error) {
	if raw == "" {
		return nil, nil
	}
	parts := strings.Split(raw, ",")
	ids := make([]uuid.UUID, 0, len(parts))
	for _, p := range parts {
		p = strings.TrimSpace(p)
		if p == "" {
			continue
		}
		id, err := uuid.Parse(p)
		if err != nil {
			return nil, errors.New("invalid uuid: " + p)
		}
		ids = append(ids, id)
	}
	return ids, nil
}

func parseOptUUID(raw string) (*uuid.UUID, error) {
	if raw == "" {
		return nil, nil
	}
	id, err := uuid.Parse(raw)
	if err != nil {
		return nil, errors.New("invalid uuid: " + raw)
	}
	return &id, nil
}

func parseOptInt(raw string) (*int, error) {
	if raw == "" {
		return nil, nil
	}
	n, err := strconv.Atoi(raw)
	if err != nil {
		return nil, errors.New("invalid number: " + raw)
	}
	return &n, nil
}
