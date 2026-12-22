package handlers

import (
	"errors"
	"net/http"

	"github.com/Zapharaos/flav/backend/internal/handlers/render"
	"github.com/Zapharaos/flav/backend/internal/planning"
	"github.com/Zapharaos/flav/backend/internal/recipes"
)

// MarkRecipeCooked godoc
//
//	@ID				MarkRecipeCooked
//	@Summary		Record that you just cooked a recipe
//	@Description	Records that the authenticated user cooked an accessible recipe now, without going through a meal plan. Feeds the suggestions, which prefer recipes not cooked recently.
//	@Tags			Recipes
//	@Security		Bearer
//	@Param			id	path	string	true	"recipe id"	format(uuid)
//	@Success		204
//	@Failure		401	{string}	string					"Unauthorized"
//	@Failure		404	{string}	string					"Not Found"
//	@Failure		500	{object}	render.ErrorResponse	"Internal Server Error"
//	@Router			/api/v1/user/recipes/{id}/cooked [put]
func MarkRecipeCooked(w http.ResponseWriter, r *http.Request) {
	userID, ok := GetUserIDFromContext(r)
	if !ok {
		w.WriteHeader(http.StatusUnauthorized)
		return
	}
	recipeID, ok := ParseParamUUID(w, r, "id")
	if !ok {
		return
	}

	if err := planning.R().MarkRecipeCooked(userID, recipeID); err != nil {
		if errors.Is(err, recipes.ErrNotFound) {
			w.WriteHeader(http.StatusNotFound)
			return
		}
		render.Error(w, r, err, "Mark recipe cooked")
		return
	}
	w.WriteHeader(http.StatusNoContent)
}
