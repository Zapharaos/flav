package handlers

import (
	"crypto/rand"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"os"
	"strings"
	"time"

	"github.com/Zapharaos/flav/backend/internal/handlers/render"
	"github.com/Zapharaos/flav/backend/internal/kvstore"
	"github.com/Zapharaos/flav/backend/internal/recipeexport"
	"github.com/Zapharaos/flav/backend/internal/recipes"
	"github.com/Zapharaos/flav/backend/internal/storage"
	spit "github.com/Zapharaos/go-spit"
	"github.com/google/uuid"
	"go.uber.org/zap"
)

// maxCoverImageBytes caps how much of a cover picture is embedded into a PDF.
const maxCoverImageBytes = 8 << 20 // 8 MiB

// ExportRecipePDF godoc
//
//	@ID				ExportRecipePDF
//	@Summary		Export a recipe as PDF
//	@Description	Renders a recipe the authenticated user can access (owned or shared with them) to a print-ready PDF (ingredients, steps, nutrition, notes). Returns 501 when no PDF rendering engine is available on the server.
//	@Tags			Recipes
//	@Produce		application/pdf
//	@Security		Bearer
//	@Param			id				path		string	true	"recipe id"	format(uuid)
//	@Param			Accept-Language	header		string	false	"language of the document labels: French when it is the first choice, English otherwise"
//	@Success		200	{file}		binary					"pdf"
//	@Failure		401	{string}	string					"Unauthorized"
//	@Failure		404	{string}	string					"Not Found"
//	@Failure		500	{object}	render.ErrorResponse	"Internal Server Error"
//	@Failure		501	{object}	render.ErrorResponse	"Not Implemented"
//	@Router			/api/v1/user/recipes/{id}/export/pdf [get]
func ExportRecipePDF(w http.ResponseWriter, r *http.Request) {
	viewerID, ok := GetUserIDFromContext(r)
	if !ok {
		w.WriteHeader(http.StatusUnauthorized)
		return
	}
	id, ok := ParseParamUUID(w, r, "id")
	if !ok {
		return
	}

	recipe, _, found, err := recipes.R().GetSharedRecipe(viewerID, id)
	if err != nil {
		render.Error(w, r, err, "Get recipe for export")
		return
	}
	if !found {
		w.WriteHeader(http.StatusNotFound)
		return
	}

	writeRecipePDF(w, r, recipe)
}

// A download link must be used at once: the browser opens it as soon as it is created.
const (
	exportTicketPrefix = "recipe_export:"
	exportTicketTTL    = time.Minute
)

// recipesExportSummary is what the export would contain. The sizes are those of the files, without the JSON.
type recipesExportSummary struct {
	Recipes    int   `json:"recipes"`
	PhotoBytes int64 `json:"photoBytes"`
	VideoBytes int64 `json:"videoBytes"`
}

type recipesExportRequest struct {
	IncludeVideos bool `json:"includeVideos"`
}

type recipesExportTicket struct {
	Ticket string `json:"ticket"`
}

// exportOrder is the content of a ticket.
type exportOrder struct {
	UserID uuid.UUID
	Videos bool
}

// GetRecipesExport godoc
//
//	@ID				GetRecipesExport
//	@Summary		Size of the export of all your recipes
//	@Description	Number of recipes owned by the authenticated user, drafts included, and size of their photos and videos.
//	@Tags			Recipes
//	@Produce		json
//	@Security		Bearer
//	@Success		200	{object}	handlers.recipesExportSummary	"content of the export"
//	@Failure		401	{string}	string							"Unauthorized"
//	@Failure		500	{object}	render.ErrorResponse			"Internal Server Error"
//	@Router			/api/v1/user/recipes/export [get]
func GetRecipesExport(w http.ResponseWriter, r *http.Request) {
	userID, ok := GetUserIDFromContext(r)
	if !ok {
		w.WriteHeader(http.StatusUnauthorized)
		return
	}
	all, err := allOwnRecipes(userID)
	if err != nil {
		render.Error(w, r, err, "List recipes for export")
		return
	}
	summary := recipesExportSummary{Recipes: len(all)}
	for _, rec := range all {
		for _, img := range rec.Images {
			if strings.HasPrefix(img.MimeType, "video/") {
				summary.VideoBytes += img.SizeBytes
			} else {
				summary.PhotoBytes += img.SizeBytes
			}
		}
	}
	render.JSON(w, r, summary)
}

// CreateRecipesExport godoc
//
//	@ID				CreateRecipesExport
//	@Summary		Create a download link for all your recipes
//	@Description	Returns a ticket for GET /exports/recipes, valid once and for one minute. It lets the browser download the zip by itself, which it cannot do with an Authorization header.
//	@Tags			Recipes
//	@Accept			json
//	@Produce		json
//	@Security		Bearer
//	@Param			export	body		handlers.recipesExportRequest	true	"content of the export"
//	@Success		200		{object}	handlers.recipesExportTicket	"download ticket"
//	@Failure		400		{object}	render.ErrorResponse			"Bad Request"
//	@Failure		401		{string}	string							"Unauthorized"
//	@Failure		500		{object}	render.ErrorResponse			"Internal Server Error"
//	@Router			/api/v1/user/recipes/export [post]
func CreateRecipesExport(w http.ResponseWriter, r *http.Request) {
	userID, ok := GetUserIDFromContext(r)
	if !ok {
		w.WriteHeader(http.StatusUnauthorized)
		return
	}
	var req recipesExportRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		render.BadRequest(w, r, err)
		return
	}
	order, err := json.Marshal(exportOrder{UserID: userID, Videos: req.IncludeVideos})
	if err != nil {
		render.Error(w, r, err, "Encode export ticket")
		return
	}
	ticket := rand.Text()
	if err := kvstore.R().Set(r.Context(), exportTicketPrefix+ticket, string(order), exportTicketTTL); err != nil {
		render.Error(w, r, err, "Store export ticket")
		return
	}
	render.JSON(w, r, recipesExportTicket{Ticket: ticket})
}

// DownloadRecipesExport godoc
//
//	@ID				DownloadRecipesExport
//	@Summary		Download all your recipes
//	@Description	Streams a zip with one folder per recipe: recipe.json, the photos and, if asked for, the videos. The ticket comes from POST /user/recipes/export and works once.
//	@Tags			Recipes
//	@Produce		application/zip
//	@Param			ticket	query		string					true	"download ticket"
//	@Success		200		{file}		binary					"zip"
//	@Failure		404		{string}	string					"Unknown, used or expired ticket"
//	@Failure		500		{object}	render.ErrorResponse	"Internal Server Error"
//	@Router			/api/v1/exports/recipes [get]
func DownloadRecipesExport(w http.ResponseWriter, r *http.Request) {
	data, found, err := kvstore.R().GetDel(r.Context(), exportTicketPrefix+r.URL.Query().Get("ticket"))
	if err != nil {
		render.Error(w, r, err, "Read export ticket")
		return
	}
	var order exportOrder
	if !found || json.Unmarshal([]byte(data), &order) != nil {
		w.WriteHeader(http.StatusNotFound)
		return
	}
	// All read before the first byte is sent, while an error can still be answered
	all, err := allOwnRecipes(order.UserID)
	if err != nil {
		render.Error(w, r, err, "List recipes for export")
		return
	}

	w.Header().Set("Content-Type", "application/zip")
	w.Header().Set("Content-Disposition", `attachment; filename="flav-recipes.zip"`)
	w.Header().Set("Cache-Control", "no-store")
	if err := recipeexport.WriteZip(w, all, order.Videos); err != nil {
		zap.L().Warn("Recipe export interrupted", zap.Error(err))
		// Cut the connection: the browser must not take a partial zip for a complete one
		panic(http.ErrAbortHandler)
	}
}

// allOwnRecipes returns every recipe of the user, drafts included.
func allOwnRecipes(userID uuid.UUID) ([]recipes.RecipeWithRelations, error) {
	var all []recipes.RecipeWithRelations
	for {
		page, total, err := recipes.R().List(userID, recipes.ListFilter{
			Limit: recipes.MaxLimit, Offset: uint64(len(all)), SortBy: "createdAt", SortDir: "asc",
		})
		if err != nil {
			return nil, err
		}
		all = append(all, page...)
		if len(page) == 0 || int64(len(all)) >= total {
			return all, nil
		}
	}
}

// writeRecipePDF renders the recipe to a PDF and streams it as a download. It is
// the shared tail of the owner and recipient export handlers.
func writeRecipePDF(w http.ResponseWriter, r *http.Request, recipe recipes.RecipeWithRelations) {
	cover := loadCoverImage(recipe)

	pdfPath, cleanup, err := recipeexport.RecipePDF(r.Context(), recipe, cover, recipeexport.Language(r.Header.Get("Accept-Language")))
	if err != nil {
		if errors.Is(err, recipeexport.ErrNoBrowser) {
			render.NotImplemented(w, r)
			return
		}
		render.Error(w, r, err, "Render recipe PDF")
		return
	}
	defer cleanup()

	f, err := os.Open(pdfPath)
	if err != nil {
		render.Error(w, r, err, "Open recipe PDF")
		return
	}
	defer f.Close()

	size := int64(-1)
	if info, statErr := f.Stat(); statErr == nil {
		size = info.Size()
	}

	fileName := spit.SanitizeFilename(recipe.Title)
	if fileName == "" {
		fileName = "recipe"
	}
	render.StreamReader(w, r, f, fileName+".pdf", "application/pdf", size)
}

// loadCoverImage best-effort loads the recipe's cover (or first recipe-level)
// image bytes from storage for embedding. It returns nil when there is no image,
// storage is unavailable, or the read fails — the PDF is still generated without it.
func loadCoverImage(recipe recipes.RecipeWithRelations) *recipeexport.CoverImage {
	if storage.R() == nil {
		return nil
	}

	img, ok := pickCoverImage(recipe.Images)
	if !ok {
		return nil
	}

	rc, err := storage.R().Open(img.StorageKey)
	if err != nil {
		zap.L().Warn("Cannot open recipe cover image for PDF", zap.String("key", img.StorageKey), zap.Error(err))
		return nil
	}
	defer rc.Close()

	bytes, err := io.ReadAll(io.LimitReader(rc, maxCoverImageBytes))
	if err != nil {
		zap.L().Warn("Cannot read recipe cover image for PDF", zap.String("key", img.StorageKey), zap.Error(err))
		return nil
	}

	return &recipeexport.CoverImage{Bytes: bytes, Mime: img.MimeType, Alt: recipe.Title}
}

// pickCoverImage chooses the cover image, falling back to the first recipe-level
// (non-step) image so a recipe with only gallery pictures still gets illustrated.
func pickCoverImage(images []recipes.RecipeImage) (recipes.RecipeImage, bool) {
	var fallback *recipes.RecipeImage
	for i := range images {
		img := images[i]
		if img.Role == recipes.ImageCover {
			return img, true
		}
		if fallback == nil && img.StepID == nil {
			fallback = &images[i]
		}
	}
	if fallback != nil {
		return *fallback, true
	}
	return recipes.RecipeImage{}, false
}
