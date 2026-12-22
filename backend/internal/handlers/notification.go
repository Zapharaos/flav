package handlers

import (
	"errors"
	"net/http"
	"strconv"

	"github.com/Zapharaos/flav-backend/internal/handlers/render"
	"github.com/Zapharaos/flav-backend/internal/notifications"
	"github.com/google/uuid"
	"go.uber.org/zap"
)

// shareRefs carries the optional resource references a share notification can point
// to. Exactly one is set for a given share type.
type shareRefs struct {
	RecipeID       *uuid.UUID
	CollectionID   *uuid.UUID
	MealPlanID     *uuid.UUID
	ShoppingListID *uuid.UUID
}

// emitShareNotification best-effort records an in-app notification for the recipient
// of a share. It never fails the caller: a notification problem is logged and
// swallowed so the share itself still succeeds.
func emitShareNotification(actorID, recipientID uuid.UUID, ntype string, refs shareRefs, permission string) {
	if notifications.R() == nil {
		return
	}
	actor := actorID
	if _, err := notifications.R().Create(notifications.Notification{
		UserID:         recipientID,
		Type:           ntype,
		ActorID:        &actor,
		RecipeID:       refs.RecipeID,
		CollectionID:   refs.CollectionID,
		MealPlanID:     refs.MealPlanID,
		ShoppingListID: refs.ShoppingListID,
		Permission:     permission,
	}); err != nil {
		zap.L().Warn("emit share notification", zap.String("type", ntype), zap.Error(err))
	}
}

// ListNotifications godoc
//
//	@ID				ListNotifications
//	@Summary		List your notifications
//	@Description	Lists the authenticated user's in-app notifications (newest first) with the total and unread counts. Use unread=true to return only unread items.
//	@Tags			Notifications
//	@Produce		json
//	@Security		Bearer
//	@Param			unread	query		boolean	false	"return only unread notifications"
//	@Param			limit	query		integer	false	"page size (default 25, max 100)"
//	@Param			offset	query		integer	false	"page offset"
//	@Success		200	{object}	notifications.ListResult	"page of notifications"
//	@Failure		400	{object}	render.ErrorResponse	"Bad Request"
//	@Failure		401	{string}	string					"Unauthorized"
//	@Failure		500	{object}	render.ErrorResponse	"Internal Server Error"
//	@Router			/api/v1/user/notifications [get]
func ListNotifications(w http.ResponseWriter, r *http.Request) {
	userID, ok := GetUserIDFromContext(r)
	if !ok {
		w.WriteHeader(http.StatusUnauthorized)
		return
	}

	q := r.URL.Query()
	onlyUnread := q.Get("unread") == "true"

	var limit, offset uint64
	if v := q.Get("limit"); v != "" {
		n, err := strconv.ParseUint(v, 10, 64)
		if err != nil {
			render.BadRequest(w, r, errors.New("invalid limit"))
			return
		}
		limit = n
	}
	if v := q.Get("offset"); v != "" {
		n, err := strconv.ParseUint(v, 10, 64)
		if err != nil {
			render.BadRequest(w, r, errors.New("invalid offset"))
			return
		}
		offset = n
	}

	result, err := notifications.R().List(userID, onlyUnread, limit, offset)
	if err != nil {
		render.Error(w, r, err, "List notifications")
		return
	}
	render.JSON(w, r, result)
}

// CountUnreadNotifications godoc
//
//	@ID				CountUnreadNotifications
//	@Summary		Count your unread notifications
//	@Description	Returns the number of unread notifications for the authenticated user (for a badge).
//	@Tags			Notifications
//	@Produce		json
//	@Security		Bearer
//	@Success		200	{object}	map[string]int64		"unread count"
//	@Failure		401	{string}	string					"Unauthorized"
//	@Failure		500	{object}	render.ErrorResponse	"Internal Server Error"
//	@Router			/api/v1/user/notifications/unread-count [get]
func CountUnreadNotifications(w http.ResponseWriter, r *http.Request) {
	userID, ok := GetUserIDFromContext(r)
	if !ok {
		w.WriteHeader(http.StatusUnauthorized)
		return
	}

	count, err := notifications.R().CountUnread(userID)
	if err != nil {
		render.Error(w, r, err, "Count unread notifications")
		return
	}
	render.JSON(w, r, map[string]int64{"unread": count})
}

// MarkNotificationRead godoc
//
//	@ID				MarkNotificationRead
//	@Summary		Mark a notification as read
//	@Description	Marks one of the authenticated user's notifications as read.
//	@Tags			Notifications
//	@Security		Bearer
//	@Param			id	path	string	true	"notification id"	format(uuid)
//	@Success		204
//	@Failure		401	{string}	string					"Unauthorized"
//	@Failure		404	{string}	string					"Not Found"
//	@Failure		500	{object}	render.ErrorResponse	"Internal Server Error"
//	@Router			/api/v1/user/notifications/{id}/read [post]
func MarkNotificationRead(w http.ResponseWriter, r *http.Request) {
	userID, ok := GetUserIDFromContext(r)
	if !ok {
		w.WriteHeader(http.StatusUnauthorized)
		return
	}
	id, ok := ParseParamUUID(w, r, "id")
	if !ok {
		return
	}

	if err := notifications.R().MarkRead(userID, id); err != nil {
		if errors.Is(err, notifications.ErrNotFound) {
			w.WriteHeader(http.StatusNotFound)
			return
		}
		render.Error(w, r, err, "Mark notification read")
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// MarkAllNotificationsRead godoc
//
//	@ID				MarkAllNotificationsRead
//	@Summary		Mark all notifications as read
//	@Description	Marks every unread notification of the authenticated user as read.
//	@Tags			Notifications
//	@Security		Bearer
//	@Success		204
//	@Failure		401	{string}	string					"Unauthorized"
//	@Failure		500	{object}	render.ErrorResponse	"Internal Server Error"
//	@Router			/api/v1/user/notifications/read-all [post]
func MarkAllNotificationsRead(w http.ResponseWriter, r *http.Request) {
	userID, ok := GetUserIDFromContext(r)
	if !ok {
		w.WriteHeader(http.StatusUnauthorized)
		return
	}

	if err := notifications.R().MarkAllRead(userID); err != nil {
		render.Error(w, r, err, "Mark all notifications read")
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// DeleteNotification godoc
//
//	@ID				DeleteNotification
//	@Summary		Delete a notification
//	@Description	Deletes one of the authenticated user's notifications.
//	@Tags			Notifications
//	@Security		Bearer
//	@Param			id	path	string	true	"notification id"	format(uuid)
//	@Success		204
//	@Failure		401	{string}	string					"Unauthorized"
//	@Failure		404	{string}	string					"Not Found"
//	@Failure		500	{object}	render.ErrorResponse	"Internal Server Error"
//	@Router			/api/v1/user/notifications/{id} [delete]
func DeleteNotification(w http.ResponseWriter, r *http.Request) {
	userID, ok := GetUserIDFromContext(r)
	if !ok {
		w.WriteHeader(http.StatusUnauthorized)
		return
	}
	id, ok := ParseParamUUID(w, r, "id")
	if !ok {
		return
	}

	if err := notifications.R().Delete(userID, id); err != nil {
		if errors.Is(err, notifications.ErrNotFound) {
			w.WriteHeader(http.StatusNotFound)
			return
		}
		render.Error(w, r, err, "Delete notification")
		return
	}
	w.WriteHeader(http.StatusNoContent)
}
