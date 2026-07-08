package recipes

import (
	"errors"
	"time"

	"github.com/google/uuid"
)

// Image roles (mirrors the DB CHECK). A cover/gallery image is recipe-level
// (step_id NULL); a step image is attached to a specific step.
// A video is recipe-level (step_id NULL).
const (
	ImageCover   = "cover"
	ImageGallery = "gallery"
	ImageStep    = "step"
	ImageVideo   = "video"
)

var validImageRoles = map[string]struct{}{
	ImageCover:   {},
	ImageGallery: {},
	ImageStep:    {},
	ImageVideo:   {},
}

// IsValidImageRole reports whether r is a known image role.
func IsValidImageRole(r string) bool {
	_, ok := validImageRoles[r]
	return ok
}

var (
	ErrRecipeImageNotFound = errors.New("recipe-image-not-found")
	ErrMIMENotAllowed      = errors.New("file type not allowed")
	ErrFileTooLarge        = errors.New("file exceeds the size limit for this media type")
	ErrCountExceeded       = errors.New("maximum media count reached for this recipe")
	ErrQuotaExceeded       = errors.New("storage quota exceeded")
)

// RecipeImagePatch carries the mutable fields of a RecipeImage.
// nil pointer = leave unchanged.
type RecipeImagePatch struct {
	Role     *string `json:"role,omitempty"`
	Position *int    `json:"position,omitempty"`
}

// RecipeImage is metadata about a picture attached to a recipe (cover/gallery) or
// to one of its steps. The file bytes live in the storage backend under
// StorageKey, which is never exposed over the API.
type RecipeImage struct {
	ID         uuid.UUID  `json:"id" db:"id"`
	RecipeID   uuid.UUID  `json:"recipeId" db:"recipe_id"`
	StepID     *uuid.UUID `json:"stepId,omitempty" db:"step_id"`
	UserID     uuid.UUID  `json:"userId" db:"user_id"`
	Role       string     `json:"role" db:"role"`
	Position   int        `json:"position" db:"position"`
	FileName   string     `json:"fileName" db:"file_name"`
	StorageKey string     `json:"-" db:"storage_key"`
	MimeType   string     `json:"mimeType" db:"mime_type"`
	SizeBytes  int64      `json:"sizeBytes" db:"size_bytes"`
	CreatedAt  time.Time  `json:"createdAt" db:"created_at"`
}
