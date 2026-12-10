package app

import (
	"bufio"
	"context"
	"crypto/sha256"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"sync"
	"time"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/level66network/peeringdb-mcp/internal/peeringdb"
)

const (
	// maxConcurrentRequests bounds the calls in flight, each of which may hold
	// a large answer from PeeringDB. Eight of the largest answers, held as text
	// and as decoded values, stay within the memory of the pod.
	maxConcurrentRequests = 8
	// maxCallsPerKey keeps one user from taking all of those.
	maxCallsPerKey = 4
	// callTimeout bounds one call, including the time its queries wait their turn.
	callTimeout = 2 * time.Minute
	// writeTimeout leaves time to send the answer of a call that used all of its own.
	writeTimeout = callTimeout + 30*time.Second
)

type requestContextKey struct{}

// limitConcurrency refuses requests while too many are in flight.
func limitConcurrency(next http.Handler) http.Handler {
	slots := make(chan struct{}, maxConcurrentRequests)
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		select {
		case slots <- struct{}{}:
			defer func() { <-slots }()
			next.ServeHTTP(w, r)
		default:
			w.Header().Set("Retry-After", "1")
			http.Error(w, "too many requests in flight", http.StatusServiceUnavailable)
		}
	})
}

// noteRequestContext makes the context of an HTTP request known to
// endWithRequest. The SDK gives handlers a context that keeps its values but is
// not cancelled with it.
func noteRequestContext(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		next.ServeHTTP(w, r.WithContext(context.WithValue(r.Context(), requestContextKey{}, r.Context())))
	})
}

// endWithRequest cancels a call when the client that sent it is gone.
func endWithRequest(next mcp.MethodHandler) mcp.MethodHandler {
	return func(ctx context.Context, method string, request mcp.Request) (mcp.Result, error) {
		ctx, cancel := context.WithCancel(ctx)
		defer cancel()
		if httpRequest, ok := ctx.Value(requestContextKey{}).(context.Context); ok {
			stop := context.AfterFunc(httpRequest, cancel)
			defer stop()
		}
		return next(ctx, method, request)
	}
}

func limitDuration(next mcp.MethodHandler) mcp.MethodHandler {
	return func(ctx context.Context, method string, request mcp.Request) (mcp.Result, error) {
		ctx, cancel := context.WithTimeout(ctx, callTimeout)
		defer cancel()
		return next(ctx, method, request)
	}
}

// limitCallsPerKey answers tool calls over HTTP beyond the number one API key
// may have in flight with an error. It needs the key in the context.
func limitCallsPerKey() mcp.Middleware {
	var mu sync.Mutex
	running := map[[sha256.Size]byte]int{}
	add := func(id [sha256.Size]byte, change int) int {
		mu.Lock()
		defer mu.Unlock()
		running[id] += change
		count := running[id]
		if count == 0 {
			delete(running, id)
		}
		return count
	}
	return func(next mcp.MethodHandler) mcp.MethodHandler {
		return func(ctx context.Context, method string, request mcp.Request) (mcp.Result, error) {
			id, noKey := peeringdb.Identity(ctx)
			_, isCall := request.(*mcp.CallToolRequest)
			// Without a usable key a call ends at once.
			if !isCall || noKey != nil || ctx.Value(requestContextKey{}) == nil {
				return next(ctx, method, request)
			}
			defer add(id, -1)
			if add(id, 1) > maxCallsPerKey {
				var refused mcp.CallToolResult
				refused.SetError(fmt.Errorf("rate limit: at most %d calls at once per API key, try again shortly", maxCallsPerKey))
				return &refused, nil
			}
			return next(ctx, method, request)
		}
	}
}

// limitWriteTime keeps a client that does not read from holding its response.
func limitWriteTime(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if err := http.NewResponseController(w).SetWriteDeadline(time.Now().Add(writeTimeout)); err != nil {
			slog.Warn("cannot set a write deadline", "error", err)
		}
		next.ServeHTTP(w, r)
	})
}

// refuseBatches rejects JSON-RPC batches, with which a single request could
// start any number of calls at once. Current MCP has no batches.
func refuseBatches(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodPost {
			body := bufio.NewReader(http.MaxBytesReader(w, r.Body, maxRequestBytes))
			if first, err := firstByte(body); err == nil && first == '[' {
				http.Error(w, "JSON-RPC batches are not supported", http.StatusBadRequest)
				return
			}
			r.Body = io.NopCloser(body)
		}
		next.ServeHTTP(w, r)
	})
}

// firstByte returns the first byte that is not JSON white space, leaving it unread.
func firstByte(body *bufio.Reader) (byte, error) {
	for {
		next, err := body.Peek(1)
		if err != nil {
			return 0, err
		}
		switch next[0] {
		case ' ', '\t', '\r', '\n':
			_, _ = body.Discard(1)
		default:
			return next[0], nil
		}
	}
}
