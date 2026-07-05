package recipes

import (
	"errors"
	"strings"

	"github.com/Zapharaos/flav-backend/internal/utils/dbutils"
	"github.com/google/uuid"
)

var (
	// ErrCollectionNameRequired is returned when a collection payload has no name.
	ErrCollectionNameRequired = errors.New("recipe-collection-name-required")
	// ErrCollectionNameConflict is returned when a user already has a collection with
	// the same (case-insensitive) name.
	ErrCollectionNameConflict = errors.New("recipe-collection-name-conflict")
	// ErrCollectionNotFound is returned when a collection does not exist or is not
	// owned by the acting user.
	ErrCollectionNotFound = errors.New("recipe-collection-not-found")
)

// Collection is a user-owned, named folder ("Desserts", "Weeknight") grouping a
// subset of that user's recipes (many-to-many). RecipeCount is derived at read
// time (counting non-deleted member recipes) and never persisted.
type Collection struct {
	ID          uuid.UUID `json:"id" db:"id"`
	UserID      uuid.UUID `json:"userId" db:"user_id"`
	Name        string    `json:"name" db:"name"`
	Description string    `json:"description" db:"description"`
	dbutils.ModelTimes

	RecipeCount int `json:"recipeCount" db:"recipe_count"`
}

// CollectionInput is the create/update payload for a collection.
type CollectionInput struct {
	Name        string `json:"name"`
	Description string `json:"description"`
}

// Normalize trims surrounding whitespace before validation/persistence.
func (in *CollectionInput) Normalize() {
	in.Name = strings.TrimSpace(in.Name)
	in.Description = strings.TrimSpace(in.Description)
}

// IsValid checks the collection payload.
func (in CollectionInput) IsValid() (bool, error) {
	if in.Name == "" {
		return false, ErrCollectionNameRequired
	}
	return true, nil
}

// CollectionShare grants a user access to every recipe currently in a named
// collection. In owner-facing listings the SharedWith* fields carry the recipient.
type CollectionShare struct {
	ID           uuid.UUID `json:"id" db:"id"`
	CollectionID uuid.UUID `json:"collectionId" db:"collection_id"`
	OwnerID      uuid.UUID `json:"ownerId" db:"owner_id"`
	SharedWithID uuid.UUID `json:"sharedWithId" db:"shared_with_id"`
	Permission   string    `json:"permission" db:"permission"`
	// IncludeNote reports whether this grant exposes recipes' private notes.
	IncludeNote bool `json:"includeNote" db:"include_note"`
	dbutils.ModelTimes

	SharedWithEmail string `json:"sharedWithEmail" db:"shared_with_email"`
	SharedWithName  string `json:"sharedWithName" db:"shared_with_name"`
}

// SharedCollection is a collection accessible to a viewer through a share,
// annotated with the owner's identity and the viewer's effective permission.
type SharedCollection struct {
	Collection
	OwnerEmail string `json:"ownerEmail" db:"owner_email"`
	OwnerName  string `json:"ownerName" db:"owner_name"`
	Permission string `json:"permission" db:"permission"`
}
