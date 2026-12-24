// Package family manages family groups — sets of users whose content is
// automatically shared: recipes to read, planning to edit. A user may belong to several groups
// (multi-membership); within a single group a user appears at most once.
package family

import (
	"errors"
	"time"

	"github.com/Zapharaos/flav/backend/internal/utils/dbutils"
	"github.com/google/uuid"
)

// Member roles within a family group. Owner is the group creator and cannot be demoted.
const (
	RoleOwner  = "owner"
	RoleAdmin  = "admin"
	RoleMember = "member"
)

var (
	ErrGroupNotFound            = errors.New("family-group-not-found")
	ErrAlreadyInGroup           = errors.New("family-already-in-group")
	ErrNotMember                = errors.New("family-not-a-member")
	ErrForbidden                = errors.New("family-forbidden")
	ErrInvitationNotFound       = errors.New("family-invitation-not-found")
	ErrInvitationExpired        = errors.New("family-invitation-expired")
	ErrInvitationUsed           = errors.New("family-invitation-already-used")
	ErrInvitationAlreadyPending = errors.New("family-invitation-already-pending")
	ErrLastAdmin                = errors.New("family-last-admin-cannot-leave")
	ErrCannotRemoveSelf         = errors.New("family-cannot-remove-self-use-leave")
)

// FamilyGroup is a named household whose members share content automatically.
type FamilyGroup struct {
	ID         uuid.UUID `json:"id" db:"id"`
	Name       string    `json:"name" db:"name"`
	AvatarKey  *string   `json:"avatarKey,omitempty" db:"avatar_key"`
	AvatarMIME *string   `json:"avatarMime,omitempty" db:"avatar_mime"`
	dbutils.ModelTimes
}

// FamilyMember is a user who belongs to a FamilyGroup.
type FamilyMember struct {
	ID            uuid.UUID  `json:"id" db:"id"`
	FamilyGroupID uuid.UUID  `json:"familyGroupId" db:"family_group_id"`
	UserID        uuid.UUID  `json:"userId" db:"user_id"`
	Role          string     `json:"role" db:"role"`
	InvitedByID   *uuid.UUID `json:"invitedById,omitempty" db:"invited_by_id"`
	JoinedAt      time.Time  `json:"joinedAt" db:"joined_at"`
	CreatedAt     time.Time  `json:"createdAt" db:"created_at"`

	// Resolved by JOIN at read time.
	UserEmail string `json:"userEmail,omitempty" db:"user_email"`
	UserName  string `json:"userName,omitempty" db:"user_name"`
}

// FamilyInvitation is a pending invite from an admin to a registered user.
// It is surfaced to the recipient via a notification (TypeFamilyInvited).
type FamilyInvitation struct {
	ID            uuid.UUID  `json:"id" db:"id"`
	FamilyGroupID uuid.UUID  `json:"familyGroupId" db:"family_group_id"`
	InvitedByID   *uuid.UUID `json:"invitedById,omitempty" db:"invited_by_id"`
	InvitedUserID uuid.UUID  `json:"invitedUserId" db:"invited_user_id"`
	AcceptedAt    *time.Time `json:"acceptedAt,omitempty" db:"accepted_at"`
	DeclinedAt    *time.Time `json:"declinedAt,omitempty" db:"declined_at"`
	ExpiresAt     time.Time  `json:"expiresAt" db:"expires_at"`
	CreatedAt     time.Time  `json:"createdAt" db:"created_at"`

	// Resolved by JOIN at read time.
	InvitedUserEmail string `json:"invitedUserEmail,omitempty" db:"invited_user_email"`
	InvitedUserName  string `json:"invitedUserName,omitempty" db:"invited_user_name"`
	GroupName        string `json:"groupName,omitempty" db:"group_name"`
}

// ShareDefaults says what a member shares with the group by default when creating it. It is
// personal: a group's detail only ever carries the viewer's own.
type ShareDefaults struct {
	// ShareRecipes covers recipes and collections.
	ShareRecipes bool `json:"shareRecipes"`
	// SharePlanning covers meal plans, shopping lists and wishes.
	SharePlanning bool `json:"sharePlanning"`
}

// FamilyGroupDetail is the full view returned by GetFamily / ListMyFamilies.
type FamilyGroupDetail struct {
	FamilyGroup
	ShareDefaults
	Members            []FamilyMember     `json:"members"`
	PendingInvitations []FamilyInvitation `json:"pendingInvitations"`
}

// GroupRef is a family group reduced to what a UI needs to name it. It is embedded in
// the other domains' list payloads (meal plans, shopping lists, wishes) so a listing can
// answer "shared with which family?" without a follow-up request per row — the value is
// aggregated in the listing query itself.
//
// The domains that expose it only ever list the groups the VIEWER belongs to. For the
// owner that is every group the entity is granted to (a grant only ever targets one of
// the owner's own groups); for anyone else it is exactly the groups through which they
// reach the entity. One predicate, two useful readings.
type GroupRef struct {
	ID   uuid.UUID `json:"id"`
	Name string    `json:"name"`
}

// MemberContext is the minimal context needed by access-check helpers; loaded by a
// single indexed query on family_members(user_id).
type MemberContext struct {
	GroupID uuid.UUID
	Role    string
	ShareDefaults
}
