package handlers

import (
	"errors"
	"net/http"

	"github.com/Zapharaos/flav-backend/internal/handlers/render"
	"github.com/Zapharaos/flav-backend/internal/imagesvc"
	"github.com/Zapharaos/flav-backend/internal/recipes"
	"github.com/Zapharaos/flav-backend/internal/storage"
	"github.com/google/uuid"
	"github.com/spf13/viper"
	"go.uber.org/zap"
)

// defaultMaxUploadMB is used when storage.max_upload_mb is unset.
const defaultMaxUploadMB = 10

// maxUploadBytes returns the configured per-file upload limit in bytes.
func maxUploadBytes() int64 {
	mb := viper.GetInt64("storage.max_upload_mb")
	if mb <= 0 {
		mb = defaultMaxUploadMB
	}
	return mb << 20
}

// UploadRecipeImage godoc
//
//	@ID				UploadRecipeImage
//	@Summary		Upload a recipe image
//	@Description	Uploads an image for one of the authenticated user's recipes. Multipart form: "file" (the image), optional "role" (cover, gallery, step) and optional "stepId" when role=step.
//	@Tags			Recipes, Images
//	@Accept			mpfd
//	@Produce		json
//	@Security		Bearer
//	@Param			id		path		string	true	"recipe id"	format(uuid)
//	@Param			role	formData	string	false	"image role"	Enums(cover, gallery, step)
//	@Param			stepId	formData	string	false	"step id (required when role=step)"	format(uuid)
//	@Param			file	formData	file	true	"image to upload"
//	@Success		200	{object}	recipes.RecipeImage		"created image"
//	@Failure		400	{object}	render.ErrorResponse	"Bad Request"
//	@Failure		401	{string}	string					"Unauthorized"
//	@Failure		404	{string}	string					"Not Found"
//	@Failure		413	{object}	render.ErrorResponse	"Payload Too Large"
//	@Failure		500	{object}	render.ErrorResponse	"Internal Server Error"
//	@Router			/api/v1/user/recipes/{id}/images [post]
func UploadRecipeImage(w http.ResponseWriter, r *http.Request) {
	userID, ok := GetUserIDFromContext(r)
	if !ok {
		w.WriteHeader(http.StatusUnauthorized)
		return
	}
	recipeID, ok := ParseParamUUID(w, r, "id")
	if !ok {
		return
	}

	maxBytes := maxUploadBytes()
	r.Body = http.MaxBytesReader(w, r.Body, maxBytes)
	if err := r.ParseMultipartForm(maxBytes); err != nil {
		render.BadRequest(w, r, errors.New("file too large or invalid multipart form"))
		return
	}

	role := r.FormValue("role")
	if role == "" {
		role = recipes.ImageGallery
	}
	if !recipes.IsValidImageRole(role) {
		render.BadRequest(w, r, errors.New("invalid image role"))
		return
	}

	var stepID *uuid.UUID
	if raw := r.FormValue("stepId"); raw != "" {
		id, err := uuid.Parse(raw)
		if err != nil {
			render.BadRequest(w, r, errors.New("invalid stepId"))
			return
		}
		stepID = &id
	}
	if role == recipes.ImageStep && stepID == nil {
		render.BadRequest(w, r, errors.New("stepId is required when role=step"))
		return
	}

	file, header, err := r.FormFile("file")
	if err != nil {
		render.BadRequest(w, r, errors.New("missing file field"))
		return
	}
	defer file.Close()

	img, err := imagesvc.UploadRecipeImage(userID, recipeID, stepID, role, header.Filename, header.Header.Get("Content-Type"), file)
	if err != nil {
		switch {
		case errors.Is(err, recipes.ErrNotFound):
			w.WriteHeader(http.StatusNotFound)
		case errors.Is(err, imagesvc.ErrStorageUnavailable):
			render.Error(w, r, err, "")
		default:
			render.Error(w, r, err, "Upload recipe image")
		}
		return
	}

	render.JSON(w, r, img)
}

// ListRecipeImages godoc
//
//	@ID				ListRecipeImages
//	@Summary		List recipe images
//	@Description	Lists the images of one of the authenticated user's recipes.
//	@Tags			Recipes, Images
//	@Produce		json
//	@Security		Bearer
//	@Param			id	path		string	true	"recipe id"	format(uuid)
//	@Success		200	{array}		recipes.RecipeImage		"images"
//	@Failure		401	{string}	string					"Unauthorized"
//	@Failure		500	{object}	render.ErrorResponse	"Internal Server Error"
//	@Router			/api/v1/user/recipes/{id}/images [get]
func ListRecipeImages(w http.ResponseWriter, r *http.Request) {
	userID, ok := GetUserIDFromContext(r)
	if !ok {
		w.WriteHeader(http.StatusUnauthorized)
		return
	}
	recipeID, ok := ParseParamUUID(w, r, "id")
	if !ok {
		return
	}

	images, err := recipes.R().ListRecipeImages(userID, recipeID)
	if err != nil {
		render.Error(w, r, err, "List recipe images")
		return
	}
	render.JSON(w, r, images)
}

// DownloadRecipeImage godoc
//
//	@ID				DownloadRecipeImage
//	@Summary		Download a recipe image
//	@Description	Streams the bytes of one of the authenticated user's recipe images.
//	@Tags			Recipes, Images
//	@Produce		octet-stream
//	@Security		Bearer
//	@Param			id		path	string	true	"recipe id"		format(uuid)
//	@Param			imageId	path	string	true	"image id"		format(uuid)
//	@Success		200	{file}		binary					"file"
//	@Failure		401	{string}	string					"Unauthorized"
//	@Failure		404	{string}	string					"Not Found"
//	@Failure		500	{object}	render.ErrorResponse	"Internal Server Error"
//	@Router			/api/v1/user/recipes/{id}/images/{imageId} [get]
func DownloadRecipeImage(w http.ResponseWriter, r *http.Request) {
	userID, ok := GetUserIDFromContext(r)
	if !ok {
		w.WriteHeader(http.StatusUnauthorized)
		return
	}
	recipeID, ok := ParseParamUUID(w, r, "id")
	if !ok {
		return
	}
	imageID, ok := ParseParamUUID(w, r, "imageId")
	if !ok {
		return
	}

	img, rc, err := imagesvc.OpenRecipeImage(userID, imageID)
	if err != nil {
		if errors.Is(err, recipes.ErrRecipeImageNotFound) {
			w.WriteHeader(http.StatusNotFound)
			return
		}
		render.Error(w, r, err, "Open recipe image")
		return
	}
	defer rc.Close()

	// Guard against cross-recipe access via a mismatched path id.
	if img.RecipeID != recipeID {
		w.WriteHeader(http.StatusNotFound)
		return
	}

	render.StreamReader(w, r, rc, img.FileName, img.MimeType, img.SizeBytes)
}

// DeleteRecipeImage godoc
//
//	@ID				DeleteRecipeImage
//	@Summary		Delete a recipe image
//	@Description	Deletes one of the authenticated user's recipe images (metadata and stored file).
//	@Tags			Recipes, Images
//	@Security		Bearer
//	@Param			id		path	string	true	"recipe id"		format(uuid)
//	@Param			imageId	path	string	true	"image id"		format(uuid)
//	@Success		204
//	@Failure		401	{string}	string					"Unauthorized"
//	@Failure		404	{string}	string					"Not Found"
//	@Failure		500	{object}	render.ErrorResponse	"Internal Server Error"
//	@Router			/api/v1/user/recipes/{id}/images/{imageId} [delete]
func DeleteRecipeImage(w http.ResponseWriter, r *http.Request) {
	userID, ok := GetUserIDFromContext(r)
	if !ok {
		w.WriteHeader(http.StatusUnauthorized)
		return
	}
	if _, ok := ParseParamUUID(w, r, "id"); !ok {
		return
	}
	imageID, ok := ParseParamUUID(w, r, "imageId")
	if !ok {
		return
	}

	img, err := recipes.R().DeleteRecipeImage(userID, imageID)
	if err != nil {
		if errors.Is(err, recipes.ErrRecipeImageNotFound) {
			w.WriteHeader(http.StatusNotFound)
			return
		}
		render.Error(w, r, err, "Delete recipe image")
		return
	}

	if storage.R() != nil {
		if delErr := storage.R().Delete(img.StorageKey); delErr != nil {
			zap.L().Warn("Failed to delete recipe image blob", zap.String("key", img.StorageKey), zap.Error(delErr))
		}
	}

	w.WriteHeader(http.StatusNoContent)
}
