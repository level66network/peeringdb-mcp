package app

import (
	"context"
	"crypto/sha256"
	"crypto/subtle"
	"errors"
	"log/slog"
	"net/http"
	"strings"
	"time"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/level66network/peeringdb-mcp/internal/peeringdb"
	"github.com/level66network/peeringdb-mcp/internal/tools"
)

const (
	keyHeader       = "X-PeeringDB-API-Key"
	maxRequestBytes = 1 << 20
	headerTimeout   = 10 * time.Second
	// readTimeout covers a whole request. It does not limit how long the
	// answer may take.
	readTimeout     = 30 * time.Second
	idleTimeout     = 2 * time.Minute
	shutdownTimeout = 10 * time.Second
)

func NewServer(cfg Config, version string) (*mcp.Server, error) {
	client, err := peeringdb.New(peeringdb.Options{BaseURL: cfg.URL, UserAgent: "peeringdb-mcp/" + version})
	if err != nil {
		return nil, err
	}
	server := mcp.NewServer(&mcp.Implementation{Name: "peeringdb-mcp", Version: version}, &mcp.ServerOptions{
		Instructions: tools.Instructions,
		// The tools do not change. Announcing that they might lets clients hold
		// requests open to hear about it.
		Capabilities: &mcp.ServerCapabilities{Tools: &mcp.ToolCapabilities{}},
	})
	server.AddReceivingMiddleware(
		logToolCalls, recoverPanics, endWithRequest, limitDuration, useAPIKey(cfg.APIKey), limitCallsPerKey())
	tools.Register(server, client, tools.Options{DisableContacts: cfg.DisableContacts})
	return server, nil
}

// useAPIKey puts the API key of a request into its context. A request over HTTP
// can only use the key it brings itself.
func useAPIKey(stdioKey string) mcp.Middleware {
	return func(next mcp.MethodHandler) mcp.MethodHandler {
		return func(ctx context.Context, method string, request mcp.Request) (mcp.Result, error) {
			key := stdioKey
			if extra := request.GetExtra(); extra != nil && extra.Header != nil {
				key = extra.Header.Get(keyHeader)
			}
			return next(peeringdb.WithKey(ctx, key), method, request)
		}
	}
}

func Handler(server *mcp.Server, token string) http.Handler {
	var endpoint http.Handler = mcp.NewStreamableHTTPHandler(
		func(*http.Request) *mcp.Server { return server },
		&mcp.StreamableHTTPOptions{
			Stateless: true, MaxRequestBodyBytes: maxRequestBytes, PropagateRequestCancellation: true,
		},
	)
	// Only authenticated requests take one of the slots.
	endpoint = limitConcurrency(noteRequestContext(refuseBatches(endpoint)))
	if token != "" {
		endpoint = requireToken(token, endpoint)
	}
	mux := http.NewServeMux()
	mux.Handle("/mcp", http.NewCrossOriginProtection().Handler(endpoint))
	mux.HandleFunc("GET /healthz", func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusOK)
	})
	return limitWriteTime(mux)
}

func requireToken(token string, next http.Handler) http.Handler {
	// Comparing digests keeps the comparison constant-time whatever the length.
	want := sha256.Sum256([]byte(token))
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		// The name of the scheme is not case-sensitive, the token is.
		scheme, given, _ := strings.Cut(r.Header.Get("Authorization"), " ")
		got := sha256.Sum256([]byte(given))
		if !strings.EqualFold(scheme, "Bearer") || subtle.ConstantTimeCompare(got[:], want[:]) != 1 {
			slog.Warn("rejected authentication", "remote", r.RemoteAddr)
			w.Header().Set("WWW-Authenticate", "Bearer")
			http.Error(w, "unauthorized", http.StatusUnauthorized)
			return
		}
		next.ServeHTTP(w, r)
	})
}

func newHTTPServer(address string, handler http.Handler) *http.Server {
	return &http.Server{
		Addr:              address,
		Handler:           handler,
		ReadHeaderTimeout: headerTimeout,
		ReadTimeout:       readTimeout,
		IdleTimeout:       idleTimeout,
	}
}

func Run(ctx context.Context, cfg Config, version string) error {
	server, err := NewServer(cfg, version)
	if err != nil {
		return err
	}
	if cfg.Listen == "" {
		return server.Run(ctx, &mcp.StdioTransport{})
	}
	httpServer := newHTTPServer(cfg.Listen, Handler(server, cfg.Token))
	stopped := make(chan error, 1)
	go func() { stopped <- httpServer.ListenAndServe() }()
	slog.Info("listening", "address", cfg.Listen, "authentication", cfg.Token != "")
	select {
	case err := <-stopped:
		return err
	case <-ctx.Done():
	}
	shutdown, cancel := context.WithTimeout(context.Background(), shutdownTimeout)
	defer cancel()
	err = httpServer.Shutdown(shutdown)
	// Calls that are still running after that time are cut off.
	if errors.Is(err, context.DeadlineExceeded) {
		return httpServer.Close()
	}
	return err
}
