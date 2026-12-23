package handlers

import (
	"errors"
	"net/http"

	"github.com/Zapharaos/flav/backend/internal/family"
	"github.com/Zapharaos/flav/backend/internal/handlers/render"
	"github.com/Zapharaos/flav/backend/internal/imagesvc"
	"github.com/Zapharaos/flav/backend/internal/recipes"
)

// UploadFamilyAvatar godoc
//
//	@ID				UploadFamilyAvatar
//	@Summary		Upload the family group's avatar
//	@Description	Uploads (or replaces) the family group's profile picture. Single-image model: a new upload replaces any previous avatar. Requires admin role. Multipart form: "file".
//	@Tags			Family, Images
//	@Accept			mpfd
//	@Produce		json
//	@Security		Bearer
//	@Param			groupId	path		string	true	"family group ID"
//	@Param			file	formData	file	true	"image to upload"
//	@Success		200	{object}	family.FamilyGroup		"updated group"
//	@Failure		400	{object}	render.ErrorResponse	"Bad Request"
//	@Failure		401	{string}	string					"Unauthorized"
//	@Failure		403	{object}	render.ErrorResponse	"Forbidden"
//	@Failure		404	{object}	render.ErrorResponse	"Not Found"
//	@Failure		413	{object}	render.ErrorResponse	"Payload Too Large"
//	@Failure		415	{object}	render.ErrorResponse	"Unsupported Media Type"
//	@Failure		500	{object}	render.ErrorResponse	"Internal Server Error"
//	@Router			/api/v1/user/families/{groupId}/avatar [post]
func UploadFamilyAvatar(w http.ResponseWriter, r *http.Request) {
	userID, ok := GetUserIDFromContext(r)
	if !ok {
		w.WriteHeader(http.StatusUnauthorized)
		return
	}

	groupID, ctx, ok := parseGroupID(w, r, userID)
	if !ok {
		return
	}
	if ctx.Role != family.RoleAdmin && ctx.Role != family.RoleOwner {
		render.Forbidden(w, r, nil)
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

	group, err := imagesvc.UploadFamilyGroupAvatar(groupID, header.Filename, header.Header.Get("Content-Type"), file)
	if err != nil {
		switch {
		case errors.Is(err, imagesvc.ErrStorageUnavailable):
			render.Error(w, r, err, "")
		case errors.Is(err, recipes.ErrMIMENotAllowed):
			render.UnsupportedMediaType(w, r, err, "MIME_NOT_ALLOWED")
		case errors.Is(err, recipes.ErrFileTooLarge):
			render.TooLarge(w, r, err, "FILE_TOO_LARGE")
		default:
			render.Error(w, r, err, "Upload family avatar")
		}
		return
	}
	render.JSON(w, r, group)
}

// DownloadFamilyAvatar godoc
//
//	@ID				DownloadFamilyAvatar
//	@Summary		Download the family group's avatar
//	@Description	Streams the bytes of the family group's profile picture. Any group member may download it.
//	@Tags			Family, Images
//	@Produce		octet-stream
//	@Security		Bearer
//	@Param			groupId	path	string	true	"family group ID"
//	@Param			size	query	integer	false	"longest side wanted, in pixels; omit for the original"
//	@Success		200	{file}		binary					"file"
//	@Failure		401	{string}	string					"Unauthorized"
//	@Failure		404	{string}	string					"Not Found"
//	@Failure		500	{object}	render.ErrorResponse	"Internal Server Error"
//	@Router			/api/v1/user/families/{groupId}/avatar [get]
func DownloadFamilyAvatar(w http.ResponseWriter, r *http.Request) {
	userID, ok := GetUserIDFromContext(r)
	if !ok {
		w.WriteHeader(http.StatusUnauthorized)
		return
	}

	groupID, _, ok := parseGroupID(w, r, userID)
	if !ok {
		return
	}

	g, rc, err := imagesvc.OpenFamilyGroupAvatar(groupID)
	if err != nil {
		if errors.Is(err, recipes.ErrImageNotFound) {
			w.WriteHeader(http.StatusNotFound)
			return
		}
		render.Error(w, r, err, "Open family avatar")
		return
	}
	defer rc.Close()

	mime := ""
	if g.AvatarMIME != nil {
		mime = *g.AvatarMIME
	}
	writeImage(w, r, rc, *g.AvatarKey, "avatar", mime, -1)
}

// DeleteFamilyAvatar godoc
//
//	@ID				DeleteFamilyAvatar
//	@Summary		Remove the family group's avatar
//	@Description	Removes the family group's profile picture. Idempotent. Requires admin role.
//	@Tags			Family, Images
//	@Security		Bearer
//	@Param			groupId	path	string	true	"family group ID"
//	@Success		200	{string}	string					"OK"
//	@Failure		401	{string}	string					"Unauthorized"
//	@Failure		403	{object}	render.ErrorResponse	"Forbidden"
//	@Failure		404	{object}	render.ErrorResponse	"Not Found"
//	@Failure		500	{object}	render.ErrorResponse	"Internal Server Error"
//	@Router			/api/v1/user/families/{groupId}/avatar [delete]
func DeleteFamilyAvatar(w http.ResponseWriter, r *http.Request) {
	userID, ok := GetUserIDFromContext(r)
	if !ok {
		w.WriteHeader(http.StatusUnauthorized)
		return
	}

	groupID, ctx, ok := parseGroupID(w, r, userID)
	if !ok {
		return
	}
	if ctx.Role != family.RoleAdmin && ctx.Role != family.RoleOwner {
		render.Forbidden(w, r, nil)
		return
	}

	if err := imagesvc.DeleteFamilyGroupAvatar(groupID); err != nil {
		render.Error(w, r, err, "Delete family avatar")
		return
	}
	render.OK(w, r)
}
