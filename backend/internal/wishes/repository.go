package wishes

//go:generate go tool mockgen -source=repository.go -destination=mocks/mock_repository.go -package=mocks

import (
	"github.com/Zapharaos/flav/backend/internal/utils/dbutils"
	"github.com/google/uuid"
)

// Repository is the persistence contract for wishes. There is no list container: wishes
// form one flat family pool. Reads and mutations are scoped by visibility — a wish is
// visible to its author and, unless private, to the author's family co-members — and
// visibility implies mutability (any viewer may mark it fulfilled or delete it).
type Repository interface {
	// CreateWish adds a wish authored by authorID. A non-nil RecipeID must reference a
	// recipe accessible to authorID, else ErrWishInvalid.
	CreateWish(authorID uuid.UUID, input WishInput) (uuid.UUID, error)
	// ListWishes returns the unified pool visible to viewerID (own + family, minus other
	// members' private wishes), filtered by filter.Sources and filter.Fulfilled and
	// paginated. Returns the page and the total match count.
	ListWishes(viewerID uuid.UUID, filter WishFilter) ([]Wish, int64, error)
	// GetWish returns a wish visible to viewerID. found is false without access.
	GetWish(viewerID, id uuid.UUID) (Wish, bool, error)
	// ListWishAuthors lists the distinct authors of the wishes visible to the viewer,
	// each with a count. Powers the "filter by author" multiselect.
	ListWishAuthors(viewerID uuid.UUID) ([]dbutils.Author, error)
	// UpdateWish edits a wish the viewer can see (recipe/label/note/familyIds). A non-nil
	// RecipeID is re-validated against the author's access.
	UpdateWish(viewerID, id uuid.UUID, input WishInput) error
	// DeleteWish removes a wish the viewer can see.
	DeleteWish(viewerID, id uuid.UUID) error

	// --- Wish family grants ---
	//
	// A wish with no grant is private (author-only). Because a wish is mutable by anyone
	// who can see it, grants are filtered against the AUTHOR's memberships, not the
	// caller's: groups the author does not belong to are silently ignored.

	// ListWishFamilyShares lists the family groups a wish is shared with.
	ListWishFamilyShares(viewerID, wishID uuid.UUID) ([]uuid.UUID, error)
	// SetWishFamilyShares replaces a wish's family grants with exactly familyIDs.
	SetWishFamilyShares(viewerID, wishID uuid.UUID, familyIDs []uuid.UUID) error
	// SetWishFulfilled marks a wish done (fulfilled=true, recording viewerID as
	// fulfilled_by) or active again (fulfilled=false). Idempotent. Visible-to-viewer
	// required.
	SetWishFulfilled(viewerID, id uuid.UUID, fulfilled bool) error
}
