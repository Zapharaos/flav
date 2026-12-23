package handlers

import (
	"encoding/json"
	"errors"
	"net/http"
	"strings"

	"github.com/Zapharaos/flav/backend/internal/handlers/render"
	"github.com/Zapharaos/flav/backend/internal/recipeimport"
)

// importRecipeRequest is the web page to read a recipe from.
type importRecipeRequest struct {
	URL string `json:"url"`
}

// ImportRecipe godoc
//
//	@ID				ImportRecipe
//	@Summary		Read a recipe from a web page
//	@Description	Reads the schema.org recipe published by a web page, with its picture (base64). Nothing is saved: create the recipe once the user has reviewed it. Private network addresses are refused.
//	@Tags			Recipes
//	@Accept			json
//	@Produce		json
//	@Security		Bearer
//	@Param			page	body		handlers.importRecipeRequest	true	"page to read"
//	@Success		200		{object}	recipeimport.Result				"recipe to review"
//	@Failure		400		{object}	render.ErrorResponse			"Bad Request"
//	@Failure		401		{string}	string							"Unauthorized"
//	@Failure		422		{object}	render.ErrorResponse			"The page cannot be read or has no recipe"
//	@Failure		429		{string}	string							"Too Many Requests"
//	@Failure		500		{object}	render.ErrorResponse			"Internal Server Error"
//	@Router			/api/v1/user/recipes/import [post]
func ImportRecipe(w http.ResponseWriter, r *http.Request) {
	var req importRecipeRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		render.BadRequest(w, r, err)
		return
	}
	res, err := recipeimport.FromURL(r.Context(), strings.TrimSpace(req.URL))
	switch {
	case errors.Is(err, recipeimport.ErrLinkInvalid):
		render.BadRequest(w, r, err)
	case errors.Is(err, recipeimport.ErrUnreachable), errors.Is(err, recipeimport.ErrNoRecipe):
		render.UnprocessableEntity(w, r, err)
	case err != nil:
		render.Error(w, r, err, "Import recipe")
	default:
		render.JSON(w, r, res)
	}
}
