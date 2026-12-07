package app_test

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"unicode"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/level66network/peeringdb-mcp/internal/app"
)

// hostile hides characters in text, as it appears inside a JSON string.
const hostile = `Evil\n\u001b\u202e\u2066\u200b\udb40\udc41IX`

// hostilePeeringDB answers with two records, so that a search by name is
// ambiguous and quotes them in its error.
func hostilePeeringDB(t *testing.T) string {
	t.Helper()
	var fields []string
	for _, name := range []string{
		"name", "name_long", "aka", "website", "irr_as_set", "info_traffic", "info_scope", "policy_general",
		"policy_url", "policy_locations", "looking_glass", "route_server", "city", "country", "ipaddr4",
		"ipaddr6", "role", "email", "phone", "url",
	} {
		fields = append(fields, `"`+name+`":"`+hostile+`"`)
	}
	fields = append(fields, `"info_types":["`+hostile+`"]`)
	record := func(id, asn string) string {
		return `{"id":` + id + `,"asn":` + asn + `,"local_asn":` + asn + `,"ix_id":1,"fac_id":1,` +
			strings.Join(fields, ",") + `}`
	}
	body := `{"data":[` + record("1", "64500") + `,` + record("2", "64501") + `]}`
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write([]byte(body))
	}))
	t.Cleanup(server.Close)
	return server.URL
}

func inMemory(t *testing.T, server *mcp.Server) *mcp.ClientSession {
	t.Helper()
	serverSide, clientSide := mcp.NewInMemoryTransports()
	if _, err := server.Connect(context.Background(), serverSide, nil); err != nil {
		t.Fatal(err)
	}
	client := mcp.NewClient(&mcp.Implementation{Name: "client", Version: "0"}, nil)
	session, err := client.Connect(context.Background(), clientSide, nil)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = session.Close() })
	return session
}

func memorySession(t *testing.T, cfg app.Config) *mcp.ClientSession {
	t.Helper()
	server, err := app.NewServer(cfg, "test")
	if err != nil {
		t.Fatal(err)
	}
	return inMemory(t, server)
}

// invisible reports characters that must not reach a model. A line break is
// allowed in an error, which lists one candidate per line.
func invisible(r rune) bool {
	return r != '\n' && (unicode.IsControl(r) || unicode.Is(unicode.Cf, r))
}

func TestNoToolPassesOnHiddenCharacters(t *testing.T) {
	session := memorySession(t, app.Config{URL: hostilePeeringDB(t), APIKey: "k"})
	for _, test := range []struct {
		name      string
		arguments map[string]any
		failed    bool
		lines     int
	}{
		{"lookup_network", map[string]any{"asn": 64500}, false, 1},
		{"network_exchanges", map[string]any{"asn": 64500}, false, 1},
		{"common_exchanges", map[string]any{"asn": 64500, "other_asn": 64501}, false, 1},
		{"common_facilities", map[string]any{"asn": 64500, "other_asn": 64501}, false, 1},
		{"lookup_ix", map[string]any{"ix_id": 1}, false, 1},
		{"ix_members", map[string]any{"ix_id": 1}, false, 1},
		{"search", map[string]any{"text": "evil"}, false, 1},
		{"network_contacts", map[string]any{"asn": 64500}, false, 1},
		// The header line and one line for each of the two candidates.
		{"lookup_ix", map[string]any{"name": "evil"}, true, 3},
		{"ix_members", map[string]any{"name": "evil"}, true, 3},
	} {
		result, err := session.CallTool(context.Background(),
			&mcp.CallToolParams{Name: test.name, Arguments: test.arguments})
		if err != nil {
			t.Fatal(err)
		}
		text := result.Content[0].(*mcp.TextContent).Text
		if result.IsError != test.failed || !strings.Contains(text, "Evil") {
			t.Fatalf("%s %v: error %v: %q", test.name, test.arguments, result.IsError, text)
		}
		// JSON escapes control characters, so the decoded values are checked too.
		for _, escaped := range []string{`\n`, `\u001b`} {
			if strings.Contains(text, escaped) {
				t.Errorf("%s: %q holds %s", test.name, text, escaped)
			}
		}
		if strings.ContainsFunc(text, invisible) || strings.Count(text, "\n")+1 != test.lines {
			t.Errorf("%s %v: %+q", test.name, test.arguments, text)
		}
	}
}
