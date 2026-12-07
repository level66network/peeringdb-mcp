package app_test

import (
	"bytes"
	"context"
	"log/slog"
	"strings"
	"testing"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/level66network/peeringdb-mcp/internal/app"
)

func TestLogsToolNameOnly(t *testing.T) {
	var log bytes.Buffer
	previous := slog.Default()
	slog.SetDefault(slog.New(slog.NewTextHandler(&log, nil)))
	t.Cleanup(func() { slog.SetDefault(previous) })

	fake := fakePeeringDB(t)
	server, err := app.NewServer(app.Config{URL: fake.url, APIKey: "s3cret-key"}, "test")
	if err != nil {
		t.Fatal(err)
	}
	session := inMemory(t, server)
	lookup(t, session)
	for name, arguments := range map[string]map[string]any{
		"search":       {"text": "Secret Argument"},
		"made_up_tool": {"text": "Secret Argument"},
		"lookup_ix":    {"name": "Secret Argument"},
	} {
		_, _ = session.CallTool(context.Background(), &mcp.CallToolParams{Name: name, Arguments: arguments})
	}
	text := log.String()
	for _, want := range []string{"tool=lookup_network failed=false", "tool=search", "tool=unknown failed=true"} {
		if !strings.Contains(text, want) {
			t.Errorf("log lacks %q: %s", want, text)
		}
	}
	for _, secret := range []string{"Secret", "64500", "s3cret", "made_up"} {
		if strings.Contains(text, secret) {
			t.Errorf("log holds %q: %s", secret, text)
		}
	}
}
