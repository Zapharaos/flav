package handlers

import (
	"errors"
	"net/http"

	"github.com/Zapharaos/flav/backend/internal/handlers/render"
	"github.com/Zapharaos/flav/backend/internal/imagesvc"
	"github.com/Zapharaos/flav/backend/internal/recipes"
)

// UploadAvatar godoc
//
//	@ID				UploadAvatar
//	@Summary		Upload the current user's profile picture
//	@Description	Uploads (or replaces) the authenticated user's profile picture. Single-image model: a new upload replaces any previous avatar. Multipart form: "file".
//	@Tags			Users, Images
//	@Accept			mpfd
//	@Produce		json
//	@Security		Bearer
//	@Param			file	formData	file	true	"image to upload"
//	@Success		200	{object}	users.User				"updated user"
//	@Failure		400	{object}	render.ErrorResponse	"Bad Request"
//	@Failure		401	{string}	string					"Unauthorized"
//	@Failure		413	{object}	render.ErrorResponse	"Payload Too Large"
//	@Failure		415	{object}	render.ErrorResponse	"Unsupported Media Type"
//	@Failure		500	{object}	render.ErrorResponse	"Internal Server Error"
//	@Router			/api/v1/user/me/avatar [post]
func UploadAvatar(w http.ResponseWriter, r *http.Request) {
	userID, ok := GetUserIDFromContext(r)
	if !ok {
		w.WriteHeader(http.StatusUnauthorized)
		return
	}

	maxBytes := imagesvc.MaxImageBytes()
	r.Body = http.MaxBytesReader(w, r.Body, maxBytes)
	if err := r.ParseMultipartForm(maxBytes); err != nil {
		render.TooLarge(w, r, errors.New("file too large or invalid multipart form"), "FILE_TOO_LARGE")
		return
	}
	file, header, err := r.FormFile("file")
	if err != nil {
		render.BadRequest(w, r, errors.New("missing file field"))
		return
	}
	defer file.Close()

	user, err := imagesvc.UploadUserAvatar(userID, header.Filename, header.Header.Get("Content-Type"), file)
	if err != nil {
		switch {
		case errors.Is(err, imagesvc.ErrStorageUnavailable):
			render.Error(w, r, err, "")
		case errors.Is(err, recipes.ErrMIMENotAllowed):
			render.UnsupportedMediaType(w, r, err, "MIME_NOT_ALLOWED")
		case errors.Is(err, recipes.ErrFileTooLarge):
			render.TooLarge(w, r, err, "FILE_TOO_LARGE")
		default:
			render.Error(w, r, err, "Upload avatar")
		}
		return
	}
	render.JSON(w, r, user)
}

// DownloadAvatar godoc
//
//	@ID				DownloadAvatar
//	@Summary		Download the current user's profile picture
//	@Description	Streams the bytes of the authenticated user's profile picture.
//	@Tags			Users, Images
//	@Produce		octet-stream
//	@Security		Bearer
//	@Param			size	query	integer	false	"longest side wanted, in pixels; omit for the original"
//	@Success		200	{file}		binary					"file"
//	@Failure		401	{string}	string					"Unauthorized"
//	@Failure		404	{string}	string					"Not Found"
//	@Failure		500	{object}	render.ErrorResponse	"Internal Server Error"
//	@Router			/api/v1/user/me/avatar [get]
func DownloadAvatar(w http.ResponseWriter, r *http.Request) {
	userID, ok := GetUserIDFromContext(r)
	if !ok {
		w.WriteHeader(http.StatusUnauthorized)
		return
	}

	u, rc, err := imagesvc.OpenUserAvatar(userID)
	if err != nil {
		if errors.Is(err, recipes.ErrImageNotFound) {
			w.WriteHeader(http.StatusNotFound)
			return
		}
		render.Error(w, r, err, "Open avatar")
		return
	}
	defer rc.Close()

	mime := ""
	if u.AvatarMime != nil {
		mime = *u.AvatarMime
	}
	writeImage(w, r, rc, *u.AvatarKey, "avatar", mime, -1)
}

// DownloadUserAvatar godoc
//
//	@ID				DownloadUserAvatar
//	@Summary		Download another user's profile picture
//	@Description	Streams the bytes of the given user's profile picture. Available to any authenticated user so avatars can be shown next to names (recipe authors, share recipients, …).
//	@Tags			Users, Images
//	@Produce		octet-stream
//	@Security		Bearer
//	@Param			id		path	string	true	"user id"	format(uuid)
//	@Param			size	query	integer	false	"longest side wanted, in pixels; omit for the original"
//	@Success		200	{file}		binary					"file"
//	@Failure		401	{string}	string					"Unauthorized"
//	@Failure		404	{string}	string					"Not Found"
//	@Failure		500	{object}	render.ErrorResponse	"Internal Server Error"
//	@Router			/api/v1/user/users/{id}/avatar [get]
func DownloadUserAvatar(w http.ResponseWriter, r *http.Request) {
	if _, ok := GetUserIDFromContext(r); !ok {
		w.WriteHeader(http.StatusUnauthorized)
		return
	}
	targetID, ok := ParseParamUUID(w, r, "id")
	if !ok {
		return
	}

	u, rc, err := imagesvc.OpenUserAvatar(targetID)
	if err != nil {
		if errors.Is(err, recipes.ErrImageNotFound) {
			w.WriteHeader(http.StatusNotFound)
			return
		}
		render.Error(w, r, err, "Open user avatar")
		return
	}
	defer rc.Close()

	mime := ""
	if u.AvatarMime != nil {
		mime = *u.AvatarMime
	}
	writeImage(w, r, rc, *u.AvatarKey, "avatar", mime, -1)
}

// DeleteAvatar godoc
//
//	@ID				DeleteAvatar
//	@Summary		Remove the current user's profile picture
//	@Description	Removes the authenticated user's profile picture. Idempotent.
//	@Tags			Users, Images
//	@Produce		json
//	@Security		Bearer
//	@Success		200	{string}	string					"OK"
//	@Failure		401	{string}	string					"Unauthorized"
//	@Failure		500	{object}	render.ErrorResponse	"Internal Server Error"
//	@Router			/api/v1/user/me/avatar [delete]
func DeleteAvatar(w http.ResponseWriter, r *http.Request) {
	userID, ok := GetUserIDFromContext(r)
	if !ok {
		w.WriteHeader(http.StatusUnauthorized)
		return
	}
	if err := imagesvc.DeleteUserAvatar(userID); err != nil {
		render.Error(w, r, err, "Delete avatar")
		return
	}
	render.OK(w, r)
}
