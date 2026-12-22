package mcp

import (
	"errors"

	"github.com/Zapharaos/flav/backend/internal/planning"
	"github.com/Zapharaos/flav/backend/internal/recipes"
	"go.uber.org/zap"
)

// errInternal is the opaque error surfaced to the MCP client for any internal
// (repository/infrastructure) failure. The real cause is logged server-side by
// toolErr and never leaked to the LLM — mirroring render.Error on the HTTP layer.
var errInternal = errors.New("internal error")

// agentErrors are the refusals a repository or service may return that the agent can act on.
var agentErrors = []error{
	recipes.ErrMIMENotAllowed,
	recipes.ErrFileTooLarge,
	recipes.ErrCountExceeded,
	recipes.ErrQuotaExceeded,
	recipes.ErrCollectionNotFound,
	recipes.ErrCollectionNameConflict,
	planning.ErrMealPlanNotFound,
	planning.ErrMealPlanNameConflict,
	planning.ErrMealPlanEntryNotFound,
	planning.ErrShoppingListNotFound,
	planning.ErrShoppingListNameConflict,
	planning.ErrShoppingItemNotFound,
	planning.ErrForbidden,
}

// toolErr returns one of the agentErrors as-is, so that the agent can correct itself. Any
// other error is logged with its operation context and replaced by the generic errInternal.
// Use it at every repository/infra call site so that (a) the server keeps an actionable log
// and (b) driver/SQL details never reach the agent.
func toolErr(err error, op string) error {
	for _, known := range agentErrors {
		if errors.Is(err, known) {
			return known
		}
	}
	zap.L().Error("mcp: tool failed", zap.String("op", op), zap.Error(err))
	return errInternal
}
