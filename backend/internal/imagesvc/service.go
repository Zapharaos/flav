// Package imagesvc centralises the orchestration of recipe and ingredient images —
// writing the file blob to storage and the metadata row to the database as one
// logical unit — so both the HTTP handlers and the MCP tools share identical
// behaviour (including rollback on failure).
package imagesvc

import (
	"bytes"
	"errors"
	"io"
	"net/http"
	"path/filepath"
	"strings"

	"github.com/Zapharaos/flav/backend/internal/recipes"
	"github.com/Zapharaos/flav/backend/internal/storage"
	"github.com/google/uuid"
	"go.uber.org/zap"
)

// ErrStorageUnavailable is returned when the storage backend is not configured.
var ErrStorageUnavailable = errors.New("storage backend not configured")

// UploadRecipeImage stores the blob then records its metadata. If the metadata
// insert fails (e.g. the recipe is not owned by userID → recipes.ErrNotFound) the
// stored blob is removed so no orphan is left behind.
//
// Validates MIME type (server-side sniff), per-recipe media count, per-user quota,
// and per-type file size limit before touching storage.
func UploadRecipeImage(userID, recipeID uuid.UUID, stepID *uuid.UUID, role, fileName, mimeType string, src io.Reader) (recipes.RecipeImage, error) {
	if storage.R() == nil {
		return recipes.RecipeImage{}, ErrStorageUnavailable
	}

	mimeType, src = sniffMIME(mimeType, src)

	// Validate against the MIME whitelist (images + videos).
	isVideo := role == recipes.ImageVideo
	allowed := AllowedImageMIMEs()
	if isVideo {
		allowed = AllowedVideoMIMEs()
	}
	if !containsMIME(allowed, mimeType) {
		return recipes.RecipeImage{}, recipes.ErrMIMENotAllowed
	}

	// Check per-recipe media count before writing anything.
	if recipes.R() != nil {
		count, err := recipes.R().CountRecipeMedia(recipeID, isVideo)
		if err != nil {
			return recipes.RecipeImage{}, err
		}
		limit := MaxImagesPerRecipe()
		if isVideo {
			limit = MaxVideosPerRecipe()
		}
		if count >= limit {
			return recipes.RecipeImage{}, recipes.ErrCountExceeded
		}
	}

	// Check per-user storage quota (if enabled).
	if recipes.R() != nil {
		if quota := MaxUserStorageBytes(); quota > 0 {
			used, err := recipes.R().TotalUserStorageBytes(userID)
			if err != nil {
				return recipes.RecipeImage{}, err
			}
			if used >= quota {
				return recipes.RecipeImage{}, recipes.ErrQuotaExceeded
			}
		}
	}

	fileName = SanitizeFileName(fileName)
	imgID := uuid.New()
	key := "recipes/" + userID.String() + "/" + imgID.String() + filepath.Ext(fileName)

	size, err := storage.R().Save(key, src)
	if err != nil {
		return recipes.RecipeImage{}, err
	}

	// Enforce per-type size limit after save (belt-and-suspenders: the HTTP layer
	// already caps the body, but the limit differs for images vs videos).
	maxBytes := MaxImageBytes()
	if isVideo {
		maxBytes = MaxVideoBytes()
	}
	if size > maxBytes {
		cleanupBlob(key)
		return recipes.RecipeImage{}, recipes.ErrFileTooLarge
	}

	img := recipes.RecipeImage{
		ID:         imgID,
		RecipeID:   recipeID,
		StepID:     stepID,
		UserID:     userID,
		Role:       role,
		FileName:   fileName,
		StorageKey: key,
		MimeType:   mimeType,
		SizeBytes:  size,
	}

	if err := recipes.R().CreateRecipeImage(img); err != nil {
		cleanupBlob(key)
		return recipes.RecipeImage{}, err
	}
	return img, nil
}

// sniffMIME returns the type detected from the content, or the one given by the client when the
// content says nothing, and a reader over the whole content.
func sniffMIME(mimeType string, src io.Reader) (string, io.Reader) {
	buf := make([]byte, 512)
	n, _ := io.ReadFull(src, buf)
	if detected := http.DetectContentType(buf[:n]); detected != "application/octet-stream" || mimeType == "" {
		mimeType = detected
	}
	return mimeType, io.MultiReader(bytes.NewReader(buf[:n]), src)
}

// containsMIME reports whether mime is in the allowed list.
func containsMIME(allowed []string, mime string) bool {
	for _, a := range allowed {
		if a == mime {
			return true
		}
	}
	return false
}

// OpenRecipeImage returns an image's metadata together with a reader over its
// bytes. The caller must Close the returned reader.
func OpenRecipeImage(userID, imageID uuid.UUID) (recipes.RecipeImage, io.ReadCloser, error) {
	if storage.R() == nil {
		return recipes.RecipeImage{}, nil, ErrStorageUnavailable
	}
	img, found, err := recipes.R().GetRecipeImage(userID, imageID)
	if err != nil {
		return recipes.RecipeImage{}, nil, err
	}
	if !found {
		return recipes.RecipeImage{}, nil, recipes.ErrRecipeImageNotFound
	}
	rc, err := storage.R().Open(img.StorageKey)
	if err != nil {
		return recipes.RecipeImage{}, nil, err
	}
	return img, rc, nil
}

// UploadIngredientImage stores the blob then records its metadata against a shared
// ingredient (admin-managed). Rolls back the blob on metadata failure.
func UploadIngredientImage(userID, ingredientID uuid.UUID, fileName, mimeType string, src io.Reader) (recipes.IngredientImage, error) {
	if storage.R() == nil {
		return recipes.IngredientImage{}, ErrStorageUnavailable
	}

	mimeType, src = sniffMIME(mimeType, src)
	if !containsMIME(AllowedImageMIMEs(), mimeType) {
		return recipes.IngredientImage{}, recipes.ErrMIMENotAllowed
	}

	fileName = SanitizeFileName(fileName)
	imgID := uuid.New()
	key := "ingredients/" + ingredientID.String() + "/" + imgID.String() + filepath.Ext(fileName)

	size, err := storage.R().Save(key, src)
	if err != nil {
		return recipes.IngredientImage{}, err
	}

	// Single-image model: an upload replaces any existing image for this ingredient.
	removeExistingIngredientImages(ingredientID)

	uid := userID
	img := recipes.IngredientImage{
		ID:           imgID,
		IngredientID: ingredientID,
		UserID:       &uid,
		FileName:     fileName,
		StorageKey:   key,
		MimeType:     mimeType,
		SizeBytes:    size,
	}

	if err := recipes.R().CreateIngredientImage(img); err != nil {
		cleanupBlob(key)
		return recipes.IngredientImage{}, err
	}
	return img, nil
}

// removeExistingIngredientImages deletes the image (blob + metadata row) currently
// attached to an ingredient, if any, so upload/refetch replaces rather than adds it
// (the single-image model). Best-effort: failures are ignored.
func removeExistingIngredientImages(ingredientID uuid.UUID) {
	if recipes.R() == nil {
		return
	}
	imgs, err := recipes.R().ListIngredientImages(ingredientID)
	if err != nil {
		return
	}
	for _, old := range imgs {
		if _, derr := recipes.R().DeleteIngredientImage(old.ID); derr == nil {
			cleanupBlob(old.StorageKey)
		}
	}
}

// removeExistingUtensilImages is the utensil mirror of removeExistingIngredientImages.
func removeExistingUtensilImages(utensilID uuid.UUID) {
	if recipes.R() == nil {
		return
	}
	imgs, err := recipes.R().ListUtensilImages(utensilID)
	if err != nil {
		return
	}
	for _, old := range imgs {
		if _, derr := recipes.R().DeleteUtensilImage(old.ID); derr == nil {
			cleanupBlob(old.StorageKey)
		}
	}
}

// OpenIngredientImage returns an ingredient image's metadata and a reader over its
// bytes. The caller must Close the returned reader.
func OpenIngredientImage(imageID uuid.UUID) (recipes.IngredientImage, io.ReadCloser, error) {
	if storage.R() == nil {
		return recipes.IngredientImage{}, nil, ErrStorageUnavailable
	}
	img, found, err := recipes.R().GetIngredientImage(imageID)
	if err != nil {
		return recipes.IngredientImage{}, nil, err
	}
	if !found {
		return recipes.IngredientImage{}, nil, recipes.ErrImageNotFound
	}
	rc, err := storage.R().Open(img.StorageKey)
	if err != nil {
		return recipes.IngredientImage{}, nil, err
	}
	return img, rc, nil
}

// CopyRecipe deep-copies a recipe the viewer can access (their own, or one shared
// with them) into the viewer's collection, INCLUDING its image blobs. The recipe
// and its relations are copied by recipes.CopyRecipe; here we additionally
// duplicate each image's bytes to a fresh storage key and re-point step images at
// the copy's newly-created steps.
//
// Image copying is best-effort: the recipe copy is already committed, so a failure
// to copy an individual image is logged and skipped rather than aborting the whole
// operation (a recipe missing an image is still useful).
func CopyRecipe(viewerID, recipeID uuid.UUID, private bool) (uuid.UUID, error) {
	// Load the source (this enforces the viewer's access) with steps and images.
	src, _, found, err := recipes.R().GetSharedRecipe(viewerID, recipeID)
	if err != nil {
		return uuid.Nil, err
	}
	if !found {
		return uuid.Nil, recipes.ErrNotFound
	}

	newID, err := recipes.R().CopyRecipe(viewerID, recipeID, private)
	if err != nil {
		return uuid.Nil, err
	}

	if len(src.Images) > 0 && storage.R() != nil {
		copyRecipeImages(viewerID, newID, src)
	}
	return newID, nil
}

// copyRecipeImages duplicates the blobs and metadata of src's images onto the copy
// (newID). Step images are re-pointed at the copy's steps, matched by position.
func copyRecipeImages(viewerID, newID uuid.UUID, src recipes.RecipeWithRelations) {
	// Load the copy to map source steps → new steps (fresh ids) by position.
	cp, found, err := recipes.R().Get(viewerID, newID)
	if err != nil || !found {
		zap.L().Warn("CopyRecipe: cannot load copy to attach images", zap.Error(err))
		return
	}
	stepMap := make(map[uuid.UUID]uuid.UUID, len(src.Steps))
	for i := range src.Steps {
		if i < len(cp.Steps) {
			stepMap[src.Steps[i].ID] = cp.Steps[i].ID
		}
	}

	for _, img := range src.Images {
		var newStep *uuid.UUID
		if img.StepID != nil {
			mapped, ok := stepMap[*img.StepID]
			if !ok {
				// Orphan step reference (should not happen) — skip this image.
				continue
			}
			newStep = &mapped
		}

		rc, err := storage.R().Open(img.StorageKey)
		if err != nil {
			zap.L().Warn("CopyRecipe: open source blob failed", zap.String("key", img.StorageKey), zap.Error(err))
			continue
		}

		newImgID := uuid.New()
		key := "recipes/" + viewerID.String() + "/" + newImgID.String() + filepath.Ext(img.FileName)
		size, err := storage.R().Save(key, rc)
		rc.Close()
		if err != nil {
			zap.L().Warn("CopyRecipe: save copied blob failed", zap.String("key", key), zap.Error(err))
			continue
		}

		meta := recipes.RecipeImage{
			ID:         newImgID,
			RecipeID:   newID,
			StepID:     newStep,
			UserID:     viewerID,
			Role:       img.Role,
			Position:   img.Position,
			FileName:   img.FileName,
			StorageKey: key,
			MimeType:   img.MimeType,
			SizeBytes:  size,
		}
		if err := recipes.R().CreateRecipeImage(meta); err != nil {
			cleanupBlob(key)
			zap.L().Warn("CopyRecipe: create image metadata failed", zap.Error(err))
		}
	}
}

// DeleteBlob removes a stored image and its thumbnails.
func DeleteBlob(key string) error {
	for _, size := range thumbSizes {
		if err := storage.R().Delete(thumbKey(key, size)); err != nil {
			zap.L().Warn("Failed to delete thumbnail", zap.String("key", key), zap.Error(err))
		}
	}
	return storage.R().Delete(key)
}

// cleanupBlob best-effort removes a stored blob after a failed metadata insert.
func cleanupBlob(key string) {
	if delErr := DeleteBlob(key); delErr != nil {
		zap.L().Warn("Failed to clean up orphaned image blob", zap.String("key", key), zap.Error(delErr))
	}
}

// SanitizeFileName strips any path components from a client-supplied filename.
func SanitizeFileName(name string) string {
	name = filepath.Base(strings.ReplaceAll(name, "\\", "/"))
	if name == "" || name == "." {
		return "image"
	}
	return name
}
