package recipes

import (
	"errors"

	"github.com/Zapharaos/flav-backend/internal/utils/dbutils"
	"github.com/google/uuid"
)

var (
	ErrUtensilNameRequired = errors.New("utensil-name-required")
	ErrUtensilNotFound     = errors.New("utensil-not-found")
)

// Utensil is an entry in the shared, app-level utensil library. Same rules as
// Ingredient: shared by all users, created by anyone, edited/deleted by admins
// only, names unique case-insensitively.
type Utensil struct {
	ID        uuid.UUID  `json:"id" db:"id"`
	Name      string     `json:"name" db:"name"`
	CreatedBy *uuid.UUID `json:"createdBy,omitempty" db:"created_by"`
	dbutils.ModelTimes
}

// IsValid checks a utensil before persistence.
func (u Utensil) IsValid() (bool, error) {
	if u.Name == "" {
		return false, ErrUtensilNameRequired
	}
	return true, nil
}
