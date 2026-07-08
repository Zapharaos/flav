// Package notifications is a small, self-contained domain for user-facing in-app
// notifications. It is intentionally decoupled from auth events (a security/audit
// log) and never sends emails — delivery is in-app only, read via the HTTP API.
package notifications

import (
	"errors"
	"sync"
	"time"

	"github.com/google/uuid"
)

// Notification types. The model is generic so new event kinds can reuse it.
const (
	// TypeRecipeShared: someone shared a single recipe with the recipient.
	TypeRecipeShared = "recipe_shared"
	// TypeNotebookShared: someone shared their whole notebook with the recipient.
	TypeNotebookShared = "notebook_shared"
	// TypeCollectionShared: someone shared a named collection with the recipient.
	TypeCollectionShared = "collection_shared"
	// TypeMealPlanShared: someone shared a meal plan with the recipient.
	TypeMealPlanShared = "meal_plan_shared"
	// TypeShoppingListShared: someone shared a shopping list with the recipient.
	TypeShoppingListShared = "shopping_list_shared"

	// TypeFamilyInvited: the recipient was invited to join a family group.
	TypeFamilyInvited = "family_invited"
	// TypeFamilyMemberJoined: a new member accepted an invitation and joined the group.
	TypeFamilyMemberJoined = "family_member_joined"
	// TypeFamilyMemberLeft: a member voluntarily left the group.
	TypeFamilyMemberLeft = "family_member_left"
	// TypeFamilyMemberRemoved: an admin removed a member from the group.
	TypeFamilyMemberRemoved = "family_member_removed"
)

// ErrNotFound is returned when a notification does not exist or is not owned by the
// acting user.
var ErrNotFound = errors.New("notification-not-found")

// Notification is a single in-app notification addressed to a recipient (UserID). The
// Actor*/Recipe*/Collection* read-only fields are resolved by joins at read time and
// never persisted directly.
type Notification struct {
	ID                 uuid.UUID  `json:"id" db:"id"`
	UserID             uuid.UUID  `json:"userId" db:"user_id"`
	Type               string     `json:"type" db:"type"`
	ActorID            *uuid.UUID `json:"actorId,omitempty" db:"actor_id"`
	RecipeID           *uuid.UUID `json:"recipeId,omitempty" db:"recipe_id"`
	CollectionID       *uuid.UUID `json:"collectionId,omitempty" db:"collection_id"`
	MealPlanID         *uuid.UUID `json:"mealPlanId,omitempty" db:"meal_plan_id"`
	ShoppingListID     *uuid.UUID `json:"shoppingListId,omitempty" db:"shopping_list_id"`
	FamilyGroupID      *uuid.UUID `json:"familyGroupId,omitempty" db:"family_group_id"`
	FamilyInvitationID *uuid.UUID `json:"familyInvitationId,omitempty" db:"family_invitation_id"`
	Permission         string     `json:"permission,omitempty" db:"permission"`
	ReadAt             *time.Time `json:"readAt,omitempty" db:"read_at"`
	CreatedAt          time.Time  `json:"createdAt" db:"created_at"`

	// Resolved at read time (joins); empty when the referenced row is absent.
	ActorEmail       string `json:"actorEmail,omitempty" db:"actor_email"`
	ActorName        string `json:"actorName,omitempty" db:"actor_name"`
	RecipeTitle      string `json:"recipeTitle,omitempty" db:"recipe_title"`
	CollectionName   string `json:"collectionName,omitempty" db:"collection_name"`
	MealPlanName     string `json:"mealPlanName,omitempty" db:"meal_plan_name"`
	ShoppingListName string `json:"shoppingListName,omitempty" db:"shopping_list_name"`
	FamilyGroupName  string `json:"familyGroupName,omitempty" db:"family_group_name"`
}

// ListResult is a page of notifications together with the total and unread counts, so
// a client can render both the list and an unread badge from one response.
type ListResult struct {
	Items  []Notification `json:"items"`
	Total  int64          `json:"total"`
	Unread int64          `json:"unread"`
	Limit  uint64         `json:"limit"`
	Offset uint64         `json:"offset"`
}

// Repository is the persistence contract for notifications. Every method is scoped to
// the recipient (userID): a user only ever reads or mutates their own notifications.
type Repository interface {
	// Create inserts a notification and returns its id. Best-effort by callers: a
	// failure to notify must never fail the underlying action (e.g. a share).
	Create(n Notification) (uuid.UUID, error)
	// List returns a page of the user's notifications (newest first) with the total
	// and unread counts. When onlyUnread is true, only unread items are returned (the
	// counts still describe the full inbox).
	List(userID uuid.UUID, onlyUnread bool, limit, offset uint64) (ListResult, error)
	// CountUnread returns the number of unread notifications for the user.
	CountUnread(userID uuid.UUID) (int64, error)
	// MarkRead marks one notification read. Returns ErrNotFound if it does not exist
	// or belongs to another user.
	MarkRead(userID, id uuid.UUID) error
	// MarkAllRead marks every unread notification of the user read (no-op if none).
	MarkAllRead(userID uuid.UUID) error
	// Delete removes a notification. Returns ErrNotFound if absent or not owned.
	Delete(userID, id uuid.UUID) error
}

var (
	_globalRepositoryMu sync.RWMutex
	_globalRepository   Repository
)

// R accesses the global repository singleton.
func R() Repository {
	_globalRepositoryMu.RLock()
	defer _globalRepositoryMu.RUnlock()
	return _globalRepository
}

// ReplaceGlobals sets the global repository singleton and returns a restore func.
func ReplaceGlobals(repository Repository) func() {
	_globalRepositoryMu.Lock()
	defer _globalRepositoryMu.Unlock()

	prev := _globalRepository
	_globalRepository = repository
	return func() { ReplaceGlobals(prev) }
}
