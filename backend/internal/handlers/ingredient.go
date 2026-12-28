package handlers

import (
	"encoding/json"
	"errors"
	"net/http"
	"strconv"
	"strings"

	"github.com/Zapharaos/flav/backend/internal/handlers/render"
	"github.com/Zapharaos/flav/backend/internal/imagesvc"
	"github.com/Zapharaos/flav/backend/internal/recipes"
	"github.com/Zapharaos/flav/backend/internal/utils"
	"github.com/google/uuid"
)

// nameInput is the shared create payload for library entries (ingredient/utensil).
type nameInput struct {
	Name string `json:"name"`
}

// parseSearchLimit reads the common "q" and "limit" query parameters.
func parseSearchLimit(r *http.Request) (string, uint64) {
	q := r.URL.Query()
	var limit uint64
	if v := q.Get("limit"); v != "" {
		if n, err := strconv.ParseUint(v, 10, 64); err == nil {
			limit = n
		}
	}
	return q.Get("q"), limit
}

// ListIngredients godoc
//
//	@ID				ListIngredients
//	@Summary		List ingredients (shared library)
//	@Description	Lists ingredients from the shared, app-level library. Optional case-insensitive name search.
//	@Tags			Ingredients
//	@Produce		json
//	@Security		Bearer
//	@Param			q		query		string	false	"case-insensitive name search"
//	@Param			limit	query		integer	false	"max results (default/max 200)"
//	@Success		200	{array}		recipes.Ingredient		"ingredients"
//	@Failure		401	{string}	string					"Unauthorized"
//	@Failure		500	{object}	render.ErrorResponse	"Internal Server Error"
//	@Router			/api/v1/user/ingredients [get]
func ListIngredients(w http.ResponseWriter, r *http.Request) {
	if _, ok := GetUserIDFromContext(r); !ok {
		w.WriteHeader(http.StatusUnauthorized)
		return
	}
	search, limit := parseSearchLimit(r)

	items, err := recipes.R().ListIngredients(search, limit)
	if err != nil {
		render.Error(w, r, err, "List ingredients")
		return
	}
	render.JSON(w, r, items)
}

// CreateIngredient godoc
//
//	@ID				CreateIngredient
//	@Summary		Add an ingredient to the shared library
//	@Description	Adds a new ingredient to the shared, app-level library. Any authenticated user may add ingredients; only admins may edit or delete them.
//	@Tags			Ingredients
//	@Accept			json
//	@Produce		json
//	@Security		Bearer
//	@Param			request	body		handlers.nameInput	true	"ingredient payload (name)"
//	@Success		200		{object}	recipes.Ingredient		"created ingredient"
//	@Failure		400		{object}	render.ErrorResponse	"Bad Request"
//	@Failure		401		{string}	string					"Unauthorized"
//	@Failure		409		{object}	render.ErrorResponse	"Conflict"
//	@Failure		500		{object}	render.ErrorResponse	"Internal Server Error"
//	@Router			/api/v1/user/ingredients [post]
func CreateIngredient(w http.ResponseWriter, r *http.Request) {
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
		render.BadRequest(w, r, recipes.ErrIngredientNameRequired)
		return
	}

	id, err := recipes.R().CreateIngredient(userID, in.Name)
	if err != nil {
		if utils.UniqueViolation(err) != nil {
			render.Conflict(w, r, errors.New("an ingredient with this name already exists"))
			return
		}
		render.Error(w, r, err, "Create ingredient")
		return
	}

	ing, _, err := recipes.R().GetIngredient(id)
	if err != nil {
		render.Error(w, r, err, "Load ingredient")
		return
	}
	render.JSON(w, r, ing)
}

// ListIngredientImages godoc
//
//	@ID				ListIngredientImages
//	@Summary		List an ingredient's images
//	@Description	Lists the images attached to a shared ingredient.
//	@Tags			Ingredients, Images
//	@Produce		json
//	@Security		Bearer
//	@Param			id	path		string	true	"ingredient id"	format(uuid)
//	@Success		200	{array}		recipes.IngredientImage	"images"
//	@Failure		401	{string}	string					"Unauthorized"
//	@Failure		500	{object}	render.ErrorResponse	"Internal Server Error"
//	@Router			/api/v1/user/ingredients/{id}/images [get]
func ListIngredientImages(w http.ResponseWriter, r *http.Request) {
	if _, ok := GetUserIDFromContext(r); !ok {
		w.WriteHeader(http.StatusUnauthorized)
		return
	}
	ingredientID, ok := ParseParamUUID(w, r, "id")
	if !ok {
		return
	}

	images, err := recipes.R().ListIngredientImages(ingredientID)
	if err != nil {
		render.Error(w, r, err, "List ingredient images")
		return
	}
	render.JSON(w, r, images)
}

// DownloadIngredientImage godoc
//
//	@ID				DownloadIngredientImage
//	@Summary		Download an ingredient image
//	@Description	Streams the bytes of a shared ingredient's image.
//	@Tags			Ingredients, Images
//	@Produce		octet-stream
//	@Security		Bearer
//	@Param			id		path	string	true	"ingredient id"	format(uuid)
//	@Param			imageId	path	string	true	"image id"		format(uuid)
//	@Param			size	query	integer	false	"longest side wanted, in pixels; omit for the original"
//	@Success		200	{file}		binary					"file"
//	@Failure		401	{string}	string					"Unauthorized"
//	@Failure		404	{string}	string					"Not Found"
//	@Failure		500	{object}	render.ErrorResponse	"Internal Server Error"
//	@Router			/api/v1/user/ingredients/{id}/images/{imageId} [get]
func DownloadIngredientImage(w http.ResponseWriter, r *http.Request) {
	if _, ok := GetUserIDFromContext(r); !ok {
		w.WriteHeader(http.StatusUnauthorized)
		return
	}
	ingredientID, ok := ParseParamUUID(w, r, "id")
	if !ok {
		return
	}
	imageID, ok := ParseParamUUID(w, r, "imageId")
	if !ok {
		return
	}

	img, rc, err := imagesvc.OpenIngredientImage(imageID)
	if err != nil {
		if errors.Is(err, recipes.ErrImageNotFound) {
			w.WriteHeader(http.StatusNotFound)
			return
		}
		render.Error(w, r, err, "Open ingredient image")
		return
	}
	defer rc.Close()

	if img.IngredientID != ingredientID {
		w.WriteHeader(http.StatusNotFound)
		return
	}

	writeImage(w, r, rc, img.StorageKey, img.FileName, img.MimeType, img.SizeBytes)
}

// guardAddLibraryImage enforces the user-facing rule for attaching an image to a
// shared library entry (kind is recipes.LibraryIngredient or recipes.LibraryUtensil):
// any authenticated user may add an image to an entry that has NONE yet, but
// replacing an existing one is reserved to admins (via the /admin routes). It writes
// the response and returns false when the upload must be rejected.
func guardAddLibraryImage(w http.ResponseWriter, r *http.Request, kind string, id uuid.UUID) bool {
	has, err := recipes.R().LibraryHasImage(kind, id)
	if err != nil {
		render.Error(w, r, err, "Check library image")
		return false
	}
	if has {
		render.Forbidden(w, r, errors.New("library-image-admin-only"))
		return false
	}
	return true
}

// UploadIngredientImageUser godoc
//
//	@ID				UploadIngredientImageUser
//	@Summary		Attach an image to a shared ingredient (any user)
//	@Description	Attaches an image to a shared ingredient. Open to any authenticated user, but only when the ingredient has no image yet — replacing an existing image is admin-only. Multipart form: "file".
//	@Tags			Ingredients, Images
//	@Accept			mpfd
//	@Produce		json
//	@Security		Bearer
//	@Param			id		path		string	true	"ingredient id"	format(uuid)
//	@Param			file	formData	file	true	"image to upload"
//	@Success		200	{object}	recipes.IngredientImage	"created image"
//	@Failure		400	{object}	render.ErrorResponse	"Bad Request"
//	@Failure		403	{object}	render.ErrorResponse	"Forbidden (image already exists — admin only)"
//	@Failure		404	{string}	string					"Not Found"
//	@Failure		413	{object}	render.ErrorResponse	"Payload Too Large"
//	@Failure		500	{object}	render.ErrorResponse	"Internal Server Error"
//	@Router			/api/v1/user/ingredients/{id}/images [post]
func UploadIngredientImageUser(w http.ResponseWriter, r *http.Request) {
	userID, ok := GetUserIDFromContext(r)
	if !ok {
		w.WriteHeader(http.StatusUnauthorized)
		return
	}
	id, ok := ParseParamUUID(w, r, "id")
	if !ok {
		return
	}
	if !guardAddLibraryImage(w, r, recipes.LibraryIngredient, id) {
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

	img, err := imagesvc.UploadIngredientImage(userID, id, header.Filename, header.Header.Get("Content-Type"), file)
	if err != nil {
		if errors.Is(err, recipes.ErrIngredientNotFound) {
			w.WriteHeader(http.StatusNotFound)
			return
		}
		if errors.Is(err, recipes.ErrMIMENotAllowed) {
			render.UnsupportedMediaType(w, r, err, "MIME_NOT_ALLOWED")
			return
		}
		render.Error(w, r, err, "Upload ingredient image")
		return
	}
	render.JSON(w, r, img)
}
