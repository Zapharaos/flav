package handlers

import (
	"crypto/rand"
	"encoding/json"
	"net/http"
	"time"

	"github.com/Zapharaos/flav/backend/internal/auth/users"
	"github.com/Zapharaos/flav/backend/internal/handlers/render"
	"github.com/Zapharaos/flav/backend/internal/kvstore"
	"github.com/google/uuid"
)

const (
	videoTicketPrefix = "video:"
	// As long as a login: the page of a recipe stays open while cooking.
	videoTicketTTL = 12 * time.Hour
)

type videoTicket struct {
	Ticket string `json:"ticket"`
}

// videoOrder is the content of a ticket.
type videoOrder struct {
	UserID    uuid.UUID
	SessionID uuid.UUID
	RecipeID  uuid.UUID
	ImageID   uuid.UUID
}

// CreateVideoTicket godoc
//
//	@ID				CreateVideoTicket
//	@Summary		Create a link to play a recipe video
//	@Description	Returns a ticket for GET /videos, valid 12 hours for this video only and until the session ends. It lets a video element stream the file, which it cannot do with an Authorization header.
//	@Tags			Recipes, Images
//	@Produce		json
//	@Security		Bearer
//	@Param			id		path		string					true	"recipe id"	format(uuid)
//	@Param			imageId	path		string					true	"video id"	format(uuid)
//	@Success		200		{object}	handlers.videoTicket	"ticket"
//	@Failure		400		{object}	render.ErrorResponse	"Bad Request"
//	@Failure		401		{string}	string					"Unauthorized"
//	@Failure		500		{object}	render.ErrorResponse	"Internal Server Error"
//	@Router			/api/v1/user/recipes/{id}/images/{imageId}/ticket [post]
func CreateVideoTicket(w http.ResponseWriter, r *http.Request) {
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
	sessionID := GetJTIFromContext(r)
	// The access to the recipe is checked when the video is read.
	order, err := json.Marshal(videoOrder{UserID: userID, SessionID: sessionID, RecipeID: recipeID, ImageID: imageID})
	if err != nil {
		render.Error(w, r, err, "Encode video ticket")
		return
	}
	ticket := rand.Text()
	if err := kvstore.R().Set(r.Context(), videoTicketPrefix+ticket, string(order), videoTicketTTL); err != nil {
		render.Error(w, r, err, "Store video ticket")
		return
	}
	render.JSON(w, r, videoTicket{Ticket: ticket})
}

// StreamVideo godoc
//
//	@ID				StreamVideo
//	@Summary		Play a recipe video
//	@Description	Streams the video of a ticket from POST /user/recipes/{id}/images/{imageId}/ticket. Range requests are supported.
//	@Tags			Recipes, Images
//	@Produce		octet-stream
//	@Param			ticket	query		string					true	"video ticket"
//	@Success		200		{file}		binary					"file"
//	@Failure		404		{string}	string					"Unknown or expired ticket"
//	@Failure		500		{object}	render.ErrorResponse	"Internal Server Error"
//	@Router			/api/v1/videos [get]
func StreamVideo(w http.ResponseWriter, r *http.Request) {
	data, found, err := kvstore.R().Get(r.Context(), videoTicketPrefix+r.URL.Query().Get("ticket"))
	if err != nil {
		render.Error(w, r, err, "Read video ticket")
		return
	}
	var order videoOrder
	if !found || json.Unmarshal([]byte(data), &order) != nil {
		w.WriteHeader(http.StatusNotFound)
		return
	}
	revoked, err := users.R().IsSessionRevoked(order.SessionID)
	if err != nil {
		render.Error(w, r, err, "Check the session of a video ticket")
		return
	}
	if revoked {
		w.WriteHeader(http.StatusNotFound)
		return
	}
	serveRecipeImage(w, r, order.UserID, order.RecipeID, order.ImageID)
}
