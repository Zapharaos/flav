package mcp

import (
	"context"
	"fmt"
	"net/http"
	"reflect"
	"strings"

	"github.com/Zapharaos/flav/backend/internal/auth/events"
	"github.com/Zapharaos/flav/backend/internal/auth/mcptokens"
	"github.com/google/uuid"
	mcpsdk "github.com/modelcontextprotocol/go-sdk/mcp"
)

// requestKey holds the HTTP request in the context, for the audit trail.
type requestKey struct{}

// audited adds every call of a tool to the audit trail: which tool, on what, with which token
// and whether it worked. Never what was sent.
func audited[In, Out any](tool string, h mcpsdk.ToolHandlerFor[In, Out]) mcpsdk.ToolHandlerFor[In, Out] {
	return func(ctx context.Context, req *mcpsdk.CallToolRequest, in In) (*mcpsdk.CallToolResult, Out, error) {
		res, out, err := h(ctx, req, in)
		r, hasRequest := ctx.Value(requestKey{}).(*http.Request)
		token, hasToken := ctx.Value(tokenKey{}).(mcptokens.MCPToken)
		user, hasUser := userFromCtx(ctx)
		if hasRequest && hasToken && hasUser {
			go events.Record(r, events.Action{
				UserID: &user.ID, Email: user.Email, Type: events.EventMCPTool, Failed: err != nil,
				ResourceType: resourceType(tool), ResourceID: resourceID(tool, in, out),
				Metadata: map[string]any{"mcpTool": tool},
				Source:   events.SourceMCP, MCPTokenID: &token.ID,
			})
		}
		return res, out, err
	}
}

// resourceType returns what a tool acts on, which its name starts with.
func resourceType(tool string) string {
	for _, prefix := range []string{"meal_plan", "shopping_list"} {
		if strings.HasPrefix(tool, prefix+"_") {
			return prefix
		}
	}
	name, _, _ := strings.Cut(tool, "_")
	return name
}

// resourceID returns the id of what a tool acted on: in its answer when the tool created it, in
// its input otherwise. Empty when there is none, or when the agent sent something else.
func resourceID(tool string, in, out any) string {
	source := reflect.ValueOf(in)
	for _, suffix := range []string{"_create", "_copy", "_upload"} {
		if strings.HasSuffix(tool, suffix) {
			source = reflect.ValueOf(out).Field(0) // e.g. recipeOutput.Recipe
		}
	}
	for _, field := range []string{"ID", "ImageID", "CollectionID", "MealPlanID", "ShoppingListID"} {
		if v := source.FieldByName(field); v.IsValid() {
			if id, err := uuid.Parse(fmt.Sprint(v.Interface())); err == nil && id != uuid.Nil {
				return id.String()
			}
			return ""
		}
	}
	return ""
}
