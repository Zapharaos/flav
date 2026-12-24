package recipes

import (
	"errors"
	"strings"

	"github.com/Zapharaos/flav/backend/internal/family"
	"github.com/Zapharaos/flav/backend/internal/utils/dbutils"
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
// OwnerName, Permission, SharedWithFamily, ShareCount, FamilyShares and SharedWith
// are also populated — the last two are aggregated in the listing query itself, so a
// UI can name the families and preview the recipients without a request per row.
type Collection struct {
	ID          uuid.UUID `json:"id" db:"id"`
	UserID      uuid.UUID `json:"userId" db:"user_id"`
	Name        string    `json:"name" db:"name"`
	Description string    `json:"description" db:"description"`
	// FamilyIDs are the family groups this collection is shared with. Populated on the
	// owner's own reads only (GetCollection); empty for other viewers.
	FamilyIDs []uuid.UUID `json:"familyIds" db:"-"`
	// Source indicates the origin in a unified listing: "mine", "family", or "shared".
	// Resolved in SQL (collectionSourceExpr) so the listing can filter and paginate on it.
	Source string `json:"source" db:"source"`
	dbutils.ModelTimes

	RecipeCount int `json:"recipeCount" db:"recipe_count"`
	// Covers are the images of a few recipes the viewer can see in the collection, newest
	// first, to illustrate it. Populated by ListCollections only.
	Covers []CollectionCover `json:"covers" db:"-"`
	// Fields populated by the unified listing query.
	OwnerEmail string `json:"ownerEmail" db:"owner_email"`
	OwnerName  string `json:"ownerName" db:"owner_name"`
	Permission string `json:"permission" db:"permission"`
	// SharedWithFamily is true when the collection is granted to at least one family
	// group the viewer belongs to.
	SharedWithFamily bool `json:"sharedWithFamily" db:"shared_with_family"`
	// ShareCount is the number of explicit (non-family) shares on this collection.
	ShareCount int `json:"shareCount" db:"share_count"`
	// FamilyShares names the family groups this collection is shared with, restricted to
	// the groups the viewer belongs to: for the owner that is every grant, for anyone else
	// it is the groups through which they reach the collection. Lets a listing answer
	// "shared with which family?" without a request per row.
	FamilyShares []family.GroupRef `json:"familyShares" db:"-"`
	// SharedWith previews the explicit recipients, owner-only and capped at
	// dbutils.SharedWithPreviewLimit — pair it with ShareCount for the real total. Empty
	// for a non-owner: a recipient does not get to enumerate the other recipients.
	SharedWith []dbutils.ShareRecipient `json:"sharedWith" db:"-"`

	// Raw json_agg columns backing the two fields above; decoded by
	// decodeCollectionShareSummary and cleared so they never reach the JSON response.
	FamilySharesRaw []byte `json:"-" db:"family_shares"`
	SharedWithRaw   []byte `json:"-" db:"shared_with"`
}

// CollectionCover points to the main image of a recipe, of a collection or a meal plan.
type CollectionCover struct {
	RecipeID uuid.UUID `json:"recipeId"`
	ImageID  uuid.UUID `json:"imageId"`
}

// IngredientThumb points to the image of an ingredient.
type IngredientThumb struct {
	IngredientID uuid.UUID `json:"ingredientId"`
	ImageID      uuid.UUID `json:"imageId"`
}

// CollectionInput is the create/update payload for a collection.
type CollectionInput struct {
	Name        string `json:"name"`
	Description string `json:"description"`
	// FamilyIDs are the family groups this collection is shared with. Omit (null) on
	// create to use the families the owner shares with by default; send [] to keep it
	// private. On update, null leaves the current grants untouched.
	FamilyIDs *[]uuid.UUID `json:"familyIds" swaggertype:"array,string"`
}

// CollectionListFilter holds the filters for the unified ListCollections query.
type CollectionListFilter struct {
	// Sources filters by origin; nil/empty returns all (mine + family + shared).
	Sources []string
	// Search is an optional case-insensitive free-text filter on the collection name
	// and description; empty means no text filter.
	Search string
	// FamilyIDs narrows the result to collections granted to these family groups (the
	// viewer must belong to each). A non-empty value IMPLIES the family source: Sources
	// is ignored.
	FamilyIDs []uuid.UUID
	// AuthorIDs narrows the result to collections owned by these users.
	AuthorIDs []uuid.UUID
	// SharingState filters the owner's own collections on whether anyone else can reach them
	// (a user share or a family grant): "" = no filter, "private" = reachable by nobody,
	// "shared" = reachable by someone. Meaningful only on the owner's own rows.
	SharingState string
	// Limit/Offset paginate the result. Limit 0 means DefaultLimit; values above
	// MaxLimit are clamped. Both are applied in SQL, after the Sources filter.
	Limit  uint64
	Offset uint64
}

// Normalize applies the pagination defaults and clamps, mirroring ListFilter.Normalize.
func (f *CollectionListFilter) Normalize() {
	if f.Limit == 0 {
		f.Limit = DefaultLimit
	}
	if f.Limit > MaxLimit {
		f.Limit = MaxLimit
	}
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
	dbutils.ModelTimes

	SharedWithEmail string `json:"sharedWithEmail" db:"shared_with_email"`
	SharedWithName  string `json:"sharedWithName" db:"shared_with_name"`
}

// SharedCollection is a collection accessible to a viewer through a share or
// family membership. OwnerEmail, OwnerName and Permission are already embedded
// via Collection and populated by the shared/family listing queries.
type SharedCollection = Collection
