package planning

import (
	"errors"
	"strings"

	"github.com/Zapharaos/flav-backend/internal/utils/dbutils"
	"github.com/google/uuid"
)

var (
	// ErrMealPlanNameRequired is returned when a meal-plan payload has no name.
	ErrMealPlanNameRequired = errors.New("meal-plan-name-required")
	// ErrMealPlanNameConflict is returned when a user already has a meal plan with the
	// same (case-insensitive) name.
	ErrMealPlanNameConflict = errors.New("meal-plan-name-conflict")
	// ErrMealPlanNotFound is returned when a meal plan does not exist or is not
	// accessible to the acting user.
	ErrMealPlanNotFound = errors.New("meal-plan-not-found")
	// ErrMealPlanEntryEmpty is returned when an entry has neither a recipe nor a label.
	ErrMealPlanEntryEmpty = errors.New("meal-plan-entry-empty")
	// ErrMealPlanEntryNotFound is returned when an entry does not exist in the plan.
	ErrMealPlanEntryNotFound = errors.New("meal-plan-entry-not-found")
)

// MealPlan is a user-owned, named, ordered list of entries. EntryCount is derived at
// read time and never persisted.
type MealPlan struct {
	ID          uuid.UUID `json:"id" db:"id"`
	UserID      uuid.UUID `json:"userId" db:"user_id"`
	Name        string    `json:"name" db:"name"`
	Description string    `json:"description" db:"description"`
	dbutils.ModelTimes

	EntryCount int `json:"entryCount" db:"entry_count"`
}

// MealPlanEntry is one ordered line of a meal plan: either a reference to one of the
// owner's recipes (RecipeID set) or free text (Label). RecipeTitle is denormalized
// from the linked recipe at read time.
type MealPlanEntry struct {
	ID         uuid.UUID  `json:"id" db:"id"`
	MealPlanID uuid.UUID  `json:"mealPlanId" db:"meal_plan_id"`
	RecipeID   *uuid.UUID `json:"recipeId,omitempty" db:"recipe_id"`
	Position   int        `json:"position" db:"position"`
	Label      string     `json:"label" db:"label"`
	dbutils.ModelTimes

	RecipeTitle string `json:"recipeTitle,omitempty" db:"recipe_title"`
}

// MealPlanInput is the create/update payload for a meal plan.
type MealPlanInput struct {
	Name        string `json:"name"`
	Description string `json:"description"`
}

// Normalize trims surrounding whitespace before validation/persistence.
func (in *MealPlanInput) Normalize() {
	in.Name = strings.TrimSpace(in.Name)
	in.Description = strings.TrimSpace(in.Description)
}

// IsValid checks the meal-plan payload.
func (in MealPlanInput) IsValid() (bool, error) {
	if in.Name == "" {
		return false, ErrMealPlanNameRequired
	}
	return true, nil
}

// MealPlanEntryInput is the create/update payload for a single entry. RecipeID, when
// set, must reference one of the plan owner's recipes; otherwise Label carries the
// free text.
type MealPlanEntryInput struct {
	RecipeID *uuid.UUID `json:"recipeId"`
	Position int        `json:"position"`
	Label    string     `json:"label"`
}

// Normalize trims the label.
func (in *MealPlanEntryInput) Normalize() {
	in.Label = strings.TrimSpace(in.Label)
}

// IsValid requires an entry to carry either a recipe or a non-empty label.
func (in MealPlanEntryInput) IsValid() (bool, error) {
	if in.RecipeID == nil && in.Label == "" {
		return false, ErrMealPlanEntryEmpty
	}
	return true, nil
}

// MealPlanShare grants a user read/edit access to a meal plan. In owner-facing
// listings the SharedWith* fields carry the recipient.
type MealPlanShare struct {
	ID           uuid.UUID `json:"id" db:"id"`
	MealPlanID   uuid.UUID `json:"mealPlanId" db:"meal_plan_id"`
	OwnerID      uuid.UUID `json:"ownerId" db:"owner_id"`
	SharedWithID uuid.UUID `json:"sharedWithId" db:"shared_with_id"`
	Permission   string    `json:"permission" db:"permission"`
	dbutils.ModelTimes

	SharedWithEmail string `json:"sharedWithEmail" db:"shared_with_email"`
	SharedWithName  string `json:"sharedWithName" db:"shared_with_name"`
}

// SharedMealPlan is a meal plan accessible to a viewer through a share, annotated
// with the owner's identity and the viewer's effective permission.
type SharedMealPlan struct {
	MealPlan
	OwnerEmail string `json:"ownerEmail" db:"owner_email"`
	OwnerName  string `json:"ownerName" db:"owner_name"`
	Permission string `json:"permission" db:"permission"`
}

// MealPlanDetail is a meal plan with its ordered entries, the owner's identity and
// the viewer's effective permission. Serves both the owner and shared recipients.
type MealPlanDetail struct {
	MealPlan
	OwnerEmail string          `json:"ownerEmail" db:"owner_email"`
	OwnerName  string          `json:"ownerName" db:"owner_name"`
	Permission string          `json:"permission" db:"permission"`
	Entries    []MealPlanEntry `json:"entries"`
}
