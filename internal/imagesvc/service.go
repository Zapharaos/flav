// Package imagesvc centralises the orchestration of recipe and ingredient images —
// writing the file blob to storage and the metadata row to the database as one
// logical unit — so both the HTTP handlers and the MCP tools share identical
// behaviour (including rollback on failure).
package imagesvc

import (
	"errors"
	"io"
	"path/filepath"
	"strings"

	"github.com/Zapharaos/flav-backend/internal/recipes"
	"github.com/Zapharaos/flav-backend/internal/storage"
	"github.com/google/uuid"
	"go.uber.org/zap"
)

// ErrStorageUnavailable is returned when the storage backend is not configured.
var ErrStorageUnavailable = errors.New("storage backend not configured")

// UploadRecipeImage stores the blob then records its metadata. If the metadata
// insert fails (e.g. the recipe is not owned by userID → recipes.ErrNotFound) the
// stored blob is removed so no orphan is left behind.
func UploadRecipeImage(userID, recipeID uuid.UUID, stepID *uuid.UUID, role, fileName, mimeType string, src io.Reader) (recipes.RecipeImage, error) {
	if storage.R() == nil {
		return recipes.RecipeImage{}, ErrStorageUnavailable
	}

	fileName = SanitizeFileName(fileName)
	imgID := uuid.New()
	key := "recipes/" + userID.String() + "/" + imgID.String() + filepath.Ext(fileName)

	size, err := storage.R().Save(key, src)
	if err != nil {
		return recipes.RecipeImage{}, err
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

	fileName = SanitizeFileName(fileName)
	imgID := uuid.New()
	key := "ingredients/" + ingredientID.String() + "/" + imgID.String() + filepath.Ext(fileName)

	size, err := storage.R().Save(key, src)
	if err != nil {
		return recipes.IngredientImage{}, err
	}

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

// cleanupBlob best-effort removes a stored blob after a failed metadata insert.
func cleanupBlob(key string) {
	if delErr := storage.R().Delete(key); delErr != nil {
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
