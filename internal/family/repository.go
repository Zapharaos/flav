package family

import (
	"sync"
	"time"

	"github.com/google/uuid"
)

//go:generate go tool mockgen -source=repository.go -destination=mocks/mock_repository.go -package=mocks

// Repository is the persistence contract for family groups.
type Repository interface {
	// --- Group lifecycle ---

	// CreateGroup creates a new family group with creatorID as its first admin member.
	CreateGroup(creatorID uuid.UUID, name string) (uuid.UUID, error)
	// GetGroup returns the group by id.
	GetGroup(id uuid.UUID) (FamilyGroup, bool, error)
	// UpdateGroupName renames the group (admin only).
	UpdateGroupName(groupID, adminID uuid.UUID, name string) error
	// DeleteGroup disbands the group (admin only). CASCADE removes members and invitations.
	DeleteGroup(groupID, adminID uuid.UUID) error

	// --- Membership ---

	// GetMemberContext returns the group and role for a user.
	// found=false when the user does not belong to any group.
	GetMemberContext(userID uuid.UUID) (MemberContext, bool, error)
	// GetMyFamily returns the full group detail (members + pending invitations) for a user.
	GetMyFamily(userID uuid.UUID) (FamilyGroupDetail, bool, error)
	// ListMembers returns all members of a group.
	ListMembers(groupID uuid.UUID) ([]FamilyMember, error)
	// RemoveMember removes targetUserID from the group (actorID must be admin and not the target).
	RemoveMember(groupID, actorID, targetUserID uuid.UUID) error
	// LeaveGroup removes userID from the group. Returns ErrLastAdmin when the user is
	// the only admin and other members remain. Deletes the group if it becomes empty.
	LeaveGroup(groupID, userID uuid.UUID) error
	// SetMemberRole changes targetUserID's role to admin or member (actorID must be
	// admin or owner). The owner's role cannot be changed. Returns ErrLastAdmin when
	// the demotion would leave the group with no admin or owner.
	SetMemberRole(groupID, actorID, targetUserID uuid.UUID, role string) error

	// --- Invitations ---

	// CreateInvitation creates an invitation for invitedUserID. Returns
	// ErrInvitationAlreadyPending when a pending invite already exists for that user in
	// the group (enforced by the UNIQUE constraint).
	CreateInvitation(groupID, inviterID, invitedUserID uuid.UUID, expiresAt time.Time) (uuid.UUID, error)
	// GetInvitation returns an invitation by id with resolved display fields.
	GetInvitation(id uuid.UUID) (FamilyInvitation, bool, error)
	// ListPendingInvitations lists invitations that have not been accepted, declined, or
	// expired.
	ListPendingInvitations(groupID uuid.UUID) ([]FamilyInvitation, error)
	// AcceptInvitation marks the invitation accepted and inserts a family_member row in a
	// single transaction. Returns ErrInvitationExpired / ErrInvitationUsed when
	// applicable, ErrAlreadyInGroup on UNIQUE violation.
	AcceptInvitation(invitationID, userID uuid.UUID) error
	// DeclineInvitation marks the invitation declined (no member is inserted).
	DeclineInvitation(invitationID, userID uuid.UUID) error
	// CancelInvitation deletes a pending invitation (actorID must be admin of the group).
	CancelInvitation(groupID, adminID, invitationID uuid.UUID) error

	// --- Access helpers for other packages ---

	// AreInSameGroup reports whether two users share a family group.
	AreInSameGroup(userID1, userID2 uuid.UUID) (bool, error)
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
