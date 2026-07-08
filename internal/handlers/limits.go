package handlers

import (
	"net/http"

	"github.com/Zapharaos/flav-backend/internal/handlers/render"
	"github.com/Zapharaos/flav-backend/internal/imagesvc"
)

// GetLimits godoc
//
//	@ID			GetLimits
//	@Summary	Get upload limits
//	@Description	Returns the current upload limits and allowed MIME types so that
//	@Description	clients can validate files and display constraints before uploading.
//	@Tags		Limits
//	@Produce	json
//	@Success	200	{object}	imagesvc.LimitsInfo	"current limits"
//	@Router		/api/v1/limits [get]
func GetLimits(w http.ResponseWriter, r *http.Request) {
	render.JSON(w, r, imagesvc.GetLimitsInfo())
}
