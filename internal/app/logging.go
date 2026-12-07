package app

import (
	"context"
	"log/slog"
	"slices"
	"time"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/level66network/peeringdb-mcp/internal/tools"
)

// logToolCalls leaves out arguments and error texts: they hold what a user asked
// for.
func logToolCalls(next mcp.MethodHandler) mcp.MethodHandler {
	return func(ctx context.Context, method string, request mcp.Request) (mcp.Result, error) {
		call, isCall := request.(*mcp.CallToolRequest)
		if !isCall {
			return next(ctx, method, request)
		}
		started := time.Now()
		result, err := next(ctx, method, request)
		toolResult, _ := result.(*mcp.CallToolResult)
		failed := err != nil || (toolResult != nil && toolResult.IsError)
		slog.Info("tool call", "tool", toolName(call.Params.Name), "failed", failed,
			"duration", time.Since(started).Round(time.Millisecond))
		return result, err
	}
}

// toolName keeps text made up by a client out of the log.
func toolName(name string) string {
	if slices.Contains(tools.Names, name) {
		return name
	}
	return "unknown"
}
