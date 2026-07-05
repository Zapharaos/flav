package handlers

import (
	"encoding/json"
	"errors"
	"net/http"
	"strings"

	"github.com/Zapharaos/flav-backend/internal/handlers/render"
	"github.com/Zapharaos/flav-backend/internal/recipes"
	"github.com/Zapharaos/flav-backend/internal/utils"
)

// ListUtensils godoc
//
//	@ID				ListUtensils
//	@Summary		List utensils (shared library)
//	@Description	Lists utensils from the shared, app-level library. Optional case-insensitive name search.
//	@Tags			Utensils
//	@Produce		json
//	@Security		Bearer
//	@Param			q		query		string	false	"case-insensitive name search"
//	@Param			limit	query		integer	false	"max results (default/max 200)"
//	@Success		200	{array}		recipes.Utensil			"utensils"
//	@Failure		401	{string}	string					"Unauthorized"
//	@Failure		500	{object}	render.ErrorResponse	"Internal Server Error"
//	@Router			/api/v1/user/utensils [get]
func ListUtensils(w http.ResponseWriter, r *http.Request) {
	if _, ok := GetUserIDFromContext(r); !ok {
		w.WriteHeader(http.StatusUnauthorized)
		return
	}
	search, limit := parseSearchLimit(r)

	items, err := recipes.R().ListUtensils(search, limit)
	if err != nil {
		render.Error(w, r, err, "List utensils")
		return
	}
	render.JSON(w, r, items)
}

// CreateUtensil godoc
//
//	@ID				CreateUtensil
//	@Summary		Add a utensil to the shared library
//	@Description	Adds a new utensil to the shared, app-level library. Any authenticated user may add utensils; only admins may edit or delete them.
//	@Tags			Utensils
//	@Accept			json
//	@Produce		json
//	@Security		Bearer
//	@Param			request	body		handlers.nameInput	true	"utensil payload (name)"
//	@Success		200		{object}	recipes.Utensil			"created utensil"
//	@Failure		400		{object}	render.ErrorResponse	"Bad Request"
//	@Failure		401		{string}	string					"Unauthorized"
//	@Failure		409		{object}	render.ErrorResponse	"Conflict"
//	@Failure		500		{object}	render.ErrorResponse	"Internal Server Error"
//	@Router			/api/v1/user/utensils [post]
func CreateUtensil(w http.ResponseWriter, r *http.Request) {
	userID, ok := GetUserIDFromContext(r)
	if !ok {
		w.WriteHeader(http.StatusUnauthorized)
		return
	}

	var in nameInput
	if err := json.NewDecoder(r.Body).Decode(&in); err != nil {
		render.BadRequest(w, r, nil)
		return
	}
	in.Name = strings.TrimSpace(in.Name)
	if in.Name == "" {
		render.BadRequest(w, r, recipes.ErrUtensilNameRequired)
		return
	}

	id, err := recipes.R().CreateUtensil(userID, in.Name)
	if err != nil {
		if utils.UniqueViolation(err) != nil {
			render.Conflict(w, r, errors.New("a utensil with this name already exists"))
			return
		}
		render.Error(w, r, err, "Create utensil")
		return
	}

	ut, _, err := recipes.R().GetUtensil(id)
	if err != nil {
		render.Error(w, r, err, "Load utensil")
		return
	}
	render.JSON(w, r, ut)
}
