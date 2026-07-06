package mcp

import (
	"errors"

	"go.uber.org/zap"
)

// errInternal is the opaque error surfaced to the MCP client for any internal
// (repository/infrastructure) failure. The real cause is logged server-side by
// toolErr and never leaked to the LLM — mirroring render.Error on the HTTP layer.
var errInternal = errors.New("internal error")

// toolErr logs an internal failure with its operation context and returns the
// generic errInternal. Use it at every repository/infra call site so that (a) the
// server keeps an actionable log and (b) driver/SQL details never reach the agent.
// User-facing errors (bad UUID, validation, not-found) must NOT go through toolErr:
// they guide the agent to correct itself and are returned as-is.
func toolErr(err error, op string) error {
	zap.L().Error("mcp: tool failed", zap.String("op", op), zap.Error(err))
	return errInternal
}
