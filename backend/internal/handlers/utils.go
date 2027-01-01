package handlers

import (
	"errors"
	"fmt"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/Zapharaos/flav/backend/internal/app"
	"github.com/Zapharaos/flav/backend/internal/auth/permissions"
	"github.com/Zapharaos/flav/backend/internal/auth/roles"
	"github.com/Zapharaos/flav/backend/internal/auth/users"
	"github.com/Zapharaos/flav/backend/internal/family"
	"github.com/Zapharaos/flav/backend/internal/handlers/render"
	"github.com/Zapharaos/flav/backend/internal/utils/httputils"
	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
	"go.uber.org/zap"
)

// CheckPermission checks if context user has permission
// if user has no permission, it returns 403 status code
// returns true to indicate that the user has the permission
// returns false to indicate that the user has not the permission and the request should be stopped
func CheckPermission(w http.ResponseWriter, r *http.Request, permission string) bool {
	user, ok := GetUserFromContext(r)
	if !ok {
		w.WriteHeader(http.StatusUnauthorized)
		return false
	}

	// check if the user has the permission
	if !user.HasPermission(permission) {
		w.WriteHeader(http.StatusForbidden)
		return false
	}

	return true
}

// ErrInsufficientPrivileges is returned to an administrator acting on more rights than their own.
var ErrInsufficientPrivileges = errors.New("insufficient-privileges")

// holdsPermissions answers 403 unless the caller has every given permission. Without it, someone
// allowed to manage roles or passwords could make themselves super administrator.
func holdsPermissions(w http.ResponseWriter, r *http.Request, perms []permissions.Permission) bool {
	user, _ := GetUserFromContext(r)
	for _, p := range perms {
		if !user.HasPermission(p.Value) {
			render.Forbidden(w, r, ErrInsufficientPrivileges)
			return false
		}
	}
	return true
}

// canManageRoles is holdsPermissions for all the permissions of the given roles.
func canManageRoles(w http.ResponseWriter, r *http.Request, roleIDs ...uuid.UUID) bool {
	for _, id := range roleIDs {
		perms, err := permissions.R().GetAllByRoleId(id)
		if err != nil {
			render.Error(w, r, err, "canManageRoles")
			return false
		}
		if !holdsPermissions(w, r, perms) {
			return false
		}
	}
	return true
}

// canManageUser is canManageRoles for the roles of the given user.
func canManageUser(w http.ResponseWriter, r *http.Request, userID uuid.UUID) bool {
	held, err := roles.R().GetRolesByUserId(userID)
	if err != nil {
		render.Error(w, r, err, "canManageUser")
		return false
	}
	for _, role := range held {
		if !canManageRoles(w, r, role.Id) {
			return false
		}
	}
	return true
}

// GetUserFromContext extract the logged user from the request context
func GetUserFromContext(r *http.Request) (users.UserWithRoles, bool) {
	_user := r.Context().Value(app.ContextKeyUser)
	if _user == nil {
		zap.L().Warn("No context user provided")
		return users.UserWithRoles{}, false
	}
	user, ok := _user.(users.UserWithRoles)
	if !ok {
		zap.L().Warn("Invalid user type in context")
		return users.UserWithRoles{}, false
	}
	return user, true
}

// GetJTIFromContext returns the JTI of the current JWT token, or uuid.Nil if
// not present (e.g. older tokens without a jti claim, or non-JWT contexts).
func GetJTIFromContext(r *http.Request) uuid.UUID {
	raw := r.Context().Value(app.ContextKeyJTI)
	if raw == nil {
		return uuid.Nil
	}
	s, ok := raw.(string)
	if !ok {
		return uuid.Nil
	}
	id, err := uuid.Parse(s)
	if err != nil {
		return uuid.Nil
	}
	return id
}

// GetUserIDFromContext extract the logged user ID from the request context
func GetUserIDFromContext(r *http.Request) (uuid.UUID, bool) {
	user, ok := GetUserFromContext(r)
	if !ok || user.ID == uuid.Nil {
		zap.L().Warn("No context user provided")
		return uuid.Nil, false
	}
	return user.ID, true
}

// ParseParamString parses a string from the request parameters (using key parameter)
func ParseParamString(w http.ResponseWriter, r *http.Request, key string) (string, bool) {
	value := chi.URLParam(r, key)
	if value == "" {
		zap.L().Debug("Parse string", zap.String("key", key))
		render.BadRequest(w, r, fmt.Errorf("invalid %s", key))
		return "", false
	}

	return value, true
}

// ParseParamUUID parses an uuid from the request parameters (using key parameter)
func ParseParamUUID(w http.ResponseWriter, r *http.Request, key string) (uuid.UUID, bool) {
	return parseUUID(w, r, key, chi.URLParam(r, key))
}

// parseImageID reads the "imageId" of a download. The web app adds ".jpg" to it, whatever the
// format: without an extension, a page of photos looks like a crawl to tools such as CrowdSec,
// which then block the visitor.
func parseImageID(w http.ResponseWriter, r *http.Request) (uuid.UUID, bool) {
	return parseUUID(w, r, "imageId", strings.TrimSuffix(chi.URLParam(r, "imageId"), ".jpg"))
}

func parseUUID(w http.ResponseWriter, r *http.Request, key, value string) (uuid.UUID, bool) {
	result, err := uuid.Parse(value)
	if err != nil {
		zap.L().Debug("Parse uuid", zap.String("key", key), zap.Error(err))
		render.BadRequest(w, r, fmt.Errorf("invalid %s", key))
		return uuid.UUID{}, false
	}

	return result, true
}

// ParseUUIDPair is a helper function to parse a key and base UUIDs from the request
// using the key "id" for the base UUID
func ParseUUIDPair(w http.ResponseWriter, r *http.Request, key string) (baseID, keyID uuid.UUID, ok bool) {
	keyID, ok = ParseParamUUID(w, r, key)
	if !ok {
		return
	}
	baseID, ok = ParseParamUUID(w, r, "id")
	return
}

// ParseUUIDs parses a slice of UUID strings and returns []uuid.UUID.
// On error it writes a 400 response and returns false.
func ParseUUIDs(w http.ResponseWriter, r *http.Request, raw []string) ([]uuid.UUID, bool) {
	ids := make([]uuid.UUID, 0, len(raw))
	for _, s := range raw {
		id, err := uuid.Parse(s)
		if err != nil {
			zap.L().Debug("Parse uuid slice", zap.String("value", s), zap.Error(err))
			render.BadRequest(w, r, fmt.Errorf("invalid uuid: %s", s))
			return nil, false
		}
		ids = append(ids, id)
	}
	return ids, true
}

// ParseParamBool parses a boolean from the request parameters (using key parameter)
func ParseParamBool(w http.ResponseWriter, r *http.Request, key string) (bool, bool) {
	value := r.URL.Query().Get(key)

	if value == "" {
		zap.L().Debug("Parse bool", zap.String("key", key))
		render.BadRequest(w, r, fmt.Errorf("invalid %s", key))
		return false, false
	}

	result, err := strconv.ParseBool(value)
	if err != nil {
		zap.L().Debug("Parse bool", zap.String("key", key), zap.Error(err))
		render.BadRequest(w, r, fmt.Errorf("invalid %s", key))
		return false, false
	}

	return result, true
}

// queryArchived reports whether the request asks for archived resources via the
// optional `archived` query parameter. Absent or unparsable values mean false (active).
func queryArchived(r *http.Request) bool {
	v, err := strconv.ParseBool(r.URL.Query().Get("archived"))
	return err == nil && v
}

// querySources parses the optional `source` query parameter as a comma-separated list
// of origin values (mine, family, shared). Returns nil when the parameter is absent or
// empty, which callers interpret as "all sources".
func querySources(r *http.Request) []string {
	raw := r.URL.Query().Get("source")
	if raw == "" {
		return nil
	}
	var out []string
	for _, s := range strings.Split(raw, ",") {
		s = strings.TrimSpace(s)
		if s != "" {
			out = append(out, s)
		}
	}
	return out
}

// queryFamilyIDs parses the optional `familyIds` query parameter (comma-separated group
// ids) used by every listing that supports the family source. Naming the groups you want
// already says "only what those families share with me", so **familyIds implies
// source=family**: there is no cross-parameter rule and no 400 when `source` is absent —
// the domain layer drops the other source branches (see recipes.accessScope).
//
// Absent → (nil, true). A malformed uuid, or a group the viewer is not a member of → 400
// (the caller just `return`s on !ok, mirroring the Parse* helpers).
func queryFamilyIDs(w http.ResponseWriter, r *http.Request, viewerID uuid.UUID) ([]uuid.UUID, bool) {
	ids, err := parseUUIDCSV(r.URL.Query().Get("familyIds"))
	if err != nil {
		render.BadRequest(w, r, errors.New("invalid familyIds"))
		return nil, false
	}
	if len(ids) == 0 {
		return nil, true
	}
	if !validateFamilyIDs(w, r, viewerID, &ids) {
		return nil, false
	}
	return ids, true
}

// queryAuthorIDs parses the optional `authorIds` query parameter (comma-separated user
// ids) restricting a listing to those authors. Unlike familyIds the ids are NOT
// validated against anything: an author you cannot see simply matches no accessible row,
// so an unknown or unauthorized id yields an empty result rather than an error — and no
// existence oracle.
func queryAuthorIDs(w http.ResponseWriter, r *http.Request) ([]uuid.UUID, bool) {
	ids, err := parseUUIDCSV(r.URL.Query().Get("authorIds"))
	if err != nil {
		render.BadRequest(w, r, errors.New("invalid authorIds"))
		return nil, false
	}
	return ids, true
}

// viewerFamilyIDs returns the set of family groups the viewer belongs to.
func viewerFamilyIDs(viewerID uuid.UUID) (map[uuid.UUID]struct{}, error) {
	contexts, err := family.R().ListMemberContexts(viewerID)
	if err != nil {
		return nil, err
	}
	set := make(map[uuid.UUID]struct{}, len(contexts))
	for _, c := range contexts {
		set[c.GroupID] = struct{}{}
	}
	return set, nil
}

// validateFamilyIDs checks that every id in a create/update payload's familyIds is a
// group the viewer belongs to, writing a 400 and returning ok=false otherwise. A nil
// slice (the field was omitted) is always valid — it means "default" on create and
// "leave unchanged" on update; an empty slice means "private" and needs no check.
func validateFamilyIDs(w http.ResponseWriter, r *http.Request, viewerID uuid.UUID, ids *[]uuid.UUID) bool {
	if ids == nil || len(*ids) == 0 {
		return true
	}
	mine, err := viewerFamilyIDs(viewerID)
	if err != nil {
		render.Error(w, r, err, "validateFamilyIDs")
		return false
	}
	for _, id := range *ids {
		if _, ok := mine[id]; !ok {
			render.BadRequest(w, r, fmt.Errorf("not a member of family %s", id))
			return false
		}
	}
	return true
}

// validateFamilyIDsUpdate is validateFamilyIDs for an existing entity: a group it is already
// granted to stays valid after the owner has left that group, so saving keeps the grant.
// listGrants is owner-scoped: it returns nothing when ownerID does not own the entity.
func validateFamilyIDsUpdate(w http.ResponseWriter, r *http.Request, ownerID, entityID uuid.UUID, ids *[]uuid.UUID,
	listGrants func(ownerID, entityID uuid.UUID) ([]uuid.UUID, error)) bool {
	if ids == nil || len(*ids) == 0 {
		return true
	}
	granted, err := listGrants(ownerID, entityID)
	if err != nil {
		render.Error(w, r, err, "validateFamilyIDsUpdate")
		return false
	}
	added := slices.DeleteFunc(slices.Clone(*ids), func(id uuid.UUID) bool {
		return slices.Contains(granted, id)
	})
	return validateFamilyIDs(w, r, ownerID, &added)
}

// ParseTimeQueryParam reads a query parameter from the URL and parses it as time.Time (RFC3339)
func ParseTimeQueryParam(r *http.Request, param string) (time.Time, error) {
	value := r.URL.Query().Get(param)
	if value == "" {
		return time.Time{}, nil
	}
	t, err := time.Parse(time.RFC3339, value)
	if err != nil {
		return time.Time{}, fmt.Errorf("invalid time format for %s: %w", param, err)
	}
	return t, nil
}

// ParseDurationQueryParam reads a query parameter from the URL and parses it as time.Duration
func ParseDurationQueryParam(r *http.Request, param string) (time.Duration, error) {
	value := r.URL.Query().Get(param)
	if value == "" {
		return time.Duration(0), nil
	}
	d, err := time.ParseDuration(value)
	if err != nil {
		return 0, fmt.Errorf("invalid duration format for %s: %w", param, err)
	}
	return d, nil
}

// ClientIP extracts the real client IP from the request.
func ClientIP(r *http.Request) string { return httputils.ClientIP(r) }
