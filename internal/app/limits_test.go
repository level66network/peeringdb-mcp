package app

import (
	"bytes"
	"context"
	"fmt"
	"io"
	"log/slog"
	"net"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/modelcontextprotocol/go-sdk/mcp"
)

// logBuffer collects the log while requests are still being served.
type logBuffer struct {
	mu   sync.Mutex
	text bytes.Buffer
}

func (b *logBuffer) Write(p []byte) (int, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.text.Write(p)
}

func (b *logBuffer) String() string {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.text.String()
}

func captureLog(t *testing.T) *logBuffer {
	t.Helper()
	log := &logBuffer{}
	previous := slog.Default()
	slog.SetDefault(slog.New(slog.NewTextHandler(log, nil)))
	t.Cleanup(func() { slog.SetDefault(previous) })
	return log
}

func eventually(t *testing.T, what string, done func() bool) {
	t.Helper()
	deadline := time.Now().Add(5 * time.Second)
	for !done() {
		if time.Now().After(deadline) {
			t.Fatal("timed out waiting until " + what)
		}
		time.Sleep(5 * time.Millisecond)
	}
}

func mcpServing(t *testing.T, upstream http.HandlerFunc) string {
	t.Helper()
	fake := httptest.NewServer(upstream)
	t.Cleanup(fake.Close)
	server, err := NewServer(Config{URL: fake.URL, Listen: "127.0.0.1:0"}, "test")
	if err != nil {
		t.Fatal(err)
	}
	srv := httptest.NewServer(Handler(server, ""))
	t.Cleanup(srv.Close)
	return srv.URL + "/mcp"
}

// toolCall sends one lookup in the older or the current protocol and returns the
// status, or 0 if the request was abandoned.
func toolCall(ctx context.Context, url, version string, asn int, key string) int {
	meta := ""
	if version >= "2026" {
		meta = `,"_meta":{"io.modelcontextprotocol/protocolVersion":"` + version +
			`","io.modelcontextprotocol/clientInfo":{"name":"c","version":"0"},"io.modelcontextprotocol/clientCapabilities":{}}`
	}
	body := fmt.Sprintf(`{"jsonrpc":"2.0","id":1,"method":"tools/call","params":{"name":"lookup_network","arguments":{"asn":%d}%s}}`, asn, meta)
	request, _ := http.NewRequestWithContext(ctx, http.MethodPost, url, strings.NewReader(body))
	for name, value := range map[string]string{
		"Content-Type": "application/json", "Accept": "application/json, text/event-stream",
		"MCP-Protocol-Version": version, "Mcp-Method": "tools/call", "Mcp-Name": "lookup_network",
		keyHeader: key,
	} {
		request.Header.Set(name, value)
	}
	response, err := http.DefaultClient.Do(request)
	if err != nil {
		return 0
	}
	_ = response.Body.Close()
	return response.StatusCode
}

func TestAbandonedCallsAreCancelled(t *testing.T) {
	for _, version := range []string{"2025-06-18", "2026-07-28"} {
		started := make(chan struct{}, 1)
		cancelled := make(chan struct{}, 1)
		url := mcpServing(t, func(_ http.ResponseWriter, r *http.Request) {
			started <- struct{}{}
			select {
			case <-r.Context().Done():
				cancelled <- struct{}{}
			case <-time.After(10 * time.Second):
			}
		})
		ctx, leave := context.WithCancel(context.Background())
		go toolCall(ctx, url, version, 64500, "k")
		select {
		case <-started:
		case <-time.After(5 * time.Second):
			t.Fatalf("%s: PeeringDB was not asked", version)
		}
		leave()
		select {
		case <-cancelled:
		case <-time.After(5 * time.Second):
			t.Errorf("%s: the request to PeeringDB went on after the client left", version)
		}
	}
}

func TestConcurrentRequestsAreCapped(t *testing.T) {
	var mu sync.Mutex
	asked := 0
	url := mcpServing(t, func(_ http.ResponseWriter, r *http.Request) {
		mu.Lock()
		asked++
		mu.Unlock()
		<-r.Context().Done()
	})
	ctx, leave := context.WithCancel(context.Background())
	defer leave()
	for asn := range maxConcurrentRequests {
		go toolCall(ctx, url, "2025-06-18", asn+1, strconv.Itoa(asn))
	}
	eventually(t, "every slot is taken", func() bool {
		mu.Lock()
		defer mu.Unlock()
		return asked == maxConcurrentRequests
	})
	if status := toolCall(context.Background(), url, "2025-06-18", 64500, "other"); status != http.StatusServiceUnavailable {
		t.Errorf("status = %d", status)
	}
	leave()
	eventually(t, "the slots are free again", func() bool {
		short, cancel := context.WithTimeout(context.Background(), 100*time.Millisecond)
		defer cancel()
		// A free slot lets the call through to PeeringDB, where it stays.
		return toolCall(short, url, "2025-06-18", 64500, "other") == 0
	})
}

func TestOneKeyCannotTakeEverySlot(t *testing.T) {
	var mu sync.Mutex
	asked := 0
	url := mcpServing(t, func(_ http.ResponseWriter, r *http.Request) {
		mu.Lock()
		asked++
		mu.Unlock()
		<-r.Context().Done()
	})
	count := func() int {
		mu.Lock()
		defer mu.Unlock()
		return asked
	}
	ctx, leave := context.WithCancel(context.Background())
	defer leave()
	for asn := range maxCallsPerKey {
		go toolCall(ctx, url, "2025-06-18", asn+1, "busy")
	}
	eventually(t, "the key is at its limit", func() bool { return count() == maxCallsPerKey })
	// Padding the key must not make it count as another one.
	for _, key := range []string{"busy", "\u00a0busy"} {
		answer := callText(t, url, key)
		if !strings.Contains(answer, "rate limit") || !strings.Contains(answer, `"isError":true`) {
			t.Errorf("%q: answer = %s", key, answer)
		}
	}
	go toolCall(ctx, url, "2025-06-18", 100, "idle")
	eventually(t, "another key gets through", func() bool { return count() == maxCallsPerKey+1 })
	leave()
	eventually(t, "the key may call again", func() bool {
		short, cancel := context.WithTimeout(context.Background(), 100*time.Millisecond)
		defer cancel()
		return toolCall(short, url, "2025-06-18", 200, "busy") == 0
	})
}

// callText returns the whole answer to a call that is expected to end at once.
func callText(t *testing.T, url, key string) string {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	body := `{"jsonrpc":"2.0","id":1,"method":"tools/call","params":{"name":"lookup_network","arguments":{"asn":1}}}`
	return post(t, ctx, url, body, map[string]string{"MCP-Protocol-Version": "2025-06-18", keyHeader: key})
}

func post(t *testing.T, ctx context.Context, url, body string, headers map[string]string) string {
	t.Helper()
	request, err := http.NewRequestWithContext(ctx, http.MethodPost, url, strings.NewReader(body))
	if err != nil {
		t.Fatal(err)
	}
	request.Header.Set("Content-Type", "application/json")
	request.Header.Set("Accept", "application/json, text/event-stream")
	for name, value := range headers {
		request.Header.Set(name, value)
	}
	response, err := http.DefaultClient.Do(request)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = response.Body.Close() }()
	answer, err := io.ReadAll(response.Body)
	if err != nil {
		t.Fatal(err)
	}
	return string(answer)
}

// A subscription that waits for changes would hold a slot for as long as its
// client likes. The tools never change, so none may wait.
func TestSubscriptionsDoNotHoldSlots(t *testing.T) {
	url := mcpServing(t, func(http.ResponseWriter, *http.Request) {})
	body := `{"jsonrpc":"2.0","id":1,"method":"subscriptions/listen","params":{"notifications":` +
		`{"toolsListChanged":true,"promptsListChanged":true,"resourcesListChanged":true,"resourceSubscriptions":["x:y"]},` +
		`"_meta":{"io.modelcontextprotocol/protocolVersion":"2026-07-28",` +
		`"io.modelcontextprotocol/clientInfo":{"name":"c","version":"0"},"io.modelcontextprotocol/clientCapabilities":{}}}}`
	headers := map[string]string{"MCP-Protocol-Version": "2026-07-28", "Mcp-Method": "subscriptions/listen"}
	for range maxConcurrentRequests + 1 {
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		answer := post(t, ctx, url, body, headers)
		cancel()
		if !strings.Contains(answer, "subscriptions/acknowledged") || strings.Contains(answer, "ListChanged\":true") {
			t.Fatalf("answer = %s", answer)
		}
	}
}

func TestStopsCleanlyWithACallInFlight(t *testing.T) {
	asked := make(chan struct{}, 1)
	upstream := httptest.NewServer(http.HandlerFunc(func(_ http.ResponseWriter, r *http.Request) {
		asked <- struct{}{}
		<-r.Context().Done()
	}))
	defer upstream.Close()
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	address := listener.Addr().String()
	if err := listener.Close(); err != nil {
		t.Fatal(err)
	}
	ctx, stop := context.WithCancel(context.Background())
	defer stop()
	stopped := make(chan error, 1)
	go func() { stopped <- Run(ctx, Config{URL: upstream.URL, Listen: address}, "test") }()
	eventually(t, "the server listens", func() bool {
		response, err := http.Get("http://" + address + "/healthz")
		if err == nil {
			_ = response.Body.Close()
		}
		return err == nil
	})
	go toolCall(context.Background(), "http://"+address+"/mcp", "2025-06-18", 1, "k")
	<-asked
	stop()
	select {
	case err := <-stopped:
		if err != nil {
			t.Errorf("err = %v", err)
		}
	case <-time.After(shutdownTimeout + 5*time.Second):
		t.Fatal("still running")
	}
}

type deadlineRecorder struct {
	*httptest.ResponseRecorder
	deadline time.Time
}

func (d *deadlineRecorder) SetWriteDeadline(deadline time.Time) error {
	d.deadline = deadline
	return nil
}

func TestResponsesHaveAWriteDeadline(t *testing.T) {
	server, err := NewServer(Config{URL: "https://peeringdb.invalid"}, "test")
	if err != nil {
		t.Fatal(err)
	}
	for _, path := range []string{"/mcp", "/healthz"} {
		response := &deadlineRecorder{ResponseRecorder: httptest.NewRecorder()}
		Handler(server, "").ServeHTTP(response, httptest.NewRequest(http.MethodGet, path, nil))
		if remaining := time.Until(response.deadline); remaining <= callTimeout || remaining > 2*callTimeout {
			t.Errorf("%s: deadline in %s", path, remaining)
		}
	}
}

func TestRejectedAuthenticationIsLogged(t *testing.T) {
	log := captureLog(t)
	request := httptest.NewRequest(http.MethodPost, "/mcp", nil)
	request.Header.Set("Authorization", "Bearer wrong-t0ken")
	requireToken("right-t0ken", http.NotFoundHandler()).ServeHTTP(httptest.NewRecorder(), request)
	text := log.String()
	if !strings.Contains(text, "rejected authentication") || !strings.Contains(text, request.RemoteAddr) {
		t.Errorf("log = %s", text)
	}
	if strings.Contains(text, "t0ken") {
		t.Errorf("the log holds a token: %s", text)
	}
}

func TestRequestsHaveADeadline(t *testing.T) {
	var remaining time.Duration
	handler := limitDuration(func(ctx context.Context, _ string, _ mcp.Request) (mcp.Result, error) {
		deadline, _ := ctx.Deadline()
		remaining = time.Until(deadline)
		return nil, nil
	})
	if _, err := handler(context.Background(), "tools/call", nil); err != nil {
		t.Fatal(err)
	}
	if remaining <= 0 || remaining > callTimeout {
		t.Errorf("remaining = %s", remaining)
	}
}
