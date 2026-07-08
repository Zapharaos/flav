package handlers

import (
	"encoding/json"
	"errors"
	"net/http"
	"strings"
	"time"

	"github.com/Zapharaos/flav-backend/internal/auth/users"
	"github.com/Zapharaos/flav-backend/internal/family"
	"github.com/Zapharaos/flav-backend/internal/handlers/render"
	"github.com/Zapharaos/flav-backend/internal/notifications"
	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
	"go.uber.org/zap"
)

const familyInvitationTTL = 7 * 24 * time.Hour

// emitFamilyNotification is a best-effort helper â€” it logs failures but never
// fails the caller.
func emitFamilyNotification(actorID, recipientID uuid.UUID, ntype string, groupID, invitationID *uuid.UUID) {
	if notifications.R() == nil {
		return
	}
	actor := actorID
	if _, err := notifications.R().Create(notifications.Notification{
		UserID:             recipientID,
		Type:               ntype,
		ActorID:            &actor,
		FamilyGroupID:      groupID,
		FamilyInvitationID: invitationID,
	}); err != nil {
		zap.L().Warn("emit family notification", zap.String("type", ntype), zap.Error(err))
	}
}

// GetMyFamily godoc
//
//	@ID				GetMyFamily
//	@Summary		Get your family group
//	@Description	Returns the authenticated user's family group with members and pending invitations. 404 when the user does not belong to any group.
//	@Tags			Family
//	@Produce		json
//	@Security		Bearer
//	@Success		200	{object}	family.FamilyGroupDetail	"family group detail"
//	@Failure		401	{string}	string						"Unauthorized"
//	@Failure		404	{object}	render.ErrorResponse		"Not Found"
//	@Failure		500	{object}	render.ErrorResponse		"Internal Server Error"
//	@Router			/api/v1/user/family [get]
func GetMyFamily(w http.ResponseWriter, r *http.Request) {
	userID, ok := GetUserIDFromContext(r)
	if !ok {
		w.WriteHeader(http.StatusUnauthorized)
		return
	}

	detail, found, err := family.R().GetMyFamily(userID)
	if err != nil {
		render.Error(w, r, err, "GetMyFamily")
		return
	}
	if !found {
		render.NotFound(w, r, nil)
		return
	}

	render.JSON(w, r, detail)
}

// familyNameRequest is the body for CreateFamily and UpdateFamilyName.
type familyNameRequest struct {
	Name string `json:"name"`
}

// CreateFamily godoc
//
//	@ID				CreateFamily
//	@Summary		Create a family group
//	@Description	Creates a new family group with the authenticated user as admin. Returns 409 when the user already belongs to a group.
//	@Tags			Family
//	@Accept			json
//	@Produce		json
//	@Security		Bearer
//	@Param			body	body		familyNameRequest	true	"group name"
//	@Success		201	{object}	map[string]string	"created group id"
//	@Failure		400	{object}	render.ErrorResponse	"Bad Request"
//	@Failure		401	{string}	string					"Unauthorized"
//	@Failure		409	{object}	render.ErrorResponse	"Conflict â€” already in a group"
//	@Failure		500	{object}	render.ErrorResponse	"Internal Server Error"
//	@Router			/api/v1/user/family [post]
func CreateFamily(w http.ResponseWriter, r *http.Request) {
	userID, ok := GetUserIDFromContext(r)
	if !ok {
		w.WriteHeader(http.StatusUnauthorized)
		return
	}

	var body familyNameRequest
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		render.BadRequest(w, r, nil)
		return
	}
	name := strings.TrimSpace(body.Name)
	if name == "" {
		render.BadRequest(w, r, errors.New("name is required"))
		return
	}

	// Reject if already a member.
	if _, found, err := family.R().GetMemberContext(userID); err != nil {
		render.Error(w, r, err, "CreateFamily.GetMemberContext")
		return
	} else if found {
		render.Conflict(w, r, family.ErrAlreadyInGroup)
		return
	}

	groupID, err := family.R().CreateGroup(userID, name)
	if err != nil {
		if errors.Is(err, family.ErrAlreadyInGroup) {
			render.Conflict(w, r, err)
			return
		}
		render.Error(w, r, err, "CreateFamily")
		return
	}

	w.WriteHeader(http.StatusCreated)
	render.JSON(w, r, map[string]string{"id": groupID.String()})
}

// UpdateFamilyName godoc
//
//	@ID				UpdateFamilyName
//	@Summary		Rename your family group
//	@Description	Renames the family group. Requires admin role.
//	@Tags			Family
//	@Accept			json
//	@Security		Bearer
//	@Param			body	body	familyNameRequest	true	"new group name"
//	@Success		204	"No Content"
//	@Failure		400	{object}	render.ErrorResponse	"Bad Request"
//	@Failure		401	{string}	string					"Unauthorized"
//	@Failure		403	{object}	render.ErrorResponse	"Forbidden"
//	@Failure		404	{object}	render.ErrorResponse	"Not Found"
//	@Failure		500	{object}	render.ErrorResponse	"Internal Server Error"
//	@Router			/api/v1/user/family [put]
func UpdateFamilyName(w http.ResponseWriter, r *http.Request) {
	userID, ok := GetUserIDFromContext(r)
	if !ok {
		w.WriteHeader(http.StatusUnauthorized)
		return
	}

	ctx, found, err := family.R().GetMemberContext(userID)
	if err != nil {
		render.Error(w, r, err, "UpdateFamilyName.GetMemberContext")
		return
	}
	if !found {
		render.NotFound(w, r, nil)
		return
	}
	if ctx.Role != family.RoleAdmin && ctx.Role != family.RoleOwner {
		render.Forbidden(w, r, nil)
		return
	}

	var body familyNameRequest
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		render.BadRequest(w, r, nil)
		return
	}
	name := strings.TrimSpace(body.Name)
	if name == "" {
		render.BadRequest(w, r, errors.New("name is required"))
		return
	}

	if err := family.R().UpdateGroupName(ctx.GroupID, userID, name); err != nil {
		if errors.Is(err, family.ErrForbidden) {
			render.Forbidden(w, r, nil)
			return
		}
		if errors.Is(err, family.ErrGroupNotFound) {
			render.NotFound(w, r, nil)
			return
		}
		render.Error(w, r, err, "UpdateFamilyName")
		return
	}

	w.WriteHeader(http.StatusNoContent)
}

// DeleteFamily godoc
//
//	@ID				DeleteFamily
//	@Summary		Disband your family group
//	@Description	Deletes the family group entirely (CASCADE removes members and invitations). Requires admin role.
//	@Tags			Family
//	@Security		Bearer
//	@Success		204	"No Content"
//	@Failure		401	{string}	string				"Unauthorized"
//	@Failure		403	{object}	render.ErrorResponse	"Forbidden"
//	@Failure		404	{object}	render.ErrorResponse	"Not Found"
//	@Failure		500	{object}	render.ErrorResponse	"Internal Server Error"
//	@Router			/api/v1/user/family [delete]
func DeleteFamily(w http.ResponseWriter, r *http.Request) {
	userID, ok := GetUserIDFromContext(r)
	if !ok {
		w.WriteHeader(http.StatusUnauthorized)
		return
	}

	ctx, found, err := family.R().GetMemberContext(userID)
	if err != nil {
		render.Error(w, r, err, "DeleteFamily.GetMemberContext")
		return
	}
	if !found {
		render.NotFound(w, r, nil)
		return
	}
	if ctx.Role != family.RoleAdmin && ctx.Role != family.RoleOwner {
		render.Forbidden(w, r, nil)
		return
	}

	if err := family.R().DeleteGroup(ctx.GroupID, userID); err != nil {
		if errors.Is(err, family.ErrForbidden) {
			render.Forbidden(w, r, nil)
			return
		}
		if errors.Is(err, family.ErrGroupNotFound) {
			render.NotFound(w, r, nil)
			return
		}
		render.Error(w, r, err, "DeleteFamily")
		return
	}

	w.WriteHeader(http.StatusNoContent)
}

// LeaveFamily godoc
//
//	@ID				LeaveFamily
//	@Summary		Leave your family group
//	@Description	Removes the authenticated user from their family group. Returns 400 when the user is the last admin and other members remain â€” promote someone else first. Deletes the group if the user was the last member.
//	@Tags			Family
//	@Security		Bearer
//	@Success		204	"No Content"
//	@Failure		400	{object}	render.ErrorResponse	"Bad Request â€” last admin"
//	@Failure		401	{string}	string					"Unauthorized"
//	@Failure		404	{object}	render.ErrorResponse	"Not Found"
//	@Failure		500	{object}	render.ErrorResponse	"Internal Server Error"
//	@Router			/api/v1/user/family/leave [post]
func LeaveFamily(w http.ResponseWriter, r *http.Request) {
	userID, ok := GetUserIDFromContext(r)
	if !ok {
		w.WriteHeader(http.StatusUnauthorized)
		return
	}

	ctx, found, err := family.R().GetMemberContext(userID)
	if err != nil {
		render.Error(w, r, err, "LeaveFamily.GetMemberContext")
		return
	}
	if !found {
		render.NotFound(w, r, nil)
		return
	}

	if err := family.R().LeaveGroup(ctx.GroupID, userID); err != nil {
		if errors.Is(err, family.ErrLastAdmin) {
			render.BadRequest(w, r, err)
			return
		}
		if errors.Is(err, family.ErrNotMember) {
			render.NotFound(w, r, nil)
			return
		}
		render.Error(w, r, err, "LeaveFamily")
		return
	}

	w.WriteHeader(http.StatusNoContent)
}

// ListFamilyMembers godoc
//
//	@ID				ListFamilyMembers
//	@Summary		List family members
//	@Description	Returns all members of the authenticated user's family group.
//	@Tags			Family
//	@Produce		json
//	@Security		Bearer
//	@Success		200	{array}		family.FamilyMember		"members"
//	@Failure		401	{string}	string					"Unauthorized"
//	@Failure		404	{object}	render.ErrorResponse	"Not Found â€” not in a group"
//	@Failure		500	{object}	render.ErrorResponse	"Internal Server Error"
//	@Router			/api/v1/user/family/members [get]
func ListFamilyMembers(w http.ResponseWriter, r *http.Request) {
	userID, ok := GetUserIDFromContext(r)
	if !ok {
		w.WriteHeader(http.StatusUnauthorized)
		return
	}

	ctx, found, err := family.R().GetMemberContext(userID)
	if err != nil {
		render.Error(w, r, err, "ListFamilyMembers.GetMemberContext")
		return
	}
	if !found {
		render.NotFound(w, r, nil)
		return
	}

	members, err := family.R().ListMembers(ctx.GroupID)
	if err != nil {
		render.Error(w, r, err, "ListFamilyMembers")
		return
	}

	render.JSON(w, r, members)
}

// RemoveFamilyMember godoc
//
//	@ID				RemoveFamilyMember
//	@Summary		Remove a member from the family group
//	@Description	Removes a member by user ID. Requires admin role. Use /leave to remove yourself.
//	@Tags			Family
//	@Security		Bearer
//	@Param			userId	path	string	true	"target user ID"
//	@Success		204	"No Content"
//	@Failure		400	{object}	render.ErrorResponse	"Bad Request"
//	@Failure		401	{string}	string					"Unauthorized"
//	@Failure		403	{object}	render.ErrorResponse	"Forbidden"
//	@Failure		404	{object}	render.ErrorResponse	"Not Found"
//	@Failure		500	{object}	render.ErrorResponse	"Internal Server Error"
//	@Router			/api/v1/user/family/members/{userId} [delete]
func RemoveFamilyMember(w http.ResponseWriter, r *http.Request) {
	userID, ok := GetUserIDFromContext(r)
	if !ok {
		w.WriteHeader(http.StatusUnauthorized)
		return
	}

	targetID, err := uuid.Parse(chi.URLParam(r, "userId"))
	if err != nil {
		render.BadRequest(w, r, errors.New("invalid userId"))
		return
	}

	ctx, found, err := family.R().GetMemberContext(userID)
	if err != nil {
		render.Error(w, r, err, "RemoveFamilyMember.GetMemberContext")
		return
	}
	if !found {
		render.NotFound(w, r, nil)
		return
	}
	if ctx.Role != family.RoleAdmin && ctx.Role != family.RoleOwner {
		render.Forbidden(w, r, nil)
		return
	}

	if err := family.R().RemoveMember(ctx.GroupID, userID, targetID); err != nil {
		switch {
		case errors.Is(err, family.ErrForbidden):
			render.Forbidden(w, r, nil)
		case errors.Is(err, family.ErrNotMember):
			render.NotFound(w, r, nil)
		case errors.Is(err, family.ErrCannotRemoveSelf):
			render.BadRequest(w, r, err)
		default:
			render.Error(w, r, err, "RemoveFamilyMember")
		}
		return
	}

	// Notify the removed member best-effort.
	gid := ctx.GroupID
	emitFamilyNotification(userID, targetID, notifications.TypeFamilyMemberRemoved, &gid, nil)

	w.WriteHeader(http.StatusNoContent)
}

// familyRoleRequest is the body for PromoteFamilyMember.
type familyRoleRequest struct {
	Role string `json:"role"`
}

// PromoteFamilyMember godoc
//
//	@ID				PromoteFamilyMember
//	@Summary		Change a member's role
//	@Description	Sets a member's role to admin or member. Requires admin role.
//	@Tags			Family
//	@Accept			json
//	@Security		Bearer
//	@Param			userId	path	string				true	"target user ID"
//	@Param			body	body	familyRoleRequest	true	"new role (admin|member)"
//	@Success		204	"No Content"
//	@Failure		400	{object}	render.ErrorResponse	"Bad Request"
//	@Failure		401	{string}	string					"Unauthorized"
//	@Failure		403	{object}	render.ErrorResponse	"Forbidden"
//	@Failure		404	{object}	render.ErrorResponse	"Not Found"
//	@Failure		500	{object}	render.ErrorResponse	"Internal Server Error"
//	@Router			/api/v1/user/family/members/{userId}/role [put]
func PromoteFamilyMember(w http.ResponseWriter, r *http.Request) {
	userID, ok := GetUserIDFromContext(r)
	if !ok {
		w.WriteHeader(http.StatusUnauthorized)
		return
	}

	targetID, err := uuid.Parse(chi.URLParam(r, "userId"))
	if err != nil {
		render.BadRequest(w, r, errors.New("invalid userId"))
		return
	}

	ctx, found, err := family.R().GetMemberContext(userID)
	if err != nil {
		render.Error(w, r, err, "PromoteFamilyMember.GetMemberContext")
		return
	}
	if !found {
		render.NotFound(w, r, nil)
		return
	}
	if ctx.Role != family.RoleAdmin && ctx.Role != family.RoleOwner {
		render.Forbidden(w, r, nil)
		return
	}

	var body familyRoleRequest
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		render.BadRequest(w, r, nil)
		return
	}
	if body.Role != family.RoleAdmin && body.Role != family.RoleMember {
		render.BadRequest(w, r, errors.New("role must be admin or member"))
		return
	}

	if err := family.R().SetMemberRole(ctx.GroupID, userID, targetID, body.Role); err != nil {
		switch {
		case errors.Is(err, family.ErrForbidden):
			render.Forbidden(w, r, nil)
		case errors.Is(err, family.ErrNotMember):
			render.NotFound(w, r, nil)
		case errors.Is(err, family.ErrLastAdmin):
			render.BadRequest(w, r, err)
		default:
			render.Error(w, r, err, "PromoteFamilyMember")
		}
		return
	}

	w.WriteHeader(http.StatusNoContent)
}

// ListFamilyInvitations godoc
//
//	@ID				ListFamilyInvitations
//	@Summary		List pending invitations
//	@Description	Returns all pending (not accepted, declined, or expired) invitations for the family group. Requires admin role.
//	@Tags			Family
//	@Produce		json
//	@Security		Bearer
//	@Success		200	{array}		family.FamilyInvitation	"pending invitations"
//	@Failure		401	{string}	string					"Unauthorized"
//	@Failure		403	{object}	render.ErrorResponse	"Forbidden"
//	@Failure		404	{object}	render.ErrorResponse	"Not Found"
//	@Failure		500	{object}	render.ErrorResponse	"Internal Server Error"
//	@Router			/api/v1/user/family/invitations [get]
func ListFamilyInvitations(w http.ResponseWriter, r *http.Request) {
	userID, ok := GetUserIDFromContext(r)
	if !ok {
		w.WriteHeader(http.StatusUnauthorized)
		return
	}

	ctx, found, err := family.R().GetMemberContext(userID)
	if err != nil {
		render.Error(w, r, err, "ListFamilyInvitations.GetMemberContext")
		return
	}
	if !found {
		render.NotFound(w, r, nil)
		return
	}
	if ctx.Role != family.RoleAdmin && ctx.Role != family.RoleOwner {
		render.Forbidden(w, r, nil)
		return
	}

	invitations, err := family.R().ListPendingInvitations(ctx.GroupID)
	if err != nil {
		render.Error(w, r, err, "ListFamilyInvitations")
		return
	}

	render.JSON(w, r, invitations)
}

// familyInviteRequest is the body for InviteToFamily.
type familyInviteRequest struct {
	Email string `json:"email"`
}

// InviteToFamily godoc
//
//	@ID				InviteToFamily
//	@Summary		Invite a user to the family group
//	@Description	Looks up the target user by email, creates an invitation (valid 7 days), and sends a notification. Requires admin role. Returns 404 when the email is not registered, 409 when a pending invitation already exists or the user is already in a group.
//	@Tags			Family
//	@Accept			json
//	@Produce		json
//	@Security		Bearer
//	@Param			body	body		familyInviteRequest		true	"target email"
//	@Success		201	{object}	map[string]string			"created invitation id"
//	@Failure		400	{object}	render.ErrorResponse		"Bad Request"
//	@Failure		401	{string}	string						"Unauthorized"
//	@Failure		403	{object}	render.ErrorResponse		"Forbidden"
//	@Failure		404	{object}	render.ErrorResponse		"Not Found â€” email not registered"
//	@Failure		409	{object}	render.ErrorResponse		"Conflict"
//	@Failure		500	{object}	render.ErrorResponse		"Internal Server Error"
//	@Router			/api/v1/user/family/invitations [post]
func InviteToFamily(w http.ResponseWriter, r *http.Request) {
	userID, ok := GetUserIDFromContext(r)
	if !ok {
		w.WriteHeader(http.StatusUnauthorized)
		return
	}

	ctx, found, err := family.R().GetMemberContext(userID)
	if err != nil {
		render.Error(w, r, err, "InviteToFamily.GetMemberContext")
		return
	}
	if !found {
		render.NotFound(w, r, nil)
		return
	}
	if ctx.Role != family.RoleAdmin && ctx.Role != family.RoleOwner {
		render.Forbidden(w, r, nil)
		return
	}

	var body familyInviteRequest
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		render.BadRequest(w, r, nil)
		return
	}
	email := strings.TrimSpace(body.Email)
	if email == "" {
		render.BadRequest(w, r, errors.New("email is required"))
		return
	}

	target, found, err := users.R().GetByEmail(email)
	if err != nil {
		render.Error(w, r, err, "InviteToFamily.GetByEmail")
		return
	}
	if !found {
		render.NotFound(w, r, nil)
		return
	}
	if target.ID == userID {
		render.BadRequest(w, r, errors.New("cannot invite yourself"))
		return
	}

	// Reject if target is already in any group.
	if _, alreadyIn, err := family.R().GetMemberContext(target.ID); err != nil {
		render.Error(w, r, err, "InviteToFamily.TargetGetMemberContext")
		return
	} else if alreadyIn {
		render.Conflict(w, r, family.ErrAlreadyInGroup)
		return
	}

	expiresAt := time.Now().UTC().Add(familyInvitationTTL)
	invitationID, err := family.R().CreateInvitation(ctx.GroupID, userID, target.ID, expiresAt)
	if err != nil {
		if errors.Is(err, family.ErrInvitationAlreadyPending) {
			render.Conflict(w, r, err)
			return
		}
		render.Error(w, r, err, "InviteToFamily")
		return
	}

	gid := ctx.GroupID
	emitFamilyNotification(userID, target.ID, notifications.TypeFamilyInvited, &gid, &invitationID)

	w.WriteHeader(http.StatusCreated)
	render.JSON(w, r, map[string]string{"id": invitationID.String()})
}

// CancelInvitation godoc
//
//	@ID				CancelInvitation
//	@Summary		Cancel a pending invitation
//	@Description	Deletes an invitation before it is accepted or declined. Requires admin role.
//	@Tags			Family
//	@Security		Bearer
//	@Param			id	path	string	true	"invitation ID"
//	@Success		204	"No Content"
//	@Failure		400	{object}	render.ErrorResponse	"Bad Request"
//	@Failure		401	{string}	string					"Unauthorized"
//	@Failure		403	{object}	render.ErrorResponse	"Forbidden"
//	@Failure		404	{object}	render.ErrorResponse	"Not Found"
//	@Failure		500	{object}	render.ErrorResponse	"Internal Server Error"
//	@Router			/api/v1/user/family/invitations/{id} [delete]
func CancelInvitation(w http.ResponseWriter, r *http.Request) {
	userID, ok := GetUserIDFromContext(r)
	if !ok {
		w.WriteHeader(http.StatusUnauthorized)
		return
	}

	invitationID, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		render.BadRequest(w, r, errors.New("invalid id"))
		return
	}

	ctx, found, err := family.R().GetMemberContext(userID)
	if err != nil {
		render.Error(w, r, err, "CancelInvitation.GetMemberContext")
		return
	}
	if !found {
		render.NotFound(w, r, nil)
		return
	}
	if ctx.Role != family.RoleAdmin && ctx.Role != family.RoleOwner {
		render.Forbidden(w, r, nil)
		return
	}

	if err := family.R().CancelInvitation(ctx.GroupID, userID, invitationID); err != nil {
		switch {
		case errors.Is(err, family.ErrForbidden):
			render.Forbidden(w, r, nil)
		case errors.Is(err, family.ErrInvitationNotFound):
			render.NotFound(w, r, nil)
		default:
			render.Error(w, r, err, "CancelInvitation")
		}
		return
	}

	w.WriteHeader(http.StatusNoContent)
}

// AcceptInvitation godoc
//
//	@ID				AcceptInvitation
//	@Summary		Accept a family invitation
//	@Description	Marks the invitation accepted and joins the family group. The caller must be the invited user. Returns 410 when the invitation has expired, 409 when the user is already in a group.
//	@Tags			Family
//	@Security		Bearer
//	@Param			id	path	string	true	"invitation ID"
//	@Success		204	"No Content"
//	@Failure		400	{object}	render.ErrorResponse	"Bad Request"
//	@Failure		401	{string}	string					"Unauthorized"
//	@Failure		403	{object}	render.ErrorResponse	"Forbidden"
//	@Failure		404	{object}	render.ErrorResponse	"Not Found"
//	@Failure		409	{object}	render.ErrorResponse	"Conflict â€” already in a group"
//	@Failure		410	{object}	render.ErrorResponse	"Gone â€” invitation expired"
//	@Failure		500	{object}	render.ErrorResponse	"Internal Server Error"
//	@Router			/api/v1/user/family/invitations/{id}/accept [post]
func AcceptInvitation(w http.ResponseWriter, r *http.Request) {
	userID, ok := GetUserIDFromContext(r)
	if !ok {
		w.WriteHeader(http.StatusUnauthorized)
		return
	}

	invitationID, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		render.BadRequest(w, r, errors.New("invalid id"))
		return
	}

	// Verify the caller is the invitation recipient.
	inv, found, err := family.R().GetInvitation(invitationID)
	if err != nil {
		render.Error(w, r, err, "AcceptInvitation.GetInvitation")
		return
	}
	if !found {
		render.NotFound(w, r, nil)
		return
	}
	if inv.InvitedUserID != userID {
		render.Forbidden(w, r, nil)
		return
	}

	if err := family.R().AcceptInvitation(invitationID, userID); err != nil {
		switch {
		case errors.Is(err, family.ErrInvitationExpired):
			render.Gone(w, r, err)
		case errors.Is(err, family.ErrInvitationUsed):
			render.BadRequest(w, r, err)
		case errors.Is(err, family.ErrAlreadyInGroup):
			render.Conflict(w, r, err)
		default:
			render.Error(w, r, err, "AcceptInvitation")
		}
		return
	}

	// Notify existing members best-effort.
	members, err := family.R().ListMembers(inv.FamilyGroupID)
	if err == nil {
		gid := inv.FamilyGroupID
		for _, m := range members {
			if m.UserID == userID {
				continue
			}
			emitFamilyNotification(userID, m.UserID, notifications.TypeFamilyMemberJoined, &gid, nil)
		}
	}

	w.WriteHeader(http.StatusNoContent)
}

// DeclineInvitation godoc
//
//	@ID				DeclineInvitation
//	@Summary		Decline a family invitation
//	@Description	Marks the invitation declined. The caller must be the invited user.
//	@Tags			Family
//	@Security		Bearer
//	@Param			id	path	string	true	"invitation ID"
//	@Success		204	"No Content"
//	@Failure		400	{object}	render.ErrorResponse	"Bad Request"
//	@Failure		401	{string}	string					"Unauthorized"
//	@Failure		403	{object}	render.ErrorResponse	"Forbidden"
//	@Failure		404	{object}	render.ErrorResponse	"Not Found"
//	@Failure		500	{object}	render.ErrorResponse	"Internal Server Error"
//	@Router			/api/v1/user/family/invitations/{id}/decline [post]
func DeclineInvitation(w http.ResponseWriter, r *http.Request) {
	userID, ok := GetUserIDFromContext(r)
	if !ok {
		w.WriteHeader(http.StatusUnauthorized)
		return
	}

	invitationID, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		render.BadRequest(w, r, errors.New("invalid id"))
		return
	}

	// Verify the caller is the invitation recipient.
	inv, found, err := family.R().GetInvitation(invitationID)
	if err != nil {
		render.Error(w, r, err, "DeclineInvitation.GetInvitation")
		return
	}
	if !found {
		render.NotFound(w, r, nil)
		return
	}
	if inv.InvitedUserID != userID {
		render.Forbidden(w, r, nil)
		return
	}

	if err := family.R().DeclineInvitation(invitationID, userID); err != nil {
		switch {
		case errors.Is(err, family.ErrInvitationNotFound):
			render.NotFound(w, r, nil)
		case errors.Is(err, family.ErrInvitationUsed):
			render.BadRequest(w, r, err)
		default:
			render.Error(w, r, err, "DeclineInvitation")
		}
		return
	}

	w.WriteHeader(http.StatusNoContent)
}
