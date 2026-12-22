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
	"fmt"
	"net/http"

	"github.com/Zapharaos/flav/backend/internal/app"
	"github.com/Zapharaos/flav/backend/internal/auth/events"
	"github.com/Zapharaos/flav/backend/internal/auth/users"
)

// errUnauthenticated is returned by tools when no user is present in the context.
// In practice the Middleware guarantees one, so this is a defensive guard.
var errUnauthenticated = errors.New("unauthenticated")

// readOnlyKey marks in the context a request authenticated with a read-only token.
type readOnlyKey struct{}

// requestKey holds the HTTP request in the context, for the audit trail.
type requestKey struct{}

// record adds the result of a tool to the audit trail, as the HTTP API does for the same action.
func record(ctx context.Context, user users.UserWithRoles, tool string, action events.Action, err error) {
	r, ok := ctx.Value(requestKey{}).(*http.Request)
	if !ok {
		return
	}
	action.UserID, action.Email = &user.ID, user.Email
	action.Failed = err != nil
	action.Metadata = map[string]any{"mcpTool": tool}
	go events.Record(r, action)
}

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
