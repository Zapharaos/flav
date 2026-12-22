package router

import (
	"net/http"
	"testing"

	"github.com/Zapharaos/flav/backend/internal/audit"
	"github.com/Zapharaos/flav/backend/internal/auth"
	"github.com/go-chi/chi/v5"
	"github.com/spf13/viper"
)

// The audit rules refer to the routes by their pattern: a renamed route would silently
// leave the audit trail.
func TestAuditedRoutes(t *testing.T) {
	viper.Set("auth.jwt_signing_key", "test-signing-key-that-is-long-enough-32+")
	routes := map[string]bool{}
	_ = chi.Walk(New(auth.NewAuth(auth.CheckHeader)).Router, func(method, route string, _ http.Handler, _ ...func(http.Handler) http.Handler) error {
		routes[method+" "+route] = true
		return nil
	})
	for route, want := range map[string]string{
		"POST /auth/register":                               "user_register",
		"POST /auth/token":                                  "", // recorded by the login itself
		"POST /user/me/2fa/setup":                           "",
		"POST /user/me/2fa/setup/confirm":                   "two_factor_enable",
		"POST /user/me/2fa/disable":                         "two_factor_disable",
		"POST /user/me/2fa/recovery-codes":                  "recovery_codes_regenerate",
		"PUT /user/me/password":                             "password_change",
		"PUT /user/me/email":                                "email_change",
		"POST /user/me/logout":                              "logout",
		"DELETE /user/me/sessions/{jti}":                    "session_revoke",
		"POST /user/me/avatar/":                             "",
		"PUT /user/me/":                                     "user_update",
		"DELETE /user/me/":                                  "user_delete",
		"POST /user/mcp/tokens/":                            "mcp_token_create",
		"DELETE /user/mcp/tokens/{id}":                      "mcp_token_revoke",
		"POST /user/recipes/":                               "",
		"DELETE /user/recipes/{id}/":                        "recipe_delete",
		"DELETE /user/recipes/{id}/favorite":                "",
		"DELETE /user/recipes/{id}/shares/{userId}":         "",
		"DELETE /user/families/{groupId}/members/{userId}/": "family_change",
		"POST /user/families/{groupId}/avatar/":             "",
		"POST /user/invitations/{id}/accept":                "family_change",
		"PUT /admin/users/{id}/":                            "user_update",
		"DELETE /admin/users/{id}/":                         "user_delete",
		"GET /admin/users/{id}/":                            "",
		"PUT /admin/users/{id}/password":                    "password_reset",
		"DELETE /admin/users/{id}/2fa":                      "two_factor_disable",
		"PUT /admin/users/{id}/roles/":                      "user_roles_change",
		"DELETE /admin/users/{id}/sessions/":                "session_revoke",
		"PUT /admin/security/role/{id}/permission/":         "role_change",
		"PUT /admin/security/role/{id}/user/":               "user_roles_change",
		"DELETE /admin/security/permission/{id}/":           "permission_change",
		"POST /admin/ingredients/{id}/merge":                "ingredient_change",
		"DELETE /admin/utensils/{id}":                       "utensil_change",
		"PUT /admin/settings/sso":                           "settings_change",
		"POST /user/meal-plans/":                            "",
	} {
		var method, pattern string
		for i := range route {
			if route[i] == ' ' {
				method, pattern = route[:i], "/api/v1"+route[i+1:]
				break
			}
		}
		if !routes[method+" "+pattern] {
			t.Errorf("%s: no such route", route)
		}
		if got, _, _ := audit.Classify(method, pattern); string(got) != want {
			t.Errorf("%s: %q, want %q", route, got, want)
		}
	}
}
