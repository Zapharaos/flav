package wishlist

//go:generate go tool mockgen -source=repository.go -destination=mocks/mock_repository.go -package=mocks

import (
	"github.com/google/uuid"
)

// Repository is the persistence contract for wish lists. Owner-only operations
// (create/update/delete, archive) are scoped to the owner. Detail reads and item
// mutations are scoped by effective access (owner or a family co-member); mutations
// additionally require an edit-strength permission (family access is edit).
type Repository interface {
	// CreateWishList creates a named wish list for userID. Returns
	// ErrWishListNameConflict on a duplicate (case-insensitive) active name.
	CreateWishList(userID uuid.UUID, input WishListInput) (uuid.UUID, error)
	// ListWishLists returns a unified list of wish lists accessible to viewerID (own and
	// family), filtered by filter.Archived and optionally by filter.Sources (nil/empty =
	// all). Each list carries Source, OwnerEmail, OwnerName, Permission and
	// PrivateRecipeCount.
	ListWishLists(viewerID uuid.UUID, filter WishListListFilter) ([]WishList, error)
	// GetWishList returns a wish list accessible to actorID (owner or family) with the
	// owner's identity and the actor's effective permission. Its Items are filtered by
	// completion: fulfilled=false returns the active (outstanding) wishes, fulfilled=true
	// the done ones. found is false without access.
	GetWishList(actorID, id uuid.UUID, fulfilled bool) (WishListDetail, bool, error)
	// UpdateWishList renames / re-describes a wish list (owner only). Returns
	// ErrWishListNotFound when absent/not owned and ErrWishListNameConflict on a dup.
	UpdateWishList(ownerID, id uuid.UUID, input WishListInput) error
	// DeleteWishList deletes a wish list (owner only); items cascade.
	DeleteWishList(ownerID, id uuid.UUID) error
	// SetWishListArchived archives (archived=true) or restores (archived=false) a wish
	// list (owner only). Idempotent. Returns ErrWishListNotFound when absent/not owned,
	// and ErrWishListNameConflict when restoring collides with an active same-name list.
	SetWishListArchived(ownerID, id uuid.UUID, archived bool) error

	// AddWishListItem appends one wish (edit access required). A non-nil RecipeID must
	// reference a recipe accessible to the list owner (their own or one shared with
	// them), else ErrWishItemInvalid.
	AddWishListItem(actorID, listID uuid.UUID, input WishListItemInput) (uuid.UUID, error)
	// UpdateWishListItem updates a wish (edit access required); a non-nil RecipeID is
	// re-validated against the owner's access.
	UpdateWishListItem(actorID, listID, itemID uuid.UUID, input WishListItemInput) error
	// SetWishListItemFulfilled marks a wish done (fulfilled=true) or active again
	// (fulfilled=false), edit access required. Idempotent (re-marking keeps the original
	// fulfilled_at). This is the shared "tick it off" toggle any family member can use.
	SetWishListItemFulfilled(actorID, listID, itemID uuid.UUID, fulfilled bool) error
	// RemoveWishListItem removes a wish (edit access required).
	RemoveWishListItem(actorID, listID, itemID uuid.UUID) error
}
