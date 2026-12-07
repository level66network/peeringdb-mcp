package app_test

import (
	"context"
	"testing"

	"github.com/level66network/peeringdb-mcp/internal/app"
)

func TestRunReportsStartupErrors(t *testing.T) {
	for name, cfg := range map[string]app.Config{
		"bad url":    {URL: "nope"},
		"bad listen": {URL: "https://peeringdb.invalid", Listen: "127.0.0.1:999999"},
	} {
		if err := app.Run(context.Background(), cfg, "test"); err == nil {
			t.Errorf("%s: no error", name)
		}
	}
}
