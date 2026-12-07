package app_test

import (
	"context"
	"net/http"
	"net/http/httptest"
	"slices"
	"sync"
	"testing"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/level66network/peeringdb-mcp/internal/app"
)

func TestPagesComeFromTheCache(t *testing.T) {
	var mu sync.Mutex
	var paths []string
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		defer mu.Unlock()
		paths = append(paths, r.URL.Path)
		if r.URL.Path == "/api/netfac" {
			_, _ = w.Write([]byte(`{"data":[{"fac_id":1,"local_asn":64500},{"fac_id":1,"local_asn":64501},` +
				`{"fac_id":2,"local_asn":64500},{"fac_id":2,"local_asn":64501}]}`))
			return
		}
		_, _ = w.Write([]byte(`{"data":[{"ix_id":1,"asn":64500},{"ix_id":1,"asn":64501},{"ix_id":2,"asn":64500},{"ix_id":2,"asn":64501}]}`))
	}))
	t.Cleanup(server.Close)
	session := memorySession(t, app.Config{URL: server.URL, APIKey: "k"})
	for _, name := range []string{"network_exchanges", "common_exchanges", "common_facilities", "ix_members"} {
		for offset := range 2 {
			arguments := map[string]any{"asn": 64500, "limit": 1, "offset": offset}
			switch name {
			case "common_exchanges", "common_facilities":
				arguments["other_asn"] = 64501
			case "ix_members":
				arguments = map[string]any{"ix_id": 1, "limit": 1, "offset": offset}
			}
			result, err := session.CallTool(context.Background(), &mcp.CallToolParams{Name: name, Arguments: arguments})
			if err != nil || result.IsError {
				t.Fatalf("%s offset %d: %v %+v", name, offset, err, result)
			}
		}
	}
	// One list for each tool, and the names of each page of members.
	want := []string{"/api/netixlan", "/api/netixlan", "/api/netfac", "/api/netixlan", "/api/net", "/api/net"}
	mu.Lock()
	defer mu.Unlock()
	if !slices.Equal(paths, want) {
		t.Errorf("requests = %v", paths)
	}
}
