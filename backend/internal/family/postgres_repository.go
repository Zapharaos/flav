package family

import (
	"database/sql"
	"errors"
	"time"

	"github.com/Zapharaos/flav/backend/internal/utils"
	"github.com/Zapharaos/flav/backend/internal/utils/dbutils"
	"github.com/google/uuid"
	"github.com/jmoiron/sqlx"
)

const (
	groupTable      = "family_groups"
	memberTable     = "family_members"
	invitationTable = "family_invitations"
	usersTable      = "users"
)

// PostgresRepository implements Repository against a PostgreSQL database.
type PostgresRepository struct {
	conn *sqlx.DB
}

// NewPostgresRepository returns a new instance of PostgresRepository.
func NewPostgresRepository(dbClient *sqlx.DB) Repository {
	return &PostgresRepository{conn: dbClient}
}

// --- Group lifecycle -----------------------------------------------------------

// CreateGroup creates a new family group with creatorID as the first admin member.
func (r *PostgresRepository) CreateGroup(creatorID uuid.UUID, name string) (uuid.UUID, error) {
	groupID := uuid.New()
	now := utils.GetNowTZ()

	tx, err := r.conn.Begin()
	if err != nil {
		return uuid.Nil, err
	}
	defer tx.Rollback() //nolint:errcheck

	_, err = tx.Exec(
		`INSERT INTO `+groupTable+` (id, name, updated_at, created_at) VALUES ($1, $2, $3, $3)`,
		groupID, name, now,
	)
	if err != nil {
		return uuid.Nil, err
	}

	_, err = tx.Exec(
		`INSERT INTO `+memberTable+` (id, family_group_id, user_id, role, joined_at, created_at)
		 VALUES ($1, $2, $3, $4, $5, $5)`,
		uuid.New(), groupID, creatorID, RoleOwner, now,
	)
	if err != nil {
		if utils.UniqueViolation(err) != nil {
			return uuid.Nil, ErrAlreadyInGroup
		}
		return uuid.Nil, err
	}

	return groupID, tx.Commit()
}

// GetGroup returns the group by id.
func (r *PostgresRepository) GetGroup(id uuid.UUID) (FamilyGroup, bool, error) {
	rows, err := r.conn.Query(
		`SELECT id, name, avatar_key, avatar_mime, updated_at, created_at FROM `+groupTable+` WHERE id = $1`,
		id,
	)
	if err != nil {
		return FamilyGroup{}, false, err
	}
	defer rows.Close()
	return dbutils.ScanFirstStruct[FamilyGroup](rows)
}

// UpdateGroupName renames the group (adminID must be an admin of the group).
func (r *PostgresRepository) UpdateGroupName(groupID, adminID uuid.UUID, name string) error {
	if err := r.requireAdmin(groupID, adminID); err != nil {
		return err
	}
	result, err := r.conn.Exec(
		`UPDATE `+groupTable+` SET name = $1, updated_at = $2 WHERE id = $3`,
		name, utils.GetNowTZ(), groupID,
	)
	if err != nil {
		return err
	}
	affected, err := result.RowsAffected()
	if err != nil {
		return err
	}
	if affected == 0 {
		return ErrGroupNotFound
	}
	return nil
}

// DeleteGroup disbands the group (adminID must be admin). CASCADE removes members
// and invitations.
func (r *PostgresRepository) DeleteGroup(groupID, adminID uuid.UUID) error {
	if err := r.requireAdmin(groupID, adminID); err != nil {
		return err
	}
	result, err := r.conn.Exec(`DELETE FROM `+groupTable+` WHERE id = $1`, groupID)
	if err != nil {
		return err
	}
	affected, err := result.RowsAffected()
	if err != nil {
		return err
	}
	if affected == 0 {
		return ErrGroupNotFound
	}
	return nil
}

// --- Membership ---------------------------------------------------------------

// ListMemberContexts returns every group and role the user belongs to.
func (r *PostgresRepository) ListMemberContexts(userID uuid.UUID) ([]MemberContext, error) {
	rows, err := r.conn.Query(
		`SELECT family_group_id, role, share_recipes, share_planning FROM `+memberTable+` WHERE user_id = $1 ORDER BY joined_at`,
		userID,
	)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []MemberContext
	for rows.Next() {
		var ctx MemberContext
		if err := rows.Scan(&ctx.GroupID, &ctx.Role, &ctx.ShareRecipes, &ctx.SharePlanning); err != nil {
			return nil, err
		}
		out = append(out, ctx)
	}
	return out, rows.Err()
}

// GetMemberContextIn returns the role a user holds in a specific group.
func (r *PostgresRepository) GetMemberContextIn(userID, groupID uuid.UUID) (MemberContext, bool, error) {
	var ctx MemberContext
	err := r.conn.QueryRow(
		`SELECT family_group_id, role, share_recipes, share_planning FROM `+memberTable+` WHERE user_id = $1 AND family_group_id = $2`,
		userID, groupID,
	).Scan(&ctx.GroupID, &ctx.Role, &ctx.ShareRecipes, &ctx.SharePlanning)
	if errors.Is(err, sql.ErrNoRows) {
		return MemberContext{}, false, nil
	}
	if err != nil {
		return MemberContext{}, false, err
	}
	return ctx, true, nil
}

// memberSelect is the SELECT list for a family member row with resolved user fields.
const memberSelect = `m.id, m.family_group_id, m.user_id, m.role, m.invited_by_id,
	m.joined_at, m.created_at,
	COALESCE(u.email, '')                             AS user_email,
	COALESCE(u.first_name || ' ' || u.last_name, '') AS user_name`

const memberJoin = ` FROM ` + memberTable + ` m LEFT JOIN ` + usersTable + ` u ON u.id = m.user_id`

// groupDetail loads the full detail (members + pending invitations) of a group for one of its members.
func (r *PostgresRepository) groupDetail(viewer MemberContext) (FamilyGroupDetail, bool, error) {
	groupID := viewer.GroupID
	group, found, err := r.GetGroup(groupID)
	if err != nil || !found {
		return FamilyGroupDetail{}, false, err
	}

	members, err := r.ListMembers(groupID)
	if err != nil {
		return FamilyGroupDetail{}, false, err
	}

	invitations, err := r.ListPendingInvitations(groupID)
	if err != nil {
		return FamilyGroupDetail{}, false, err
	}

	return FamilyGroupDetail{
		FamilyGroup:        group,
		ShareDefaults:      viewer.ShareDefaults,
		Members:            members,
		PendingInvitations: invitations,
	}, true, nil
}

// GetFamily returns the full detail of a single group the user belongs to.
func (r *PostgresRepository) GetFamily(userID, groupID uuid.UUID) (FamilyGroupDetail, bool, error) {
	ctx, member, err := r.GetMemberContextIn(userID, groupID)
	if err != nil || !member {
		return FamilyGroupDetail{}, false, err
	}
	return r.groupDetail(ctx)
}

// ListMyFamilies returns the full detail of every group the user belongs to.
func (r *PostgresRepository) ListMyFamilies(userID uuid.UUID) ([]FamilyGroupDetail, error) {
	contexts, err := r.ListMemberContexts(userID)
	if err != nil {
		return nil, err
	}
	details := make([]FamilyGroupDetail, 0, len(contexts))
	for _, ctx := range contexts {
		detail, found, err := r.groupDetail(ctx)
		if err != nil {
			return nil, err
		}
		if found {
			details = append(details, detail)
		}
	}
	return details, nil
}

// ListMembers returns all members of a group.
func (r *PostgresRepository) ListMembers(groupID uuid.UUID) ([]FamilyMember, error) {
	rows, err := r.conn.Query(
		`SELECT `+memberSelect+memberJoin+` WHERE m.family_group_id = $1 ORDER BY m.joined_at`,
		groupID,
	)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	return dbutils.ScanAllStruct[FamilyMember](rows)
}

// RemoveMember removes targetUserID from the group (actorID must be admin and not target).
// The owner cannot be removed.
func (r *PostgresRepository) RemoveMember(groupID, actorID, targetUserID uuid.UUID) error {
	if actorID == targetUserID {
		return ErrCannotRemoveSelf
	}
	if err := r.requireAdmin(groupID, actorID); err != nil {
		return err
	}
	target, found, err := r.GetMemberContextIn(targetUserID, groupID)
	if err != nil {
		return err
	}
	if !found {
		return ErrNotMember
	}
	if target.Role == RoleOwner {
		return ErrForbidden
	}
	result, err := r.conn.Exec(
		`DELETE FROM `+memberTable+` WHERE family_group_id = $1 AND user_id = $2`,
		groupID, targetUserID,
	)
	if err != nil {
		return err
	}
	affected, err := result.RowsAffected()
	if err != nil {
		return err
	}
	if affected == 0 {
		return ErrNotMember
	}
	return nil
}

// LeaveGroup removes userID from the group. Returns ErrLastAdmin when the user is
// the only admin or owner and other members remain. Deletes the group when it becomes empty.
func (r *PostgresRepository) LeaveGroup(groupID, userID uuid.UUID) error {
	ctx, found, err := r.GetMemberContextIn(userID, groupID)
	if err != nil {
		return err
	}
	if !found {
		return ErrNotMember
	}

	if ctx.Role == RoleAdmin || ctx.Role == RoleOwner {
		var otherMemberCount, otherAdminCount int
		err = r.conn.QueryRow(
			`SELECT
			   COUNT(*) FILTER (WHERE user_id <> $2),
			   COUNT(*) FILTER (WHERE role IN ($3, $4) AND user_id <> $2)
			 FROM `+memberTable+` WHERE family_group_id = $1`,
			groupID, userID, RoleAdmin, RoleOwner,
		).Scan(&otherMemberCount, &otherAdminCount)
		if err != nil {
			return err
		}
		if otherMemberCount > 0 && otherAdminCount == 0 {
			return ErrLastAdmin
		}
	}

	tx, err := r.conn.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback() //nolint:errcheck

	_, err = tx.Exec(
		`DELETE FROM `+memberTable+` WHERE family_group_id = $1 AND user_id = $2`,
		groupID, userID,
	)
	if err != nil {
		return err
	}

	// Delete the group when no members remain.
	_, err = tx.Exec(
		`DELETE FROM `+groupTable+`
		 WHERE id = $1 AND NOT EXISTS (SELECT 1 FROM `+memberTable+` WHERE family_group_id = $1)`,
		groupID,
	)
	if err != nil {
		return err
	}

	return tx.Commit()
}

// SetMemberRole changes targetUserID's role to admin or member.
// actorID must be admin or owner; the owner's role is immutable; demoting the last
// privileged member (admin/owner) is blocked.
func (r *PostgresRepository) SetMemberRole(groupID, actorID, targetUserID uuid.UUID, role string) error {
	if err := r.requireAdmin(groupID, actorID); err != nil {
		return err
	}
	// Only admin/member are valid targets for SetMemberRole; owner is permanent.
	if role != RoleAdmin && role != RoleMember {
		return ErrForbidden
	}
	// Fetch the target's current role.
	var targetRole string
	err := r.conn.QueryRow(
		`SELECT role FROM `+memberTable+` WHERE family_group_id = $1 AND user_id = $2`,
		groupID, targetUserID,
	).Scan(&targetRole)
	if errors.Is(err, sql.ErrNoRows) {
		return ErrNotMember
	}
	if err != nil {
		return err
	}
	if targetRole == RoleOwner {
		return ErrForbidden
	}
	// When demoting to member, ensure at least one owner or admin remains.
	if role == RoleMember {
		var privilegedCount int
		err = r.conn.QueryRow(
			`SELECT count(*) FROM `+memberTable+`
			 WHERE family_group_id = $1 AND user_id <> $2 AND role IN ('owner', 'admin')`,
			groupID, targetUserID,
		).Scan(&privilegedCount)
		if err != nil {
			return err
		}
		if privilegedCount == 0 {
			return ErrLastAdmin
		}
	}
	_, err = r.conn.Exec(
		`UPDATE `+memberTable+` SET role = $1 WHERE family_group_id = $2 AND user_id = $3`,
		role, groupID, targetUserID,
	)
	return err
}

// SetShareDefaults changes what userID shares by default with the group.
func (r *PostgresRepository) SetShareDefaults(groupID, userID uuid.UUID, defaults ShareDefaults) error {
	result, err := r.conn.Exec(
		`UPDATE `+memberTable+` SET share_recipes = $1, share_planning = $2 WHERE family_group_id = $3 AND user_id = $4`,
		defaults.ShareRecipes, defaults.SharePlanning, groupID, userID,
	)
	if err != nil {
		return err
	}
	affected, err := result.RowsAffected()
	if err != nil {
		return err
	}
	if affected == 0 {
		return ErrNotMember
	}
	return nil
}

// --- Invitations --------------------------------------------------------------

// invitationSelect is the SELECT list for an invitation with resolved display fields.
const invitationSelect = `i.id, i.family_group_id, i.invited_by_id, i.invited_user_id,
	i.accepted_at, i.declined_at, i.expires_at, i.created_at,
	COALESCE(iu.email, '')                               AS invited_user_email,
	COALESCE(iu.first_name || ' ' || iu.last_name, '')  AS invited_user_name,
	COALESCE(fg.name, '')                                AS group_name`

const invitationJoin = ` FROM ` + invitationTable + ` i
	LEFT JOIN ` + usersTable + ` iu ON iu.id = i.invited_user_id
	LEFT JOIN ` + groupTable + ` fg ON fg.id = i.family_group_id`

// CreateInvitation creates an invitation for invitedUserID. Returns
// ErrInvitationAlreadyPending when a live pending invitation already exists for that
// user in that group (uq_family_invitations_pending).
//
// Accepted and declined invitations do not block a new one — the uniqueness index is
// partial — so a user who joined and later left can be re-invited. Expired pending rows
// cannot be excluded by the index predicate (NOW() is not immutable), so they are
// deleted here first: an expired invitation is dead and must not block a fresh one.
func (r *PostgresRepository) CreateInvitation(groupID, inviterID, invitedUserID uuid.UUID, expiresAt time.Time) (uuid.UUID, error) {
	id := uuid.New()

	tx, err := r.conn.Begin()
	if err != nil {
		return uuid.Nil, err
	}
	defer tx.Rollback() //nolint:errcheck

	if _, err := tx.Exec(
		`DELETE FROM `+invitationTable+`
		 WHERE family_group_id = $1 AND invited_user_id = $2
		   AND accepted_at IS NULL AND declined_at IS NULL AND expires_at <= $3`,
		groupID, invitedUserID, utils.GetNowTZ(),
	); err != nil {
		return uuid.Nil, err
	}

	if _, err := tx.Exec(
		`INSERT INTO `+invitationTable+`
		 (id, family_group_id, invited_by_id, invited_user_id, expires_at, created_at)
		 VALUES ($1, $2, $3, $4, $5, $6)`,
		id, groupID, inviterID, invitedUserID, expiresAt, utils.GetNowTZ(),
	); err != nil {
		if utils.UniqueViolation(err) != nil {
			return uuid.Nil, ErrInvitationAlreadyPending
		}
		return uuid.Nil, err
	}

	if err := tx.Commit(); err != nil {
		return uuid.Nil, err
	}
	return id, nil
}

// GetInvitation returns an invitation by id with resolved display fields.
func (r *PostgresRepository) GetInvitation(id uuid.UUID) (FamilyInvitation, bool, error) {
	rows, err := r.conn.Query(
		`SELECT `+invitationSelect+invitationJoin+` WHERE i.id = $1`,
		id,
	)
	if err != nil {
		return FamilyInvitation{}, false, err
	}
	defer rows.Close()
	return dbutils.ScanFirstStruct[FamilyInvitation](rows)
}

// ListPendingInvitations lists invitations that have not been accepted, declined, or expired.
func (r *PostgresRepository) ListPendingInvitations(groupID uuid.UUID) ([]FamilyInvitation, error) {
	rows, err := r.conn.Query(
		`SELECT `+invitationSelect+invitationJoin+`
		 WHERE i.family_group_id = $1
		   AND i.accepted_at IS NULL
		   AND i.declined_at IS NULL
		   AND i.expires_at > NOW()
		 ORDER BY i.created_at`,
		groupID,
	)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	return dbutils.ScanAllStruct[FamilyInvitation](rows)
}

// AcceptInvitation marks the invitation accepted and inserts a family_member row in a
// single transaction.
func (r *PostgresRepository) AcceptInvitation(invitationID, userID uuid.UUID) error {
	inv, found, err := r.GetInvitation(invitationID)
	if err != nil {
		return err
	}
	if !found {
		return ErrInvitationNotFound
	}
	if inv.InvitedUserID != userID {
		return ErrForbidden
	}
	if inv.AcceptedAt != nil || inv.DeclinedAt != nil {
		return ErrInvitationUsed
	}
	if inv.ExpiresAt.Before(utils.GetNowTZ()) {
		return ErrInvitationExpired
	}

	tx, err := r.conn.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback() //nolint:errcheck

	now := utils.GetNowTZ()
	_, err = tx.Exec(
		`UPDATE `+invitationTable+` SET accepted_at = $1 WHERE id = $2`,
		now, invitationID,
	)
	if err != nil {
		return err
	}

	_, err = tx.Exec(
		`INSERT INTO `+memberTable+`
		 (id, family_group_id, user_id, role, invited_by_id, joined_at, created_at)
		 VALUES ($1, $2, $3, $4, $5, $6, $6)`,
		uuid.New(), inv.FamilyGroupID, userID, RoleMember, inv.InvitedByID, now,
	)
	if err != nil {
		if utils.UniqueViolation(err) != nil {
			return ErrAlreadyInGroup
		}
		return err
	}

	return tx.Commit()
}

// DeclineInvitation marks the invitation declined.
func (r *PostgresRepository) DeclineInvitation(invitationID, userID uuid.UUID) error {
	inv, found, err := r.GetInvitation(invitationID)
	if err != nil {
		return err
	}
	if !found {
		return ErrInvitationNotFound
	}
	if inv.InvitedUserID != userID {
		return ErrForbidden
	}
	if inv.AcceptedAt != nil || inv.DeclinedAt != nil {
		return ErrInvitationUsed
	}

	_, err = r.conn.Exec(
		`UPDATE `+invitationTable+` SET declined_at = $1 WHERE id = $2`,
		utils.GetNowTZ(), invitationID,
	)
	return err
}

// CancelInvitation deletes a pending invitation (actorID must be admin of the group).
func (r *PostgresRepository) CancelInvitation(groupID, adminID, invitationID uuid.UUID) error {
	if err := r.requireAdmin(groupID, adminID); err != nil {
		return err
	}
	result, err := r.conn.Exec(
		`DELETE FROM `+invitationTable+` WHERE id = $1 AND family_group_id = $2`,
		invitationID, groupID,
	)
	if err != nil {
		return err
	}
	affected, err := result.RowsAffected()
	if err != nil {
		return err
	}
	if affected == 0 {
		return ErrInvitationNotFound
	}
	return nil
}

// --- Avatar -------------------------------------------------------------------

// SetAvatar stores the avatar storage key and MIME type on the group row.
func (r *PostgresRepository) SetAvatar(groupID uuid.UUID, key, mime string) error {
	_, err := r.conn.Exec(
		`UPDATE `+groupTable+` SET avatar_key = $1, avatar_mime = $2, updated_at = $3 WHERE id = $4`,
		key, mime, utils.GetNowTZ(), groupID,
	)
	return err
}

// ClearAvatar removes the avatar reference from the group row.
func (r *PostgresRepository) ClearAvatar(groupID uuid.UUID) error {
	_, err := r.conn.Exec(
		`UPDATE `+groupTable+` SET avatar_key = NULL, avatar_mime = NULL, updated_at = $1 WHERE id = $2`,
		utils.GetNowTZ(), groupID,
	)
	return err
}

// --- Access helpers -----------------------------------------------------------

// AreInSameGroup reports whether two users share a family group.
func (r *PostgresRepository) AreInSameGroup(userID1, userID2 uuid.UUID) (bool, error) {
	var exists bool
	err := r.conn.QueryRow(
		`SELECT EXISTS (
		   SELECT 1 FROM `+memberTable+` a
		   JOIN `+memberTable+` b ON b.family_group_id = a.family_group_id
		   WHERE a.user_id = $1 AND b.user_id = $2
		 )`,
		userID1, userID2,
	).Scan(&exists)
	return exists, err
}

// --- Internal helpers ---------------------------------------------------------

// requireAdmin returns ErrNotMember or ErrForbidden when actorID is not an admin or
// owner of the given group.
func (r *PostgresRepository) requireAdmin(groupID, actorID uuid.UUID) error {
	ctx, found, err := r.GetMemberContextIn(actorID, groupID)
	if err != nil {
		return err
	}
	if !found {
		return ErrNotMember
	}
	if ctx.Role != RoleAdmin && ctx.Role != RoleOwner {
		return ErrForbidden
	}
	return nil
}
