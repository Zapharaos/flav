// Package audit records the meaningful actions (administration, account security, a few
// recipe and family changes) in the audit trail, next to the logins of the events package.
//
// The middleware wraps the routes: once the handler answered, the request is classified
// from its method and route pattern, and recorded without delaying the response. Only the
// route and the result are kept, never the request body.
package audit

import (
	"context"
	"net/http"
	"slices"
	"strings"

	"github.com/Zapharaos/flav/backend/internal/app"
	"github.com/Zapharaos/flav/backend/internal/auth/events"
	"github.com/Zapharaos/flav/backend/internal/auth/users"
	"github.com/go-chi/chi/v5"
	"github.com/go-chi/chi/v5/middleware"
	"github.com/google/uuid"
)

const basePath = "/api/v1"

type contextKey struct{}

type subject struct {
	userID *uuid.UUID
	email  string
}

// SetUser attributes the event of the request to a user, where the context has none (a
// registration) or must not be used (a deleted account: userID is then nil).
func SetUser(r *http.Request, userID *uuid.UUID, email string) {
	if s, _ := r.Context().Value(contextKey{}).(*subject); s != nil {
		s.userID, s.email = userID, email
	}
}

// rule classifies the requests on prefix and its sub-paths.
type rule struct {
	prefix       string
	methods      []string // empty: every method but GET, HEAD and OPTIONS
	eventType    events.EventType
	resourceType string
}

// rules are evaluated in order, the first match wins. An empty event type ignores the request.
var rules = []rule{
	{"/auth/register", nil, events.EventUserRegister, "user"},

	{"/user/me/2fa/setup/confirm", nil, events.EventTwoFactorEnable, "user"},
	{"/user/me/2fa/setup", nil, "", ""},
	{"/user/me/2fa/disable", nil, events.EventTwoFactorDisable, "user"},
	{"/user/me/2fa/recovery-codes", nil, events.EventRecoveryCodes, "user"},
	{"/user/me/password", nil, events.EventPasswordChange, "user"},
	{"/user/me/email", nil, events.EventEmailChange, "user"},
	{"/user/me/logout", nil, events.EventLogout, "session"},
	{"/user/me/sessions", nil, events.EventSessionRevoke, "session"},
	{"/user/me/avatar", nil, "", ""},
	{"/user/me", []string{http.MethodDelete}, events.EventUserDelete, "user"},
	{"/user/me", nil, events.EventUserUpdate, "user"},
	{"/user/mcp/tokens", []string{http.MethodPost}, events.EventMCPTokenCreate, "mcp_token"},
	{"/user/mcp/tokens", nil, events.EventMCPTokenRevoke, "mcp_token"},

	{"/user/ingredients", nil, events.EventIngredientChange, "ingredient"},
	{"/user/utensils", nil, events.EventUtensilChange, "utensil"},
	// The recipe itself, not its images, shares or favorite marker.
	{"/user/recipes/{id}/", nil, "", ""},
	{"/user/recipes/{id}", []string{http.MethodDelete}, events.EventRecipeDelete, "recipe"},
	{"/user/families/{groupId}/avatar", nil, "", ""},
	{"/user/families", nil, events.EventFamilyChange, "family"},
	{"/user/invitations", nil, events.EventFamilyChange, "invitation"},

	{"/admin/users/{id}/password", nil, events.EventPasswordReset, "user"},
	{"/admin/users/{id}/2fa", nil, events.EventTwoFactorDisable, "user"},
	{"/admin/users/{id}/roles", nil, events.EventUserRolesChange, "user"},
	{"/admin/users/{id}/sessions", nil, events.EventSessionRevoke, "user"},
	{"/admin/users", []string{http.MethodDelete}, events.EventUserDelete, "user"},
	{"/admin/users", nil, events.EventUserUpdate, "user"},
	{"/admin/security/role/{id}/user", nil, events.EventUserRolesChange, "role"},
	{"/admin/security/role", nil, events.EventRoleChange, "role"},
	{"/admin/security/permission", nil, events.EventPermissionChange, "permission"},
	{"/admin/ingredients", nil, events.EventIngredientChange, "ingredient"},
	{"/admin/utensils", nil, events.EventUtensilChange, "utensil"},
	{"/admin/settings", nil, events.EventSettingsChange, "settings"},
}

func (ru rule) matches(method, pattern string) bool {
	if len(ru.methods) > 0 && !slices.Contains(ru.methods, method) {
		return false
	}
	if below, ok := strings.CutSuffix(ru.prefix, "/"); ok {
		return strings.HasPrefix(pattern, below+"/")
	}
	return pattern == ru.prefix || strings.HasPrefix(pattern, ru.prefix+"/")
}

// Classify returns the event type and the resource type of a request, ok is false when it
// is not audited.
func Classify(method, pattern string) (eventType events.EventType, resourceType string, ok bool) {
	if method == http.MethodGet || method == http.MethodHead || method == http.MethodOptions {
		return "", "", false
	}
	pattern = strings.TrimPrefix(strings.TrimRight(pattern, "/"), basePath)
	for _, ru := range rules {
		if ru.matches(method, pattern) {
			return ru.eventType, ru.resourceType, ru.eventType != ""
		}
	}
	return "", "", false
}

// Middleware records the meaningful requests of the wrapped routes. It must come after the
// authentication, which provides the user.
func Middleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		s := &subject{}
		if user, ok := r.Context().Value(app.ContextKeyUser).(users.UserWithRoles); ok {
			s.userID, s.email = &user.ID, user.Email
		}
		r = r.WithContext(context.WithValue(r.Context(), contextKey{}, s))
		ww := middleware.NewWrapResponseWriter(w, r.ProtoMajor)

		next.ServeHTTP(ww, r)

		// The pattern is complete once the request was routed.
		pattern := chi.RouteContext(r.Context()).RoutePattern()
		eventType, resourceType, ok := Classify(r.Method, pattern)
		if !ok {
			return
		}
		action := events.Action{
			UserID: s.userID, Email: s.email, Type: eventType, ResourceType: resourceType, ResourceID: resourceID(r),
			Metadata: map[string]any{"method": r.Method, "route": strings.TrimPrefix(strings.TrimRight(pattern, "/"), basePath)},
		}
		if status := ww.Status(); status >= http.StatusBadRequest {
			action.Failed = true
			action.Metadata["httpStatus"] = status
		}
		go events.Record(r, action)
	})
}

func resourceID(r *http.Request) string {
	for _, param := range []string{"groupId", "id", "jti"} {
		if id := chi.URLParam(r, param); id != "" {
			return id
		}
	}
	return ""
}
