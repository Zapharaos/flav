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
// In unified listings (ListCollections) the read-time fields Source, OwnerEmail,
// OwnerName, Permission, SharedWithFamily and ShareCount are also populated.
type Collection struct {
	ID          uuid.UUID `json:"id" db:"id"`
	UserID      uuid.UUID `json:"userId" db:"user_id"`
	Name        string    `json:"name" db:"name"`
	Description string    `json:"description" db:"description"`
	// FamilyPrivate, when true, hides this collection from the owner's family group.
	FamilyPrivate bool `json:"familyPrivate" db:"family_private"`
	// Source indicates the origin in a unified listing: "mine", "family", or "shared".
	Source string `json:"source" db:"-"`
	dbutils.ModelTimes

	RecipeCount int `json:"recipeCount" db:"recipe_count"`
	// Fields populated by the unified listing query.
	OwnerEmail string `json:"ownerEmail" db:"owner_email"`
	OwnerName  string `json:"ownerName" db:"owner_name"`
	Permission string `json:"permission" db:"permission"`
	// SharedWithFamily is true when the owner is in a family group and familyPrivate
	// is false (i.e. family members can see this collection).
	SharedWithFamily bool `json:"sharedWithFamily" db:"shared_with_family"`
	// ShareCount is the number of explicit (non-family) shares on this collection.
	ShareCount int `json:"shareCount" db:"share_count"`
}

// CollectionInput is the create/update payload for a collection.
type CollectionInput struct {
	Name          string `json:"name"`
	Description   string `json:"description"`
	FamilyPrivate bool   `json:"familyPrivate"`
}

// CollectionListFilter holds the filters for the unified ListCollections query.
type CollectionListFilter struct {
	// Sources filters by origin; nil/empty returns all (mine + family + shared).
	Sources []string
	// Search is an optional case-insensitive free-text filter on the collection name
	// and description; empty means no text filter.
	Search string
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

// SharedCollection is a collection accessible to a viewer through a share or
// family membership. OwnerEmail, OwnerName and Permission are already embedded
// via Collection and populated by the shared/family listing queries.
type SharedCollection = Collection
