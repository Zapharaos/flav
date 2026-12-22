// Package planning holds two user-owned, shareable entities: meal plans (a simple
// ordered list of recipe/free-text entries) and shopping lists (free-form items that
// can also be generated from recipes or a whole meal plan). Both reuse the recipes
// sharing model: a user→user grant carries a read/edit permission and ownership never
// transfers. The package depends read-only on the recipes package for the share
// permission vocabulary and for shopping-list generation.
package planning

import (
	"errors"

	"github.com/Zapharaos/flav/backend/internal/recipes"
)

// permOwner is the effective permission returned for the owner of a resource. It is
// stronger than recipes.SharePermEdit and is never persisted.
const permOwner = "owner"

// ErrForbidden is returned when a recipient holding only a read grant attempts a
// mutation that requires edit (e.g. adding an item to a shared shopping list).
var ErrForbidden = errors.New("planning-forbidden")

// canEdit reports whether an effective permission allows mutations (owner or edit).
func canEdit(permission string) bool {
	return permission == recipes.SharePermEdit || permission == permOwner
}
