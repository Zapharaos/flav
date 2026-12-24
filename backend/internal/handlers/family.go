package handlers

import (
	"encoding/json"
	"errors"
	"net/http"
	"strings"
	"time"

	"github.com/Zapharaos/flav/backend/internal/auth/users"
	"github.com/Zapharaos/flav/backend/internal/family"
	"github.com/Zapharaos/flav/backend/internal/handlers/render"
	"github.com/Zapharaos/flav/backend/internal/notifications"
	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
	"go.uber.org/zap"
)

const familyInvitationTTL = 7 * 24 * time.Hour

// emitFamilyNotification is a best-effort helper — it logs failures but never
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

// parseGroupID reads the {groupId} path param and reports whether the caller is a
// member of it. It writes the appropriate error response and returns ok=false on
// failure (400 invalid id, 404 not a member).
func parseGroupID(w http.ResponseWriter, r *http.Request, userID uuid.UUID) (uuid.UUID, family.MemberContext, bool) {
	groupID, err := uuid.Parse(chi.URLParam(r, "groupId"))
	if err != nil {
		render.BadRequest(w, r, errors.New("invalid groupId"))
		return uuid.Nil, family.MemberContext{}, false
	}
	ctx, member, err := family.R().GetMemberContextIn(userID, groupID)
	if err != nil {
		render.Error(w, r, err, "parseGroupID")
		return uuid.Nil, family.MemberContext{}, false
	}
	if !member {
		render.NotFound(w, r, nil)
		return uuid.Nil, family.MemberContext{}, false
	}
	return groupID, ctx, true
}

// ListMyFamilies godoc
//
//	@ID				ListMyFamilies
//	@Summary		List your family groups
//	@Description	Returns every family group the authenticated user belongs to, each with members and pending invitations.
//	@Tags			Family
//	@Produce		json
//	@Security		Bearer
//	@Success		200	{array}		family.FamilyGroupDetail	"family group details"
//	@Failure		401	{string}	string						"Unauthorized"
//	@Failure		500	{object}	render.ErrorResponse		"Internal Server Error"
//	@Router			/api/v1/user/families [get]
func ListMyFamilies(w http.ResponseWriter, r *http.Request) {
	userID, ok := GetUserIDFromContext(r)
	if !ok {
		w.WriteHeader(http.StatusUnauthorized)
		return
	}

	details, err := family.R().ListMyFamilies(userID)
	if err != nil {
		render.Error(w, r, err, "ListMyFamilies")
		return
	}

	render.JSON(w, r, details)
}

// GetFamily godoc
//
//	@ID				GetFamily
//	@Summary		Get one of your family groups
//	@Description	Returns a family group with members and pending invitations. 404 when the user does not belong to that group.
//	@Tags			Family
//	@Produce		json
//	@Security		Bearer
//	@Param			groupId	path	string	true	"family group ID"
//	@Success		200	{object}	family.FamilyGroupDetail	"family group detail"
//	@Failure		401	{string}	string						"Unauthorized"
//	@Failure		404	{object}	render.ErrorResponse		"Not Found"
//	@Failure		500	{object}	render.ErrorResponse		"Internal Server Error"
//	@Router			/api/v1/user/families/{groupId} [get]
func GetFamily(w http.ResponseWriter, r *http.Request) {
	userID, ok := GetUserIDFromContext(r)
	if !ok {
		w.WriteHeader(http.StatusUnauthorized)
		return
	}

	groupID, err := uuid.Parse(chi.URLParam(r, "groupId"))
	if err != nil {
		render.BadRequest(w, r, errors.New("invalid groupId"))
		return
	}

	detail, found, err := family.R().GetFamily(userID, groupID)
	if err != nil {
		render.Error(w, r, err, "GetFamily")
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
//	@Description	Creates a new family group with the authenticated user as owner. A user may belong to several groups.
//	@Tags			Family
//	@Accept			json
//	@Produce		json
//	@Security		Bearer
//	@Param			body	body		familyNameRequest	true	"group name"
//	@Success		201	{object}	map[string]string	"created group id"
//	@Failure		400	{object}	render.ErrorResponse	"Bad Request"
//	@Failure		401	{string}	string					"Unauthorized"
//	@Failure		500	{object}	render.ErrorResponse	"Internal Server Error"
//	@Router			/api/v1/user/families [post]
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

	groupID, err := family.R().CreateGroup(userID, name)
	if err != nil {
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
//	@Param			groupId	path	string				true	"family group ID"
//	@Param			body	body	familyNameRequest	true	"new group name"
//	@Success		204	"No Content"
//	@Failure		400	{object}	render.ErrorResponse	"Bad Request"
//	@Failure		401	{string}	string					"Unauthorized"
//	@Failure		403	{object}	render.ErrorResponse	"Forbidden"
//	@Failure		404	{object}	render.ErrorResponse	"Not Found"
//	@Failure		500	{object}	render.ErrorResponse	"Internal Server Error"
//	@Router			/api/v1/user/families/{groupId} [put]
func UpdateFamilyName(w http.ResponseWriter, r *http.Request) {
	userID, ok := GetUserIDFromContext(r)
	if !ok {
		w.WriteHeader(http.StatusUnauthorized)
		return
	}

	groupID, ctx, ok := parseGroupID(w, r, userID)
	if !ok {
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

	if err := family.R().UpdateGroupName(groupID, userID, name); err != nil {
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
//	@Param			groupId	path	string	true	"family group ID"
//	@Success		204	"No Content"
//	@Failure		401	{string}	string				"Unauthorized"
//	@Failure		403	{object}	render.ErrorResponse	"Forbidden"
//	@Failure		404	{object}	render.ErrorResponse	"Not Found"
//	@Failure		500	{object}	render.ErrorResponse	"Internal Server Error"
//	@Router			/api/v1/user/families/{groupId} [delete]
func DeleteFamily(w http.ResponseWriter, r *http.Request) {
	userID, ok := GetUserIDFromContext(r)
	if !ok {
		w.WriteHeader(http.StatusUnauthorized)
		return
	}

	groupID, ctx, ok := parseGroupID(w, r, userID)
	if !ok {
		return
	}
	if ctx.Role != family.RoleAdmin && ctx.Role != family.RoleOwner {
		render.Forbidden(w, r, nil)
		return
	}

	if err := family.R().DeleteGroup(groupID, userID); err != nil {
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
//	@Description	Removes the authenticated user from their family group. Returns 400 when the user is the last admin and other members remain — promote someone else first. Deletes the group if the user was the last member.
//	@Tags			Family
//	@Security		Bearer
//	@Param			groupId	path	string	true	"family group ID"
//	@Success		204	"No Content"
//	@Failure		400	{object}	render.ErrorResponse	"Bad Request — last admin"
//	@Failure		401	{string}	string					"Unauthorized"
//	@Failure		404	{object}	render.ErrorResponse	"Not Found"
//	@Failure		500	{object}	render.ErrorResponse	"Internal Server Error"
//	@Router			/api/v1/user/families/{groupId}/leave [post]
func LeaveFamily(w http.ResponseWriter, r *http.Request) {
	userID, ok := GetUserIDFromContext(r)
	if !ok {
		w.WriteHeader(http.StatusUnauthorized)
		return
	}

	groupID, _, ok := parseGroupID(w, r, userID)
	if !ok {
		return
	}

	if err := family.R().LeaveGroup(groupID, userID); err != nil {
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
//	@Param			groupId	path	string	true	"family group ID"
//	@Success		200	{array}		family.FamilyMember		"members"
//	@Failure		401	{string}	string					"Unauthorized"
//	@Failure		404	{object}	render.ErrorResponse	"Not Found — not in a group"
//	@Failure		500	{object}	render.ErrorResponse	"Internal Server Error"
//	@Router			/api/v1/user/families/{groupId}/members [get]
func ListFamilyMembers(w http.ResponseWriter, r *http.Request) {
	userID, ok := GetUserIDFromContext(r)
	if !ok {
		w.WriteHeader(http.StatusUnauthorized)
		return
	}

	groupID, _, ok := parseGroupID(w, r, userID)
	if !ok {
		return
	}

	members, err := family.R().ListMembers(groupID)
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
//	@Param			groupId	path	string	true	"family group ID"
//	@Param			userId	path	string	true	"target user ID"
//	@Success		204	"No Content"
//	@Failure		400	{object}	render.ErrorResponse	"Bad Request"
//	@Failure		401	{string}	string					"Unauthorized"
//	@Failure		403	{object}	render.ErrorResponse	"Forbidden"
//	@Failure		404	{object}	render.ErrorResponse	"Not Found"
//	@Failure		500	{object}	render.ErrorResponse	"Internal Server Error"
//	@Router			/api/v1/user/families/{groupId}/members/{userId} [delete]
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

	groupID, ctx, ok := parseGroupID(w, r, userID)
	if !ok {
		return
	}
	if ctx.Role != family.RoleAdmin && ctx.Role != family.RoleOwner {
		render.Forbidden(w, r, nil)
		return
	}

	if err := family.R().RemoveMember(groupID, userID, targetID); err != nil {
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
	gid := groupID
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
//	@Param			groupId	path	string				true	"family group ID"
//	@Param			userId	path	string				true	"target user ID"
//	@Param			body	body	familyRoleRequest	true	"new role (admin|member)"
//	@Success		204	"No Content"
//	@Failure		400	{object}	render.ErrorResponse	"Bad Request"
//	@Failure		401	{string}	string					"Unauthorized"
//	@Failure		403	{object}	render.ErrorResponse	"Forbidden"
//	@Failure		404	{object}	render.ErrorResponse	"Not Found"
//	@Failure		500	{object}	render.ErrorResponse	"Internal Server Error"
//	@Router			/api/v1/user/families/{groupId}/members/{userId}/role [put]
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

	groupID, ctx, ok := parseGroupID(w, r, userID)
	if !ok {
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

	if err := family.R().SetMemberRole(groupID, userID, targetID, body.Role); err != nil {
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

// UpdateFamilyShareDefaults godoc
//
//	@ID				UpdateFamilyShareDefaults
//	@Summary		Choose what you share by default with a family
//	@Description	Sets whether the caller's new recipes and collections, and their new meal plans, shopping lists and wishes, are shared with the family when created without familyIds. Personal: the other members keep their own choice. What already exists is not changed.
//	@Tags			Family
//	@Accept			json
//	@Security		Bearer
//	@Param			groupId	path	string					true	"family group ID"
//	@Param			body	body	family.ShareDefaults	true	"both choices"
//	@Success		204	"No Content"
//	@Failure		400	{object}	render.ErrorResponse	"Bad Request"
//	@Failure		401	{string}	string					"Unauthorized"
//	@Failure		404	{object}	render.ErrorResponse	"Not Found"
//	@Failure		500	{object}	render.ErrorResponse	"Internal Server Error"
//	@Router			/api/v1/user/families/{groupId}/share-defaults [put]
func UpdateFamilyShareDefaults(w http.ResponseWriter, r *http.Request) {
	userID, ok := GetUserIDFromContext(r)
	if !ok {
		w.WriteHeader(http.StatusUnauthorized)
		return
	}
	groupID, _, ok := parseGroupID(w, r, userID)
	if !ok {
		return
	}

	var body family.ShareDefaults
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		render.BadRequest(w, r, nil)
		return
	}
	if err := family.R().SetShareDefaults(groupID, userID, body); err != nil {
		render.Error(w, r, err, "UpdateFamilyShareDefaults")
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
//	@Param			groupId	path	string	true	"family group ID"
//	@Success		200	{array}		family.FamilyInvitation	"pending invitations"
//	@Failure		401	{string}	string					"Unauthorized"
//	@Failure		403	{object}	render.ErrorResponse	"Forbidden"
//	@Failure		404	{object}	render.ErrorResponse	"Not Found"
//	@Failure		500	{object}	render.ErrorResponse	"Internal Server Error"
//	@Router			/api/v1/user/families/{groupId}/invitations [get]
func ListFamilyInvitations(w http.ResponseWriter, r *http.Request) {
	userID, ok := GetUserIDFromContext(r)
	if !ok {
		w.WriteHeader(http.StatusUnauthorized)
		return
	}

	groupID, ctx, ok := parseGroupID(w, r, userID)
	if !ok {
		return
	}
	if ctx.Role != family.RoleAdmin && ctx.Role != family.RoleOwner {
		render.Forbidden(w, r, nil)
		return
	}

	invitations, err := family.R().ListPendingInvitations(groupID)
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
//	@Description	Looks up the target user by email, creates an invitation (valid 7 days), and sends a notification. Requires admin role. Returns 404 when the email is not registered, 409 when a pending invitation already exists or the user is already in this group.
//	@Tags			Family
//	@Accept			json
//	@Produce		json
//	@Security		Bearer
//	@Param			groupId	path	string					true	"family group ID"
//	@Param			body	body		familyInviteRequest		true	"target email"
//	@Success		201	{object}	map[string]string			"created invitation id"
//	@Failure		400	{object}	render.ErrorResponse		"Bad Request"
//	@Failure		401	{string}	string						"Unauthorized"
//	@Failure		403	{object}	render.ErrorResponse		"Forbidden"
//	@Failure		404	{object}	render.ErrorResponse		"Not Found — email not registered"
//	@Failure		409	{object}	render.ErrorResponse		"Conflict"
//	@Failure		500	{object}	render.ErrorResponse		"Internal Server Error"
//	@Router			/api/v1/user/families/{groupId}/invitations [post]
func InviteToFamily(w http.ResponseWriter, r *http.Request) {
	userID, ok := GetUserIDFromContext(r)
	if !ok {
		w.WriteHeader(http.StatusUnauthorized)
		return
	}

	groupID, ctx, ok := parseGroupID(w, r, userID)
	if !ok {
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

	// Reject if target is already a member of this group.
	if _, alreadyIn, err := family.R().GetMemberContextIn(target.ID, groupID); err != nil {
		render.Error(w, r, err, "InviteToFamily.TargetGetMemberContext")
		return
	} else if alreadyIn {
		render.Conflict(w, r, family.ErrAlreadyInGroup)
		return
	}

	expiresAt := time.Now().UTC().Add(familyInvitationTTL)
	invitationID, err := family.R().CreateInvitation(groupID, userID, target.ID, expiresAt)
	if err != nil {
		if errors.Is(err, family.ErrInvitationAlreadyPending) {
			render.Conflict(w, r, err)
			return
		}
		render.Error(w, r, err, "InviteToFamily")
		return
	}

	gid := groupID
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
//	@Param			groupId	path	string	true	"family group ID"
//	@Param			id	path	string	true	"invitation ID"
//	@Success		204	"No Content"
//	@Failure		400	{object}	render.ErrorResponse	"Bad Request"
//	@Failure		401	{string}	string					"Unauthorized"
//	@Failure		403	{object}	render.ErrorResponse	"Forbidden"
//	@Failure		404	{object}	render.ErrorResponse	"Not Found"
//	@Failure		500	{object}	render.ErrorResponse	"Internal Server Error"
//	@Router			/api/v1/user/families/{groupId}/invitations/{id} [delete]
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

	groupID, ctx, ok := parseGroupID(w, r, userID)
	if !ok {
		return
	}
	if ctx.Role != family.RoleAdmin && ctx.Role != family.RoleOwner {
		render.Forbidden(w, r, nil)
		return
	}

	if err := family.R().CancelInvitation(groupID, userID, invitationID); err != nil {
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
//	@Failure		409	{object}	render.ErrorResponse	"Conflict — already in a group"
//	@Failure		410	{object}	render.ErrorResponse	"Gone — invitation expired"
//	@Failure		500	{object}	render.ErrorResponse	"Internal Server Error"
//	@Router			/api/v1/user/invitations/{id}/accept [post]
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
//	@Router			/api/v1/user/invitations/{id}/decline [post]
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
