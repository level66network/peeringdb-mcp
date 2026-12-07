package app

import (
	"context"
	"errors"
	"log/slog"
	"runtime/debug"

	"github.com/modelcontextprotocol/go-sdk/mcp"
)

var errInternal = errors.New("internal error in this server, see its log")

func recoverPanics(next mcp.MethodHandler) mcp.MethodHandler {
	return func(ctx context.Context, method string, request mcp.Request) (result mcp.Result, err error) {
		defer func() {
			if cause := recover(); cause != nil {
				slog.Error("panic", "method", method, "cause", cause, "stack", string(debug.Stack()))
				result, err = nil, errInternal
			}
		}()
		return next(ctx, method, request)
	}
}
