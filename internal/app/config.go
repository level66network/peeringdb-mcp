// Package app configures and runs the server.
package app

import (
	"errors"
	"flag"
	"fmt"
	"io"
	"net"
	"net/url"
	"strconv"
	"strings"
)

const (
	defaultURL     = "https://www.peeringdb.com"
	minTokenLength = 16
)

// Config is the runtime configuration. The key and the token only come from the
// environment, so that they do not show up in process listings.
type Config struct {
	URL    string
	APIKey string
	// Listen is the address of the HTTP transport. Empty selects stdio.
	Listen          string
	Token           string
	DisableContacts bool
}

func ParseConfig(args []string, lookup func(string) (string, bool), output io.Writer) (Config, error) {
	getenv := func(name string) string {
		value, _ := lookup(name)
		return value
	}
	_, tokenSet := lookup("MCP_AUTH_TOKEN")
	flags := flag.NewFlagSet("peeringdb-mcp", flag.ContinueOnError)
	flags.SetOutput(output)
	fallback := getenv("PEERINGDB_URL")
	if fallback == "" {
		fallback = defaultURL
	}
	address := flags.String("url", fallback, "PeeringDB URL (PEERINGDB_URL)")
	listen := flags.String("listen", getenv("MCP_LISTEN"), "serve streamable HTTP on this address instead of stdio (MCP_LISTEN)")
	contactsOff, err := parseSwitch("PEERINGDB_DISABLE_CONTACTS", getenv)
	if err != nil {
		return Config{}, err
	}
	disableContacts := flags.Bool("disable-contacts", contactsOff, "leave out network_contacts (PEERINGDB_DISABLE_CONTACTS)")
	unauthenticated := flags.Bool("allow-unauthenticated", false, "listen on a non-loopback address without MCP_AUTH_TOKEN")
	if err := flags.Parse(args); err != nil {
		return Config{}, err
	}
	if flags.NArg() > 0 {
		return Config{}, fmt.Errorf("unexpected argument %q", flags.Arg(0))
	}
	cfg := Config{
		URL: *address, APIKey: strings.TrimSpace(getenv("PEERINGDB_API_KEY")),
		Listen: *listen, Token: strings.TrimSpace(getenv("MCP_AUTH_TOKEN")), DisableContacts: *disableContacts,
	}
	if err := errors.Join(checkURL(cfg.URL), checkListener(cfg, tokenSet, *unauthenticated)); err != nil {
		return Config{}, err
	}
	return cfg, nil
}

// checkListener refuses settings that would expose the HTTP transport.
func checkListener(cfg Config, tokenSet, unauthenticated bool) error {
	if cfg.Listen == "" {
		return nil
	}
	if cfg.APIKey != "" {
		return errors.New("PEERINGDB_API_KEY is only for stdio: over HTTP each user sends their own key in the " +
			keyHeader + " header")
	}
	if tokenSet && len(cfg.Token) < minTokenLength {
		return fmt.Errorf("MCP_AUTH_TOKEN needs at least %d characters", minTokenLength)
	}
	loopback, err := isLoopback(cfg.Listen)
	if err != nil {
		return err
	}
	if !loopback && cfg.Token == "" && !unauthenticated {
		return errors.New("set MCP_AUTH_TOKEN to listen on a non-loopback address, or pass -allow-unauthenticated")
	}
	return nil
}

// checkURL refuses addresses to which API keys would travel unencrypted.
func checkURL(address string) error {
	parsed, err := url.Parse(address)
	// The URL is not quoted in errors: it may hold a credential.
	if err != nil || parsed.Host == "" || parsed.User != nil {
		return errors.New("invalid PeeringDB URL: want https://host[:port][/prefix], without credentials")
	}
	if parsed.Scheme == "https" || (parsed.Scheme == "http" && isLoopbackHost(parsed.Hostname())) {
		return nil
	}
	return errors.New("invalid PeeringDB URL: want https, as requests carry API keys (http only for a loopback host)")
}

func parseSwitch(name string, getenv func(string) string) (bool, error) {
	value := getenv(name)
	if value == "" {
		return false, nil
	}
	on, err := strconv.ParseBool(value)
	if err != nil {
		return false, fmt.Errorf("%s: want true or false, not %q", name, value)
	}
	return on, nil
}

func isLoopback(address string) (bool, error) {
	host, _, err := net.SplitHostPort(address)
	if err != nil {
		return false, fmt.Errorf("invalid listen address: %w", err)
	}
	return isLoopbackHost(host), nil
}

func isLoopbackHost(host string) bool {
	if host == "localhost" {
		return true
	}
	ip := net.ParseIP(host)
	return ip != nil && ip.IsLoopback()
}
