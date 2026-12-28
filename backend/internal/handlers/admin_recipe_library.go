package handlers

import (
	"encoding/json"
	"errors"
	"net/http"
	"strings"

	"github.com/Zapharaos/flav/backend/internal/handlers/render"
	"github.com/Zapharaos/flav/backend/internal/imagesvc"
	"github.com/Zapharaos/flav/backend/internal/recipes"
	"github.com/Zapharaos/flav/backend/internal/storage"
	"github.com/Zapharaos/flav/backend/internal/utils"
	"go.uber.org/zap"
)

// --- Ingredients (admin) -----------------------------------------------------

// UpdateIngredient godoc
//
//	@ID				UpdateIngredient
//	@Summary		Rename a shared ingredient
//	@Description	Renames an ingredient in the shared library. (Permission: <b>admin.ingredients.update</b>)
//	@Tags			Ingredients
//	@Accept			json
//	@Produce		json
//	@Security		Bearer
//	@Param			id		path		string				true	"ingredient id"	format(uuid)
//	@Param			request	body		handlers.nameInput	true	"ingredient payload (name)"
//	@Success		200		{object}	recipes.Ingredient		"updated ingredient"
//	@Failure		400		{object}	render.ErrorResponse	"Bad Request"
//	@Failure		403		{string}	string					"Forbidden"
//	@Failure		404		{string}	string					"Not Found"
//	@Failure		409		{object}	render.ErrorResponse	"Conflict"
//	@Failure		500		{object}	render.ErrorResponse	"Internal Server Error"
//	@Router			/api/v1/admin/ingredients/{id} [put]
func UpdateIngredient(w http.ResponseWriter, r *http.Request) {
	id, ok := ParseParamUUID(w, r, "id")
	if !ok {
		return
	}
	if !CheckPermission(w, r, "admin.ingredients.update") {
		return
	}

	var in nameInput
	if err := json.NewDecoder(r.Body).Decode(&in); err != nil {
		render.BadRequest(w, r, nil)
		return
	}
	if in.Name = strings.TrimSpace(in.Name); in.Name == "" {
		render.BadRequest(w, r, recipes.ErrIngredientNameRequired)
		return
	}

	if err := recipes.R().UpdateIngredient(id, in.Name); err != nil {
		switch {
		case errors.Is(err, recipes.ErrIngredientNotFound):
			w.WriteHeader(http.StatusNotFound)
		case utils.UniqueViolation(err) != nil:
			render.Conflict(w, r, errors.New("an ingredient with this name already exists"))
		default:
			render.Error(w, r, err, "Update ingredient")
		}
		return
	}

	ing, _, err := recipes.R().GetIngredient(id)
	if err != nil {
		render.Error(w, r, err, "Load ingredient")
		return
	}
	render.JSON(w, r, ing)
}

// DeleteIngredient godoc
//
//	@ID				DeleteIngredient
//	@Summary		Delete a shared ingredient
//	@Description	Deletes an ingredient from the shared library. Fails if it is still used by a recipe. (Permission: <b>admin.ingredients.delete</b>)
//	@Tags			Ingredients
//	@Security		Bearer
//	@Param			id	path	string	true	"ingredient id"	format(uuid)
//	@Success		204
//	@Failure		403	{string}	string					"Forbidden"
//	@Failure		404	{string}	string					"Not Found"
//	@Failure		409	{object}	render.ErrorResponse	"Conflict"
//	@Failure		500	{object}	render.ErrorResponse	"Internal Server Error"
//	@Router			/api/v1/admin/ingredients/{id} [delete]
func DeleteIngredient(w http.ResponseWriter, r *http.Request) {
	id, ok := ParseParamUUID(w, r, "id")
	if !ok {
		return
	}
	if !CheckPermission(w, r, "admin.ingredients.delete") {
		return
	}

	if err := recipes.R().DeleteIngredient(id); err != nil {
		switch {
		case errors.Is(err, recipes.ErrIngredientNotFound):
			w.WriteHeader(http.StatusNotFound)
		case utils.ForeignKeyViolation(err) != nil:
			render.Conflict(w, r, errors.New("ingredient is still used by one or more recipes"))
		default:
			render.Error(w, r, err, "Delete ingredient")
		}
		return
	}

	w.WriteHeader(http.StatusNoContent)
}

// UploadIngredientImage godoc
//
//	@ID				UploadIngredientImage
//	@Summary		Upload a shared ingredient image
//	@Description	Attaches an image to a shared ingredient. Multipart form: "file". (Permission: <b>admin.ingredients.update</b>)
//	@Tags			Ingredients, Images
//	@Accept			mpfd
//	@Produce		json
//	@Security		Bearer
//	@Param			id		path		string	true	"ingredient id"	format(uuid)
//	@Param			file	formData	file	true	"image to upload"
//	@Success		200	{object}	recipes.IngredientImage	"created image"
//	@Failure		400	{object}	render.ErrorResponse	"Bad Request"
//	@Failure		403	{string}	string					"Forbidden"
//	@Failure		404	{string}	string					"Not Found"
//	@Failure		413	{object}	render.ErrorResponse	"Payload Too Large"
//	@Failure		500	{object}	render.ErrorResponse	"Internal Server Error"
//	@Router			/api/v1/admin/ingredients/{id}/images [post]
func UploadIngredientImage(w http.ResponseWriter, r *http.Request) {
	userID, ok := GetUserIDFromContext(r)
	if !ok {
		w.WriteHeader(http.StatusUnauthorized)
		return
	}
	ingredientID, ok := ParseParamUUID(w, r, "id")
	if !ok {
		return
	}
	if !CheckPermission(w, r, "admin.ingredients.update") {
		return
	}

	maxBytes := imagesvc.MaxImageBytes()
	r.Body = http.MaxBytesReader(w, r.Body, maxBytes)
	if err := r.ParseMultipartForm(maxBytes); err != nil {
		render.BadRequest(w, r, errors.New("file too large or invalid multipart form"))
		return
	}

	file, header, err := r.FormFile("file")
	if err != nil {
		render.BadRequest(w, r, errors.New("missing file field"))
		return
	}
	defer file.Close()

	img, err := imagesvc.UploadIngredientImage(userID, ingredientID, header.Filename, header.Header.Get("Content-Type"), file)
	if err != nil {
		switch {
		case errors.Is(err, recipes.ErrIngredientNotFound):
			w.WriteHeader(http.StatusNotFound)
		case errors.Is(err, recipes.ErrMIMENotAllowed):
			render.UnsupportedMediaType(w, r, err, "MIME_NOT_ALLOWED")
		case errors.Is(err, imagesvc.ErrStorageUnavailable):
			render.Error(w, r, err, "")
		default:
			render.Error(w, r, err, "Upload ingredient image")
		}
		return
	}

	render.JSON(w, r, img)
}

// DeleteIngredientImage godoc
//
//	@ID				DeleteIngredientImage
//	@Summary		Delete a shared ingredient image
//	@Description	Deletes an image from a shared ingredient (metadata and stored file). (Permission: <b>admin.ingredients.update</b>)
//	@Tags			Ingredients, Images
//	@Security		Bearer
//	@Param			id		path	string	true	"ingredient id"	format(uuid)
//	@Param			imageId	path	string	true	"image id"		format(uuid)
//	@Success		204
//	@Failure		403	{string}	string					"Forbidden"
//	@Failure		404	{string}	string					"Not Found"
//	@Failure		500	{object}	render.ErrorResponse	"Internal Server Error"
//	@Router			/api/v1/admin/ingredients/{id}/images/{imageId} [delete]
func DeleteIngredientImage(w http.ResponseWriter, r *http.Request) {
	if _, ok := ParseParamUUID(w, r, "id"); !ok {
		return
	}
	imageID, ok := ParseParamUUID(w, r, "imageId")
	if !ok {
		return
	}
	if !CheckPermission(w, r, "admin.ingredients.update") {
		return
	}

	img, err := recipes.R().DeleteIngredientImage(imageID)
	if err != nil {
		if errors.Is(err, recipes.ErrImageNotFound) {
			w.WriteHeader(http.StatusNotFound)
			return
		}
		render.Error(w, r, err, "Delete ingredient image")
		return
	}

	if storage.R() != nil {
		if delErr := imagesvc.DeleteBlob(img.StorageKey); delErr != nil {
			zap.L().Warn("Failed to delete ingredient image blob", zap.String("key", img.StorageKey), zap.Error(delErr))
		}
	}

	w.WriteHeader(http.StatusNoContent)
}

// --- Utensils (admin) --------------------------------------------------------

// UpdateUtensil godoc
//
//	@ID				UpdateUtensil
//	@Summary		Rename a shared utensil
//	@Description	Renames a utensil in the shared library. (Permission: <b>admin.utensils.update</b>)
//	@Tags			Utensils
//	@Accept			json
//	@Produce		json
//	@Security		Bearer
//	@Param			id		path		string				true	"utensil id"	format(uuid)
//	@Param			request	body		handlers.nameInput	true	"utensil payload (name)"
//	@Success		200		{object}	recipes.Utensil			"updated utensil"
//	@Failure		400		{object}	render.ErrorResponse	"Bad Request"
//	@Failure		403		{string}	string					"Forbidden"
//	@Failure		404		{string}	string					"Not Found"
//	@Failure		409		{object}	render.ErrorResponse	"Conflict"
//	@Failure		500		{object}	render.ErrorResponse	"Internal Server Error"
//	@Router			/api/v1/admin/utensils/{id} [put]
func UpdateUtensil(w http.ResponseWriter, r *http.Request) {
	id, ok := ParseParamUUID(w, r, "id")
	if !ok {
		return
	}
	if !CheckPermission(w, r, "admin.utensils.update") {
		return
	}

	var in nameInput
	if err := json.NewDecoder(r.Body).Decode(&in); err != nil {
		render.BadRequest(w, r, nil)
		return
	}
	if in.Name = strings.TrimSpace(in.Name); in.Name == "" {
		render.BadRequest(w, r, recipes.ErrUtensilNameRequired)
		return
	}

	if err := recipes.R().UpdateUtensil(id, in.Name); err != nil {
		switch {
		case errors.Is(err, recipes.ErrUtensilNotFound):
			w.WriteHeader(http.StatusNotFound)
		case utils.UniqueViolation(err) != nil:
			render.Conflict(w, r, errors.New("a utensil with this name already exists"))
		default:
			render.Error(w, r, err, "Update utensil")
		}
		return
	}

	ut, _, err := recipes.R().GetUtensil(id)
	if err != nil {
		render.Error(w, r, err, "Load utensil")
		return
	}
	render.JSON(w, r, ut)
}

// DeleteUtensil godoc
//
//	@ID				DeleteUtensil
//	@Summary		Delete a shared utensil
//	@Description	Deletes a utensil from the shared library. Links from recipes are removed. (Permission: <b>admin.utensils.delete</b>)
//	@Tags			Utensils
//	@Security		Bearer
//	@Param			id	path	string	true	"utensil id"	format(uuid)
//	@Success		204
//	@Failure		403	{string}	string					"Forbidden"
//	@Failure		404	{string}	string					"Not Found"
//	@Failure		500	{object}	render.ErrorResponse	"Internal Server Error"
//	@Router			/api/v1/admin/utensils/{id} [delete]
func DeleteUtensil(w http.ResponseWriter, r *http.Request) {
	id, ok := ParseParamUUID(w, r, "id")
	if !ok {
		return
	}
	if !CheckPermission(w, r, "admin.utensils.delete") {
		return
	}

	if err := recipes.R().DeleteUtensil(id); err != nil {
		if errors.Is(err, recipes.ErrUtensilNotFound) {
			w.WriteHeader(http.StatusNotFound)
			return
		}
		render.Error(w, r, err, "Delete utensil")
		return
	}

	w.WriteHeader(http.StatusNoContent)
}

// UploadUtensilImage godoc
//
//	@ID				UploadUtensilImage
//	@Summary		Upload a shared utensil image
//	@Description	Attaches an image to a shared utensil. Multipart form: "file". (Permission: <b>admin.utensils.update</b>)
//	@Tags			Utensils, Images
//	@Accept			mpfd
//	@Produce		json
//	@Security		Bearer
//	@Param			id		path		string	true	"utensil id"	format(uuid)
//	@Param			file	formData	file	true	"image to upload"
//	@Success		200	{object}	recipes.UtensilImage	"created image"
//	@Failure		400	{object}	render.ErrorResponse	"Bad Request"
//	@Failure		403	{string}	string					"Forbidden"
//	@Failure		404	{string}	string					"Not Found"
//	@Failure		413	{object}	render.ErrorResponse	"Payload Too Large"
//	@Failure		500	{object}	render.ErrorResponse	"Internal Server Error"
//	@Router			/api/v1/admin/utensils/{id}/images [post]
func UploadUtensilImage(w http.ResponseWriter, r *http.Request) {
	userID, ok := GetUserIDFromContext(r)
	if !ok {
		w.WriteHeader(http.StatusUnauthorized)
		return
	}
	utensilID, ok := ParseParamUUID(w, r, "id")
	if !ok {
		return
	}
	if !CheckPermission(w, r, "admin.utensils.update") {
		return
	}

	maxBytes := imagesvc.MaxImageBytes()
	r.Body = http.MaxBytesReader(w, r.Body, maxBytes)
	if err := r.ParseMultipartForm(maxBytes); err != nil {
		render.BadRequest(w, r, errors.New("file too large or invalid multipart form"))
		return
	}

	file, header, err := r.FormFile("file")
	if err != nil {
		render.BadRequest(w, r, errors.New("missing file field"))
		return
	}
	defer file.Close()

	img, err := imagesvc.UploadUtensilImage(userID, utensilID, header.Filename, header.Header.Get("Content-Type"), file)
	if err != nil {
		switch {
		case errors.Is(err, recipes.ErrUtensilNotFound):
			w.WriteHeader(http.StatusNotFound)
		case errors.Is(err, recipes.ErrMIMENotAllowed):
			render.UnsupportedMediaType(w, r, err, "MIME_NOT_ALLOWED")
		case errors.Is(err, imagesvc.ErrStorageUnavailable):
			render.Error(w, r, err, "")
		default:
			render.Error(w, r, err, "Upload utensil image")
		}
		return
	}

	render.JSON(w, r, img)
}

// DeleteUtensilImage godoc
//
//	@ID				DeleteUtensilImage
//	@Summary		Delete a shared utensil image
//	@Description	Deletes an image from a shared utensil (metadata and stored file). (Permission: <b>admin.utensils.update</b>)
//	@Tags			Utensils, Images
//	@Security		Bearer
//	@Param			id		path	string	true	"utensil id"	format(uuid)
//	@Param			imageId	path	string	true	"image id"		format(uuid)
//	@Success		204
//	@Failure		403	{string}	string					"Forbidden"
//	@Failure		404	{string}	string					"Not Found"
//	@Failure		500	{object}	render.ErrorResponse	"Internal Server Error"
//	@Router			/api/v1/admin/utensils/{id}/images/{imageId} [delete]
func DeleteUtensilImage(w http.ResponseWriter, r *http.Request) {
	if _, ok := ParseParamUUID(w, r, "id"); !ok {
		return
	}
	imageID, ok := ParseParamUUID(w, r, "imageId")
	if !ok {
		return
	}
	if !CheckPermission(w, r, "admin.utensils.update") {
		return
	}

	img, err := recipes.R().DeleteUtensilImage(imageID)
	if err != nil {
		if errors.Is(err, recipes.ErrUtensilImageNotFound) {
			w.WriteHeader(http.StatusNotFound)
			return
		}
		render.Error(w, r, err, "Delete utensil image")
		return
	}

	if storage.R() != nil {
		if delErr := imagesvc.DeleteBlob(img.StorageKey); delErr != nil {
			zap.L().Warn("Failed to delete utensil image blob", zap.String("key", img.StorageKey), zap.Error(delErr))
		}
	}

	w.WriteHeader(http.StatusNoContent)
}
