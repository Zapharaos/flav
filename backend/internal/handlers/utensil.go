package handlers

import (
	"encoding/json"
	"errors"
	"net/http"
	"strings"

	"github.com/Zapharaos/flav/backend/internal/handlers/render"
	"github.com/Zapharaos/flav/backend/internal/imagesvc"
	"github.com/Zapharaos/flav/backend/internal/recipes"
	"github.com/Zapharaos/flav/backend/internal/utils"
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

// ListUtensilImages godoc
//
//	@ID				ListUtensilImages
//	@Summary		List a utensil's images
//	@Description	Lists the images attached to a shared utensil.
//	@Tags			Utensils, Images
//	@Produce		json
//	@Security		Bearer
//	@Param			id	path		string	true	"utensil id"	format(uuid)
//	@Success		200	{array}		recipes.UtensilImage	"images"
//	@Failure		401	{string}	string					"Unauthorized"
//	@Failure		500	{object}	render.ErrorResponse	"Internal Server Error"
//	@Router			/api/v1/user/utensils/{id}/images [get]
func ListUtensilImages(w http.ResponseWriter, r *http.Request) {
	if _, ok := GetUserIDFromContext(r); !ok {
		w.WriteHeader(http.StatusUnauthorized)
		return
	}
	utensilID, ok := ParseParamUUID(w, r, "id")
	if !ok {
		return
	}

	images, err := recipes.R().ListUtensilImages(utensilID)
	if err != nil {
		render.Error(w, r, err, "List utensil images")
		return
	}
	render.JSON(w, r, images)
}

// DownloadUtensilImage godoc
//
//	@ID				DownloadUtensilImage
//	@Summary		Download a utensil image
//	@Description	Streams the bytes of a shared utensil's image.
//	@Tags			Utensils, Images
//	@Produce		octet-stream
//	@Security		Bearer
//	@Param			id		path	string	true	"utensil id"	format(uuid)
//	@Param			imageId	path	string	true	"image id"		format(uuid)
//	@Param			size	query	integer	false	"longest side wanted, in pixels; omit for the original"
//	@Success		200	{file}		binary					"file"
//	@Failure		401	{string}	string					"Unauthorized"
//	@Failure		404	{string}	string					"Not Found"
//	@Failure		500	{object}	render.ErrorResponse	"Internal Server Error"
//	@Router			/api/v1/user/utensils/{id}/images/{imageId} [get]
func DownloadUtensilImage(w http.ResponseWriter, r *http.Request) {
	if _, ok := GetUserIDFromContext(r); !ok {
		w.WriteHeader(http.StatusUnauthorized)
		return
	}
	utensilID, ok := ParseParamUUID(w, r, "id")
	if !ok {
		return
	}
	imageID, ok := ParseParamUUID(w, r, "imageId")
	if !ok {
		return
	}

	img, rc, err := imagesvc.OpenUtensilImage(imageID)
	if err != nil {
		if errors.Is(err, recipes.ErrUtensilImageNotFound) {
			w.WriteHeader(http.StatusNotFound)
			return
		}
		render.Error(w, r, err, "Open utensil image")
		return
	}
	defer rc.Close()

	if img.UtensilID != utensilID {
		w.WriteHeader(http.StatusNotFound)
		return
	}

	writeImage(w, r, rc, img.StorageKey, img.FileName, img.MimeType, img.SizeBytes)
}

// UploadUtensilImageUser godoc
//
//	@ID				UploadUtensilImageUser
//	@Summary		Attach an image to a shared utensil (any user)
//	@Description	Attaches an image to a shared utensil. Open to any authenticated user, but only when the utensil has no image yet — replacing an existing image is admin-only. Multipart form: "file".
//	@Tags			Utensils, Images
//	@Accept			mpfd
//	@Produce		json
//	@Security		Bearer
//	@Param			id		path		string	true	"utensil id"	format(uuid)
//	@Param			file	formData	file	true	"image to upload"
//	@Success		200	{object}	recipes.UtensilImage	"created image"
//	@Failure		400	{object}	render.ErrorResponse	"Bad Request"
//	@Failure		403	{object}	render.ErrorResponse	"Forbidden (image already exists — admin only)"
//	@Failure		404	{string}	string					"Not Found"
//	@Failure		413	{object}	render.ErrorResponse	"Payload Too Large"
//	@Failure		500	{object}	render.ErrorResponse	"Internal Server Error"
//	@Router			/api/v1/user/utensils/{id}/images [post]
func UploadUtensilImageUser(w http.ResponseWriter, r *http.Request) {
	userID, ok := GetUserIDFromContext(r)
	if !ok {
		w.WriteHeader(http.StatusUnauthorized)
		return
	}
	id, ok := ParseParamUUID(w, r, "id")
	if !ok {
		return
	}
	if !guardAddLibraryImage(w, r, recipes.LibraryUtensil, id) {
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

	img, err := imagesvc.UploadUtensilImage(userID, id, header.Filename, header.Header.Get("Content-Type"), file)
	if err != nil {
		if errors.Is(err, recipes.ErrUtensilNotFound) {
			w.WriteHeader(http.StatusNotFound)
			return
		}
		if errors.Is(err, recipes.ErrMIMENotAllowed) {
			render.UnsupportedMediaType(w, r, err, "MIME_NOT_ALLOWED")
			return
		}
		render.Error(w, r, err, "Upload utensil image")
		return
	}
	render.JSON(w, r, img)
}
