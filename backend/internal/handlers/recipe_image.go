package handlers

import (
	"encoding/json"
	"errors"
	"net/http"
	"strconv"
	"time"

	"github.com/Zapharaos/flav/backend/internal/handlers/render"
	"github.com/Zapharaos/flav/backend/internal/imagesvc"
	"github.com/Zapharaos/flav/backend/internal/recipes"
	"github.com/Zapharaos/flav/backend/internal/storage"
	"github.com/google/uuid"
	"go.uber.org/zap"
)

// maxUploadBodyBytes returns the body size cap for the multipart upload.
// It uses the larger of the image and video limits so that the correct
// per-type check can run inside imagesvc after MIME detection.
func maxUploadBodyBytes() int64 {
	img := imagesvc.MaxImageBytes()
	vid := imagesvc.MaxVideoBytes()
	if vid > img {
		return vid
	}
	return img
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

	maxBytes := maxUploadBodyBytes()
	r.Body = http.MaxBytesReader(w, r.Body, maxBytes)
	// Beyond 8 MB, a video goes to a temporary file instead of the memory.
	if err := r.ParseMultipartForm(8 << 20); err != nil {
		render.TooLarge(w, r, errors.New("file too large or invalid multipart form"), "FILE_TOO_LARGE")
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
		case errors.Is(err, recipes.ErrMIMENotAllowed):
			render.UnsupportedMediaType(w, r, err, "MIME_NOT_ALLOWED")
		case errors.Is(err, recipes.ErrFileTooLarge):
			render.TooLarge(w, r, err, "FILE_TOO_LARGE")
		case errors.Is(err, recipes.ErrCountExceeded):
			render.LimitExceeded(w, r, err, "COUNT_EXCEEDED")
		case errors.Is(err, recipes.ErrQuotaExceeded):
			render.LimitExceeded(w, r, err, "QUOTA_EXCEEDED")
		default:
			render.Error(w, r, err, "Upload recipe image")
		}
		return
	}

	render.JSON(w, r, img)
}

// PatchRecipeImage godoc
//
//	@ID				PatchRecipeImage
//	@Summary		Patch a recipe image
//	@Description	Updates the role and/or position of one of the authenticated user's recipe images. Used for drag-and-drop reordering and toggling the cover image.
//	@Tags			Recipes, Images
//	@Accept			json
//	@Produce		json
//	@Security		Bearer
//	@Param			id		path		string					true	"recipe id"		format(uuid)
//	@Param			imageId	path		string					true	"image id"		format(uuid)
//	@Param			patch	body		recipes.RecipeImagePatch	true	"fields to update"
//	@Success		200	{object}	recipes.RecipeImage		"updated image"
//	@Failure		400	{object}	render.ErrorResponse	"Bad Request"
//	@Failure		401	{string}	string					"Unauthorized"
//	@Failure		404	{string}	string					"Not Found"
//	@Failure		500	{object}	render.ErrorResponse	"Internal Server Error"
//	@Router			/api/v1/user/recipes/{id}/images/{imageId} [patch]
func PatchRecipeImage(w http.ResponseWriter, r *http.Request) {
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

	var patch recipes.RecipeImagePatch
	if err := json.NewDecoder(r.Body).Decode(&patch); err != nil {
		render.BadRequest(w, r, err)
		return
	}
	if patch.Role != nil && !recipes.IsValidImageRole(*patch.Role) {
		render.BadRequest(w, r, errors.New("invalid image role"))
		return
	}

	img, err := recipes.R().PatchRecipeImage(userID, imageID, patch)
	if err != nil {
		if errors.Is(err, recipes.ErrRecipeImageNotFound) {
			w.WriteHeader(http.StatusNotFound)
			return
		}
		render.Error(w, r, err, "Patch recipe image")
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

	ownerID, found, err := recipes.R().RecipeOwner(userID, recipeID)
	if err != nil {
		render.Error(w, r, err, "List recipe images")
		return
	}
	if !found {
		w.WriteHeader(http.StatusNotFound)
		return
	}

	images, err := recipes.R().ListRecipeImages(ownerID, recipeID)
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
//	@Param			size	query	integer	false	"longest side wanted, in pixels; omit for the original"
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
	serveRecipeImage(w, r, userID, recipeID, imageID)
}

// serveRecipeImage sends an image or a video of a recipe that userID can read.
func serveRecipeImage(w http.ResponseWriter, r *http.Request, userID, recipeID, imageID uuid.UUID) {
	ownerID, found, err := recipes.R().RecipeOwner(userID, recipeID)
	if err != nil {
		render.Error(w, r, err, "Download recipe image")
		return
	}
	if !found {
		w.WriteHeader(http.StatusNotFound)
		return
	}

	img, rc, err := imagesvc.OpenRecipeImage(ownerID, imageID)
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

	// Videos need Range request support so that browsers can seek/scrub without
	// downloading the whole file. http.ServeContent handles this natively when
	// given a ReadSeeker. For images we keep the simpler streaming path.
	if img.Role == recipes.ImageVideo && storage.R() != nil {
		rs, serr := storage.R().OpenSeekable(img.StorageKey)
		if serr != nil {
			render.Error(w, r, serr, "Open recipe video")
			return
		}
		defer rs.Close()
		w.Header().Set("X-Content-Type-Options", "nosniff")
		w.Header().Set("Content-Type", img.MimeType)
		w.Header().Set("Content-Disposition", "inline; filename="+strconv.Quote(img.FileName))
		w.Header().Set("Access-Control-Expose-Headers", "Content-Disposition")
		http.ServeContent(w, r, img.FileName, time.Time{}, rs)
		return
	}

	writeImage(w, r, rc, img.StorageKey, img.FileName, img.MimeType, img.SizeBytes)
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
		if delErr := imagesvc.DeleteBlob(img.StorageKey); delErr != nil {
			zap.L().Warn("Failed to delete recipe image blob", zap.String("key", img.StorageKey), zap.Error(delErr))
		}
	}

	w.WriteHeader(http.StatusNoContent)
}
