package app_test

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"sync"
	"testing"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/level66network/peeringdb-mcp/internal/app"
)

// upstream is a fake PeeringDB that keeps the credentials it was sent.
type upstream struct {
	mu   sync.Mutex
	seen []string
	url  string
}

func fakePeeringDB(t *testing.T) *upstream {
	t.Helper()
	fake := &upstream{}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		fake.mu.Lock()
		defer fake.mu.Unlock()
		fake.seen = append(fake.seen, r.Header.Get("Authorization")+" "+r.UserAgent())
		_, _ = w.Write([]byte(`{"data":[{"id":7,"asn":64500,"name":"Secret Result Net"}]}`))
	}))
	t.Cleanup(server.Close)
	fake.url = server.URL
	return fake
}

func (u *upstream) requests() []string {
	u.mu.Lock()
	defer u.mu.Unlock()
	return slices.Clone(u.seen)
}

type headers map[string]string

func (h headers) RoundTrip(r *http.Request) (*http.Response, error) {
	r = r.Clone(r.Context())
	for name, value := range h {
		r.Header.Set(name, value)
	}
	return http.DefaultTransport.RoundTrip(r)
}

func serve(t *testing.T, cfg app.Config, token string) string {
	t.Helper()
	server, err := app.NewServer(cfg, "test")
	if err != nil {
		t.Fatal(err)
	}
	srv := httptest.NewServer(app.Handler(server, token))
	t.Cleanup(srv.Close)
	return srv.URL
}

func httpConfig(url string) app.Config {
	return app.Config{URL: url, Listen: "127.0.0.1:0"}
}

func connect(t *testing.T, url string, sent headers) (*mcp.ClientSession, error) {
	t.Helper()
	client := mcp.NewClient(&mcp.Implementation{Name: "client", Version: "0"}, nil)
	session, err := client.Connect(context.Background(), &mcp.StreamableClientTransport{
		Endpoint:             url + "/mcp",
		HTTPClient:           &http.Client{Transport: sent},
		DisableStandaloneSSE: true,
	}, nil)
	if err == nil {
		t.Cleanup(func() { _ = session.Close() })
	}
	return session, err
}

func lookup(t *testing.T, session *mcp.ClientSession) (string, bool) {
	t.Helper()
	result, err := session.CallTool(context.Background(),
		&mcp.CallToolParams{Name: "lookup_network", Arguments: map[string]any{"asn": 64500}})
	if err != nil {
		t.Fatal(err)
	}
	return result.Content[0].(*mcp.TextContent).Text, result.IsError
}

func TestHeaderKeyReachesPeeringDB(t *testing.T) {
	fake := fakePeeringDB(t)
	url := serve(t, httpConfig(fake.url), "t0ken")
	for _, key := range []string{"alice", "bob", "alice"} {
		session, err := connect(t, url, headers{"Authorization": "Bearer t0ken", "X-PeeringDB-API-Key": key})
		if err != nil {
			t.Fatal(err)
		}
		if text, failed := lookup(t, session); failed {
			t.Fatal(text)
		}
	}
	want := []string{"Api-Key alice peeringdb-mcp/test", "Api-Key bob peeringdb-mcp/test"}
	if got := fake.requests(); !slices.Equal(got, want) {
		t.Errorf("PeeringDB saw %v", got)
	}
}

func TestHTTPWithoutKeyDoesNotCallPeeringDB(t *testing.T) {
	fake := fakePeeringDB(t)
	// A configured key must not stand in for a missing header.
	cfg := httpConfig(fake.url)
	cfg.APIKey = "server-key"
	url := serve(t, cfg, "")
	withKey, err := connect(t, url, headers{"X-PeeringDB-API-Key": "alice"})
	if err != nil {
		t.Fatal(err)
	}
	lookup(t, withKey)
	for _, sent := range []headers{{}, {"X-PeeringDB-API-Key": "{{PEERINGDB_API_KEY}}"}} {
		session, err := connect(t, url, sent)
		if err != nil {
			t.Fatal(err)
		}
		if text, failed := lookup(t, session); !failed || !strings.Contains(text, "X-PeeringDB-API-Key") {
			t.Errorf("answer = %q", text)
		}
	}
	if got := fake.requests(); len(got) != 1 {
		t.Errorf("PeeringDB saw %v", got)
	}
}

func TestStdioUsesEnvironmentKey(t *testing.T) {
	fake := fakePeeringDB(t)
	server, err := app.NewServer(app.Config{URL: fake.url, APIKey: "local"}, "test")
	if err != nil {
		t.Fatal(err)
	}
	if text, failed := lookup(t, inMemory(t, server)); failed {
		t.Fatal(text)
	}
	if got := fake.requests(); !slices.Equal(got, []string{"Api-Key local peeringdb-mcp/test"}) {
		t.Errorf("PeeringDB saw %v", got)
	}
}

func TestDisableContacts(t *testing.T) {
	for disabled, want := range map[bool]int{false: 12, true: 11} {
		server, err := app.NewServer(app.Config{URL: "https://peeringdb.invalid", DisableContacts: disabled}, "test")
		if err != nil {
			t.Fatal(err)
		}
		result, err := inMemory(t, server).ListTools(context.Background(), nil)
		if err != nil || len(result.Tools) != want {
			t.Errorf("disabled %v: %v", disabled, err)
		}
	}
}

func TestBearerToken(t *testing.T) {
	url := serve(t, httpConfig("https://peeringdb.invalid"), "t0ken")
	initialize := `{"jsonrpc":"2.0","id":1,"method":"initialize","params":{"protocolVersion":"2025-06-18","capabilities":{},"clientInfo":{"name":"c","version":"0"}}}`
	for header, want := range map[string]int{
		"":               http.StatusUnauthorized,
		"Bearer wrong":   http.StatusUnauthorized,
		"Bearer t0ke":    http.StatusUnauthorized,
		"Basic t0ken":    http.StatusUnauthorized,
		"t0ken":          http.StatusUnauthorized,
		"Bearer t0ken":   http.StatusOK,
		"bearer t0ken":   http.StatusOK,
		"Bearer T0KEN":   http.StatusUnauthorized,
		"Bearer t0ken x": http.StatusUnauthorized,
	} {
		response := post(t, url, initialize, headers{"Authorization": header})
		if response.StatusCode != want {
			t.Errorf("%q: status %d", header, response.StatusCode)
		}
	}
}

func post(t *testing.T, url, body string, sent headers) *http.Response {
	t.Helper()
	request, err := http.NewRequest(http.MethodPost, url+"/mcp", strings.NewReader(body))
	if err != nil {
		t.Fatal(err)
	}
	request.Header.Set("Content-Type", "application/json")
	request.Header.Set("Accept", "application/json, text/event-stream")
	response, err := (&http.Client{Transport: sent}).Do(request)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = response.Body.Close() })
	return response
}

func TestRequestLimits(t *testing.T) {
	url := serve(t, httpConfig("https://peeringdb.invalid"), "")
	for name, c := range map[string]struct {
		body string
		sent headers
		want int
	}{
		"batch":        {" \n[{}]", headers{}, http.StatusBadRequest},
		"too large":    {"{" + strings.Repeat(" ", 1<<20) + "}", headers{}, http.StatusRequestEntityTooLarge},
		"cross origin": {"{}", headers{"Sec-Fetch-Site": "cross-site"}, http.StatusForbidden},
	} {
		if response := post(t, url, c.body, c.sent); response.StatusCode != c.want {
			text, _ := io.ReadAll(response.Body)
			t.Errorf("%s: status %d: %s", name, response.StatusCode, text)
		}
	}
}

func TestHealthNeedsNoToken(t *testing.T) {
	response, err := http.Get(serve(t, httpConfig("https://peeringdb.invalid"), "t0ken") + "/healthz")
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = response.Body.Close() }()
	if response.StatusCode != http.StatusOK {
		t.Errorf("status = %d", response.StatusCode)
	}
}

// A bare tool call, as a client of an earlier protocol version sends it.
func TestOlderProtocolSendsKey(t *testing.T) {
	fake := fakePeeringDB(t)
	url := serve(t, httpConfig(fake.url), "")
	call := `{"jsonrpc":"2.0","id":2,"method":"tools/call","params":{"name":"lookup_network","arguments":{"asn":64500}}}`
	response := post(t, url, call, headers{"MCP-Protocol-Version": "2025-06-18", "x-peeringdb-api-key": "carol"})
	body, err := io.ReadAll(response.Body)
	if err != nil || response.StatusCode != http.StatusOK || !strings.Contains(string(body), "Secret Result Net") {
		t.Fatalf("status %d: %s", response.StatusCode, body)
	}
	if got := fake.requests(); !slices.Equal(got, []string{"Api-Key carol peeringdb-mcp/test"}) {
		t.Errorf("PeeringDB saw %v", got)
	}
}
