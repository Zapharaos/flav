// Package mcp exposes Flav over the Model Context Protocol so an LLM agent can act
// for a user: recipes with their images, references and shared libraries, favorites,
// collections, suggestions, wishes, meal plans and shopping lists.
//
// Requests are authenticated by the MCP-token Middleware, which injects the user
// under app.ContextKeyUser; tool handlers read it back via userFromCtx.
package mcp

import (
	"context"
	"errors"
	"fmt"

	"github.com/Zapharaos/flav/backend/internal/app"
	"github.com/Zapharaos/flav/backend/internal/auth/users"
)

// errUnauthenticated is returned by tools when no user is present in the context.
// In practice the Middleware guarantees one, so this is a defensive guard.
var errUnauthenticated = errors.New("unauthenticated")

// tokenKey holds in the context the mcptokens.MCPToken that authenticated the request.
type tokenKey struct{}

// parseSource validates the origin filter of a listing; empty means every origin.
func parseSource(source string) ([]string, error) {
	switch source {
	case "":
		return nil, nil
	case "mine", "family", "shared":
		return []string{source}, nil
	}
	return nil, fmt.Errorf("invalid source %q: use mine, family or shared", source)
}

// userFromCtx extracts the authenticated user injected by Middleware.
func userFromCtx(ctx context.Context) (users.UserWithRoles, bool) {
	v := ctx.Value(app.ContextKeyUser)
	if v == nil {
		return users.UserWithRoles{}, false
	}
	u, ok := v.(users.UserWithRoles)
	return u, ok
}
