package planning

import (
	"errors"
	"strings"
	"time"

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
	// ErrMealPlanEntryServingsInvalid is returned when an entry's servings override is
	// set but not strictly positive.
	ErrMealPlanEntryServingsInvalid = errors.New("meal-plan-entry-servings-invalid")
)

// MealPlan is a user-owned, named, ordered list of entries. EntryCount is derived at
// read time and never persisted. FirstScheduledAt / LastScheduledAt are the min/max
// scheduled_at across the plan's entries (nil when no entry is scheduled), also derived
// at read time. ArchivedAt is nil for an active plan and carries the archival time
// otherwise (archiving is owner-only; archived plans are hidden from the default
// owner/shared listings).
type MealPlan struct {
	ID          uuid.UUID  `json:"id" db:"id"`
	UserID      uuid.UUID  `json:"userId" db:"user_id"`
	Name        string     `json:"name" db:"name"`
	Description string     `json:"description" db:"description"`
	ArchivedAt  *time.Time `json:"archivedAt,omitempty" db:"archived_at"`
	dbutils.ModelTimes

	EntryCount       int        `json:"entryCount" db:"entry_count"`
	FirstScheduledAt *time.Time `json:"firstScheduledAt,omitempty" db:"first_scheduled_at"`
	LastScheduledAt  *time.Time `json:"lastScheduledAt,omitempty" db:"last_scheduled_at"`
}

// MealPlanEntry is one line of a meal plan: either a reference to a recipe accessible to
// the plan owner (RecipeID set, owned or shared) or free text (Label). RecipeTitle is
// denormalized from the linked recipe at read time. Cooked is a shared checkbox (toggled
// like a shopping-list item's Checked, so an edit-recipient can tick it off) and
// ScheduledAt, when set, is when the entry is planned to be eaten. Entries have no manual
// position: they are ordered by ScheduledAt (dated first, chronologically; undated last,
// by CreatedAt). Servings, when set, is the number of persons this entry is planned for,
// distinct from the recipe's own servings; nil means "use the recipe's servings" and it
// scales the ingredient quantities when a shopping list is generated from the plan.
type MealPlanEntry struct {
	ID          uuid.UUID  `json:"id" db:"id"`
	MealPlanID  uuid.UUID  `json:"mealPlanId" db:"meal_plan_id"`
	RecipeID    *uuid.UUID `json:"recipeId,omitempty" db:"recipe_id"`
	Label       string     `json:"label" db:"label"`
	Cooked      bool       `json:"cooked" db:"cooked"`
	ScheduledAt *time.Time `json:"scheduledAt,omitempty" db:"scheduled_at"`
	Servings    *int       `json:"servings,omitempty" db:"servings"`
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
// set, must reference a recipe accessible to the plan owner (owned or shared); otherwise
// Label carries the free text. ScheduledAt is optional and sets/clears the planned time
// authoritatively (a full update with a nil ScheduledAt clears it); it also drives
// ordering. Servings is the optional number of persons for this entry (nil = the recipe's
// own servings); a full update with a nil Servings clears the override. Cooked is not part
// of this payload — it is a status toggled via MealPlanEntryPatch and preserved across
// structural edits. There is no manual position field.
type MealPlanEntryInput struct {
	RecipeID    *uuid.UUID `json:"recipeId"`
	Label       string     `json:"label"`
	ScheduledAt *time.Time `json:"scheduledAt"`
	Servings    *int       `json:"servings"`
}

// Normalize trims the label.
func (in *MealPlanEntryInput) Normalize() {
	in.Label = strings.TrimSpace(in.Label)
}

// IsValid requires an entry to carry either a recipe or a non-empty label. ScheduledAt
// stays optional; Servings, when set, must be strictly positive.
func (in MealPlanEntryInput) IsValid() (bool, error) {
	if in.RecipeID == nil && in.Label == "" {
		return false, ErrMealPlanEntryEmpty
	}
	if in.Servings != nil && *in.Servings <= 0 {
		return false, ErrMealPlanEntryServingsInvalid
	}
	return true, nil
}

// MealPlanEntryPatch is a partial status update for an entry: a nil field is left
// unchanged. It is the lightweight path that lets an owner or edit-recipient tick the
// Cooked checkbox or nudge ScheduledAt without re-sending the whole entry. Note:
// ScheduledAt cannot be cleared back to NULL through a patch (nil means "unchanged");
// use a full UpdateMealPlanEntry with a nil ScheduledAt to clear it.
type MealPlanEntryPatch struct {
	Cooked      *bool      `json:"cooked"`
	ScheduledAt *time.Time `json:"scheduledAt"`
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
