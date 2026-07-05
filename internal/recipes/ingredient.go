package recipes

import (
	"errors"
	"time"

	"github.com/Zapharaos/flav-backend/internal/utils/dbutils"
	"github.com/google/uuid"
)

var (
	ErrIngredientNameRequired = errors.New("ingredient-name-required")
	ErrIngredientNotFound     = errors.New("ingredient-not-found")
	ErrImageNotFound          = errors.New("image-not-found")
)

// Ingredient is an entry in the shared, app-level ingredient library. It is NOT
// user-scoped: every user sees the same catalogue. Any authenticated user may
// create a new ingredient (CreatedBy records who), but only an admin may rename or
// delete one. Names are unique case-insensitively.
type Ingredient struct {
	ID        uuid.UUID  `json:"id" db:"id"`
	Name      string     `json:"name" db:"name"`
	CreatedBy *uuid.UUID `json:"createdBy,omitempty" db:"created_by"`
	dbutils.ModelTimes
}

// IsValid checks an ingredient before persistence.
func (in Ingredient) IsValid() (bool, error) {
	if in.Name == "" {
		return false, ErrIngredientNameRequired
	}
	return true, nil
}

// IngredientImage is metadata about a picture attached to a shared ingredient. The
// bytes live in storage under StorageKey, which is never exposed over the API.
type IngredientImage struct {
	ID           uuid.UUID  `json:"id" db:"id"`
	IngredientID uuid.UUID  `json:"ingredientId" db:"ingredient_id"`
	UserID       *uuid.UUID `json:"userId,omitempty" db:"user_id"`
	Position     int        `json:"position" db:"position"`
	FileName     string     `json:"fileName" db:"file_name"`
	StorageKey   string     `json:"-" db:"storage_key"`
	MimeType     string     `json:"mimeType" db:"mime_type"`
	SizeBytes    int64      `json:"sizeBytes" db:"size_bytes"`
	CreatedAt    time.Time  `json:"createdAt" db:"created_at"`
}

// RecipeIngredient is one line of a recipe's ingredient list: a reference to a
// shared Ingredient together with the quantity/unit specific to this recipe.
// Name is denormalized from the linked ingredient at read time for convenience.
type RecipeIngredient struct {
	ID           uuid.UUID `json:"id" db:"id"`
	RecipeID     uuid.UUID `json:"recipeId" db:"recipe_id"`
	IngredientID uuid.UUID `json:"ingredientId" db:"ingredient_id"`
	Name         string    `json:"name" db:"name"`
	Position     int       `json:"position" db:"position"`
	Quantity     *float64  `json:"quantity,omitempty" db:"quantity"`
	Unit         string    `json:"unit" db:"unit"`
	Note         string    `json:"note" db:"note"`
}

// IngredientInput is one line of the recipe create/update payload. The ingredient
// is addressed by name (resolved to a shared library entry, created if new).
type IngredientInput struct {
	Name     string   `json:"name"`
	Quantity *float64 `json:"quantity"`
	Unit     string   `json:"unit"`
	Note     string   `json:"note"`
}
