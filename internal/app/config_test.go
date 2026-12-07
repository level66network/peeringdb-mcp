package app_test

import (
	"errors"
	"flag"
	"io"
	"strings"
	"testing"

	"github.com/level66network/peeringdb-mcp/internal/app"
)

func parse(environment map[string]string, args ...string) (app.Config, error) {
	lookup := func(name string) (string, bool) {
		value, set := environment[name]
		return value, set
	}
	return app.ParseConfig(args, lookup, io.Discard)
}

func TestDefaults(t *testing.T) {
	cfg, err := parse(nil)
	if err != nil {
		t.Fatal(err)
	}
	if cfg != (app.Config{URL: "https://www.peeringdb.com"}) {
		t.Errorf("config = %+v", cfg)
	}
}

func TestEnvironmentAndFlags(t *testing.T) {
	cfg, err := parse(map[string]string{
		"PEERINGDB_URL": "https://mirror.example", "PEERINGDB_API_KEY": "k", "PEERINGDB_DISABLE_CONTACTS": "true",
	})
	if err != nil || cfg != (app.Config{URL: "https://mirror.example", APIKey: "k", DisableContacts: true}) {
		t.Errorf("environment: %+v, %v", cfg, err)
	}
	cfg, err = parse(map[string]string{
		"PEERINGDB_URL": "https://mirror.example", "MCP_LISTEN": ":1", "MCP_AUTH_TOKEN": " 0123456789abcdef\n",
		"PEERINGDB_DISABLE_CONTACTS": "true",
	}, "-url", "https://other.example", "-listen", ":8080", "-disable-contacts=false")
	want := app.Config{URL: "https://other.example", Listen: ":8080", Token: "0123456789abcdef"}
	if err != nil || cfg != want {
		t.Errorf("flags: %+v, %v", cfg, err)
	}
}

func TestRefusesEnvironmentKeyWithListen(t *testing.T) {
	for _, args := range [][]string{{"-listen", "127.0.0.1:8080"}, nil} {
		environment := map[string]string{"PEERINGDB_API_KEY": "s3cret"}
		if args == nil {
			environment["MCP_LISTEN"] = "127.0.0.1:8080"
		}
		_, err := parse(environment, args...)
		if err == nil || !strings.Contains(err.Error(), "X-PeeringDB-API-Key") || strings.Contains(err.Error(), "s3cret") {
			t.Errorf("err = %v", err)
		}
	}
}

func TestRefusesPlainHTTPURL(t *testing.T) {
	for url, allowed := range map[string]bool{
		"http://www.peeringdb.com": false,
		"HTTP://192.0.2.1":         false,
		"http://127.0.0.1.example": false,
		"http://localhost:8000":    true,
		"http://127.0.0.1":         true,
		"http://[::1]:8000/prefix": true,
		"https://192.0.2.1":        true,
		"nonsense":                 false,
		"ftp://127.0.0.1":          false,
		"https://u:p@example.net":  false,
		"://":                      false,
	} {
		if _, err := parse(nil, "-url", url); (err == nil) != allowed {
			t.Errorf("%s: err = %v", url, err)
		}
	}
}

func TestNonLoopbackNeedsToken(t *testing.T) {
	for _, address := range []string{":8080", "0.0.0.0:8080", "192.0.2.1:8080", "example.net:8080"} {
		if _, err := parse(nil, "-listen", address); err == nil {
			t.Errorf("%s accepted without a token", address)
		}
		if _, err := parse(nil, "-listen", address, "-allow-unauthenticated"); err != nil {
			t.Errorf("%s: %v", address, err)
		}
		if _, err := parse(map[string]string{"MCP_AUTH_TOKEN": "0123456789abcdef"}, "-listen", address); err != nil {
			t.Errorf("%s with token: %v", address, err)
		}
	}
	for _, address := range []string{"localhost:8080", "127.0.0.1:8080", "[::1]:8080"} {
		if _, err := parse(nil, "-listen", address); err != nil {
			t.Errorf("%s: %v", address, err)
		}
	}
}

func TestRefusesWeakToken(t *testing.T) {
	for _, token := range []string{"", "   ", "short", " 0123456789abcde "} {
		_, err := parse(map[string]string{"MCP_AUTH_TOKEN": token}, "-listen", "127.0.0.1:8080")
		if err == nil || !strings.Contains(err.Error(), "MCP_AUTH_TOKEN") {
			t.Errorf("%q: err = %v", token, err)
		}
	}
}

func TestRejectsBadSettings(t *testing.T) {
	for name, c := range map[string]struct {
		environment map[string]string
		args        []string
	}{
		"switch":   {environment: map[string]string{"PEERINGDB_DISABLE_CONTACTS": "yes please"}},
		"argument": {args: []string{"serve"}},
		"listen":   {args: []string{"-listen", "8080"}},
		"flag":     {args: []string{"-api-key", "k"}},
	} {
		if _, err := parse(c.environment, c.args...); err == nil {
			t.Errorf("%s: no error", name)
		}
	}
	if _, err := parse(nil, "-help"); !errors.Is(err, flag.ErrHelp) {
		t.Errorf("help: %v", err)
	}
}
