// Package mcp exposes the recipes domain over the Model Context Protocol so an
// LLM agent can create, read, search, update and delete recipes, manage their
// references (cuisine/tag), add to the shared ingredient/utensil
// libraries and read/write recipe images.
//
// Requests are authenticated by the MCP-token Middleware, which injects the user
// under app.ContextKeyUser; tool handlers read it back via userFromCtx.
package mcp

import (
	"context"
	"errors"

	"github.com/Zapharaos/flav/backend/internal/app"
	"github.com/Zapharaos/flav/backend/internal/auth/users"
)

// errUnauthenticated is returned by tools when no user is present in the context.
// In practice the Middleware guarantees one, so this is a defensive guard.
var errUnauthenticated = errors.New("unauthenticated")

// readOnlyKey marks in the context a request authenticated with a read-only token.
type readOnlyKey struct{}

// userFromCtx extracts the authenticated user injected by Middleware.
func userFromCtx(ctx context.Context) (users.UserWithRoles, bool) {
	v := ctx.Value(app.ContextKeyUser)
	if v == nil {
		return users.UserWithRoles{}, false
	}
	u, ok := v.(users.UserWithRoles)
	return u, ok
}
